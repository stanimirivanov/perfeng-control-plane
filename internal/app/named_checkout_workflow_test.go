package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	k8stest "k8s.io/client-go/testing"

	"github.com/stanimirivanov/perfeng-control-plane/internal/analysisresult"
	"github.com/stanimirivanov/perfeng-control-plane/internal/postgres"
	"github.com/stanimirivanov/perfeng-control-plane/internal/registry"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
	"github.com/stanimirivanov/perfeng-control-plane/internal/worker"
)

func TestNamedCheckoutWorkflow(t *testing.T) {
	repository, writer := checkoutWorkflowDatabase(t)
	database := &checkoutWorkflowStore{Repository: repository, terminal: make(chan run.Run, 1)}
	issuer, caFile, token := checkoutTokenFixture(t)
	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := writer.Exec(t.Context(), statement, args...); err != nil {
			t.Fatal("cannot provision disposable checkout policy")
		}
	}
	exec(`INSERT INTO perfeng_control.identity_enrollments VALUES ($1,'pipeline','CI',true,'review/385')`, issuer)
	exec(`INSERT INTO perfeng_control.identity_delegations VALUES ($1,'pipeline','client:ci',true,'review/385')`, issuer)
	exec(`INSERT INTO perfeng_control.service_grants VALUES
		('urn:services','checkout',$1,'pipeline','run:create',true,'review/385'),
		('urn:services','checkout',$1,'reader','run:read',true,'review/385')`, issuer)

	_, entries, runs := mixedBundleFixture(t)
	entry, request := entries[0], runs[0].Request
	entry.Principals = []string{serviceaccess.NamedCheckoutOwner}
	reviewed, err := registry.NewReportPolicyRegistry([]registry.ReportPolicyEntry{entry})
	if err != nil {
		t.Fatal(err)
	}
	values := validApplicationEnvironment(t)
	values[namedCheckoutConfigVariable] = filepath.Join(t.TempDir(), "checkout.json")
	writeMixedJSON(t, values[namedCheckoutConfigVariable], namedCheckoutFile{
		SchemaVersion: 1, Issuer: issuer, Audience: "checkout-api", JWKSEndpoint: issuer + "/keys",
		CAFile: caFile, Subject: "pipeline", ClientID: "ci", ServiceIssuer: "urn:services", ServiceID: "checkout",
		ReviewReference: "review/385", Profile: request.Profile, Catalogue: request.Catalogue,
		Environment: request.Environment, Policy: request.Policy,
	})
	config, err := loadApplicationConfig(mapLookup(values))
	if err != nil {
		t.Fatal(err)
	}
	config.ArtifactVerification.ContractsVersion = RegistryContractsVersion
	clients, fake := namespacedKubernetesClients()
	config.Kubernetes.Namespace = clients.Namespace
	fake.PrependReactor("create", "jobs", func(action k8stest.Action) (bool, k8sruntime.Object, error) {
		job := action.(k8stest.CreateAction).GetObject().(*batchv1.Job)
		job.UID = types.UID(job.Name)
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
		return false, nil, nil
	})
	builders := validStartupResourceBuilders(t, nil, database)
	builders.registry = func(RegistryConfig, ArtifactVerificationConfig) (*registry.ReportPolicyRegistry, error) {
		return reviewed, nil
	}
	builders.kubernetes = func(context.Context, KubernetesConfig) (KubernetesClients, error) {
		return clients, nil
	}
	resources, err := newStartupResources(t.Context(), config, builders)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := resources.Close(); err != nil {
			t.Error(err)
		}
	})
	startup, err := NewApplicationRuntime(config, resources, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	handler := startup.server.(*http.Server).Handler
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(subject, key string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/v1/runs", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token(subject, "ci"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("checkout POST status = %d, want %d: %s", w.Code, want, w.Body)
		}
		return w
	}
	submit("unbound", "foreign-checkout-workflow", 401)
	var count int
	if err := writer.QueryRow(t.Context(), "SELECT count(*) FROM perfeng_control.runs").Scan(&count); err != nil || count != 0 || len(fake.Actions()) != 0 {
		t.Fatalf("rejected checkout left state or Job calls: %d, %v", count, err)
	}

	created := submit("pipeline", "authorized-checkout-workflow", 201)
	var snapshot run.Run
	if err := json.Unmarshal(created.Body.Bytes(), &snapshot); err != nil || snapshot.State != run.StateCreated || snapshot.Request != request {
		t.Fatalf("checkout accepted snapshot = %v, %v", snapshot, err)
	}
	reader := serviceaccess.Identity{Issuer: issuer, ID: "reader"}
	binding, err := repository.GetServiceRunBinding(t.Context(), reader, snapshot.ID)
	if err != nil || binding.Service != (serviceaccess.Identity{Issuer: "urn:services", ID: "checkout"}) ||
		binding.Creator != (serviceaccess.Identity{Issuer: issuer, ID: "pipeline"}) ||
		binding.OwnerPrincipal != serviceaccess.NamedCheckoutOwner || binding.CreatorKind != "CI" {
		t.Fatalf("accepted binding = %v, %v", binding, err)
	}

	// Compose the same worker stages as startup with the fixture bytes standing
	// in for the object-store SDK and the fake batch API completing the Jobs.
	evidence := newMixedEvidence(t, entry, snapshot, "none")
	collectors, err := NewArtifactCollectors(evidence, reviewed, repository, nil, config.ArtifactVerification)
	if err != nil {
		t.Fatal(err)
	}
	controllers, err := NewKubernetesControllers(clients)
	if err != nil {
		t.Fatal(err)
	}
	executors, err := NewKubernetesExecutors(reviewed, repository, nil, controllers, collectors, resources.ExecutorConfig)
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan worker.Event, 1)
	reconciliation, err := NewReconciliationWorker(ReconciliationDependencies{
		Store: database, Jobs: reviewed, Controllers: controllers, Collectors: collectors, Executors: executors,
	}, func(event worker.Event) {
		select {
		case events <- event:
		default:
		}
	}, config.Worker, config.Reconciliation)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	stopped := make(chan error, 1)
	go func() { stopped <- reconciliation.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-stopped; !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			t.Error(err)
		}
	}()
	select {
	case event := <-events:
		t.Fatalf("checkout reconciliation failed at %s: %v", event.Operation, event.Err)
	case final := <-database.terminal:
		if final.State != run.StateCompleted || final.ID != snapshot.ID || final.Request.Policy != request.Policy {
			t.Fatalf("checkout terminal state = %v", final)
		}
	case <-ctx.Done():
		t.Fatal("checkout workflow did not complete before timeout")
	}
	calls := fake.Actions()
	var jobs int
	for _, call := range calls {
		if call.Matches("create", "jobs") {
			jobs++
		}
	}
	if jobs != 3 {
		t.Fatalf("checkout created %d Jobs, want execution, normalization and report", jobs)
	}

	report, err := repository.GetArtifact(t.Context(), serviceaccess.NamedCheckoutOwner, snapshot.ID, evidence.report.ID)
	if err != nil || report != evidence.report || report.RunID != snapshot.ID {
		t.Fatalf("durable registered report = %v, %v", report, err)
	}
	data, err := evidence.Read(t.Context(), report)
	if err != nil {
		t.Fatal(err)
	}
	var result analysisresult.Manifest
	if err := json.Unmarshal(data, &result); err != nil || result.RunID != snapshot.ID ||
		result.Policy.ID != request.Policy.ID || result.Policy.Version != request.Policy.Version || result.Policy.SHA256 != request.Policy.SHA256 {
		t.Fatalf("verified report Run and policy = %v, %v", result, err)
	}
	if replay := submit("pipeline", "authorized-checkout-workflow", 201); replay.Body.String() != created.Body.String() {
		t.Fatal("completed checkout lost the original acceptance receipt")
	}
}

type checkoutWorkflowStore struct {
	*postgres.Repository
	terminal chan run.Run
}

func (store *checkoutWorkflowStore) AdvanceClaim(ctx context.Context, lease run.Lease, revision int64, change run.Change) (run.Run, error) {
	snapshot, err := store.Repository.AdvanceClaim(ctx, lease, revision, change)
	if err == nil && snapshot.FinishedAt != nil {
		store.terminal <- snapshot
	}
	return snapshot, err
}

func checkoutWorkflowDatabase(t *testing.T) (*postgres.Repository, *pgx.Conn) {
	t.Helper()
	dsn := os.Getenv("PERFENG_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set PERFENG_TEST_DATABASE_URL to a loopback PostgreSQL admin database")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil || !checkoutLoopback(config.Host) {
		t.Fatal("invalid loopback test database configuration")
	}
	for _, fallback := range config.Fallbacks {
		if !checkoutLoopback(fallback.Host) {
			t.Fatal("non-loopback test database fallback")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal("cannot open disposable PostgreSQL admin connection")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := admin.Close(cleanup); err != nil {
			t.Error("cannot close disposable admin connection")
		}
	})
	address := url.URL{Scheme: "postgres", User: url.UserPassword(config.User, config.Password),
		Host: net.JoinHostPort(config.Host, strconv.Itoa(int(config.Port))), RawQuery: "sslmode=disable"}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal("cannot create disposable database identity")
	}
	name := "perfeng_checkout_" + hex.EncodeToString(suffix[:])
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal("cannot create disposable checkout database")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+name); err != nil {
			t.Error("cannot drop disposable checkout database")
		}
	})
	address.Path = "/" + name
	repository, err := postgres.Open(ctx, address.String())
	if err != nil {
		t.Fatal("cannot open disposable checkout repository")
	}
	t.Cleanup(func() {
		if err := repository.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	writer, err := pgx.Connect(ctx, address.String())
	if err != nil {
		t.Fatal("cannot open disposable checkout provisioning connection")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := writer.Close(cleanup); err != nil {
			t.Error("cannot close disposable checkout provisioning connection")
		}
	})
	return repository, writer
}

func checkoutLoopback(host string) bool {
	return host == "127.0.0.1" || host == "::1" || host == "localhost"
}
