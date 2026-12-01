package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5"

	"github.com/stanimirivanov/perfeng-control-plane/internal/contract"
	"github.com/stanimirivanov/perfeng-control-plane/internal/objectstore"
	"github.com/stanimirivanov/perfeng-control-plane/internal/postgres"
	"github.com/stanimirivanov/perfeng-control-plane/internal/registry"
	"github.com/stanimirivanov/perfeng-control-plane/internal/reportcontent"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
)

func TestNamedCheckoutReader(t *testing.T) {
	repository, writer := checkoutWorkflowDatabase(t)
	runtimeDSN, runtimeRole := checkoutReaderLogin(t, writer)
	issuer, caFile, token := checkoutTokenFixture(t)
	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := writer.Exec(t.Context(), statement, args...); err != nil {
			t.Fatalf("cannot provision disposable reader data: %v", err)
		}
	}
	exec(`INSERT INTO perfeng_control.identity_enrollments VALUES
		($1,'pipeline','CI',true,'review/385'), ($1,'developer','HUMAN',true,'review/388'),
		($1,'other','HUMAN',true,'review/388')`, issuer)
	exec(`INSERT INTO perfeng_control.identity_delegations VALUES
		($1,'pipeline','client:ci',true,'review/385'), ($1,'developer','client:console',true,'review/388'),
		($1,'other','client:console',true,'review/388')`, issuer)
	exec(`INSERT INTO perfeng_control.service_grants VALUES
		('urn:services','checkout',$1,'pipeline','run:create',true,'review/385'),
		('urn:services','checkout',$1,'developer','run:read',true,'review/388')`, issuer)

	_, entries, runs := mixedBundleFixture(t)
	entry, request := entries[0], runs[0].Request
	entry.Principals = append(entry.Principals, serviceaccess.NamedCheckoutOwner)
	reviewed, err := registry.NewReportPolicyRegistry([]registry.ReportPolicyEntry{entry})
	if err != nil {
		t.Fatal(err)
	}
	config := validApplicationConfig(t)
	writeMixedJSON(t, config.Authentication.CredentialFile, map[string]any{
		"schemaVersion": 1,
		"credentials": []map[string]any{{
			"tokenSha256": fmt.Sprintf("%x", sha256.Sum256([]byte("legacy-reader-fixture"))),
			"principal":   "operator", "permissions": []string{"runs:read"},
		}},
	})
	config.NamedCheckoutConfigFile = filepath.Join(t.TempDir(), "checkout.json")
	mount := namedCheckoutFile{
		SchemaVersion: 1, Issuer: issuer, Audience: "checkout-api", JWKSEndpoint: issuer + "/keys",
		CAFile: caFile, Subject: "pipeline", ClientID: "ci", ReaderClientID: "console",
		ServiceIssuer: "urn:services", ServiceID: "checkout", ReviewReference: "review/385",
		Profile: request.Profile, Catalogue: request.Catalogue, Environment: request.Environment, Policy: request.Policy,
	}
	writeMixedJSON(t, config.NamedCheckoutConfigFile, mount)
	builders := validStartupResourceBuilders(t, nil, repository)
	builders.authentication = NewAuthentication
	builders.database = func(ctx context.Context, _ DatabaseConfig) (Database, error) {
		return postgres.Open(ctx, runtimeDSN)
	}
	bucket := &namedReaderBucket{}
	builders.artifactStorage = func(context.Context, ArtifactStorageConfig) (*ArtifactStorageResources, error) {
		store, err := objectstore.NewS3ArtifactAccess(bucket, objectstore.S3ArtifactAccessConfig{
			Bucket: "perfeng-example", RawManifestFormat: "raw-result/v2", MaximumReadBytes: 1 << 20,
		})
		return &ArtifactStorageResources{Access: store, UploadSigner: startupUploadSignerStub{}}, err
	}
	builders.registry = func(RegistryConfig, ArtifactVerificationConfig) (*registry.ReportPolicyRegistry, error) {
		return reviewed, nil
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
	var logOutput bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logOutput, nil))
	start := func(config ApplicationConfig, resources *StartupResources) http.Handler {
		t.Helper()
		startup, err := NewApplicationRuntime(config, resources, logger)
		if err != nil {
			t.Fatal(err)
		}
		return startup.server.(*http.Server).Handler
	}
	handler := start(config, resources)
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	ci := token("pipeline", "ci")
	submitCI := func(t *testing.T, key string) (*httptest.ResponseRecorder, run.Run) {
		t.Helper()
		post := httptest.NewRequest(http.MethodPost, "/v1/runs", bytes.NewReader(body))
		post.Header.Set("Authorization", "Bearer "+ci)
		post.Header.Set("Content-Type", "application/json")
		post.Header.Set("Idempotency-Key", key)
		created := httptest.NewRecorder()
		handler.ServeHTTP(created, post)
		var snapshot run.Run
		if err := json.Unmarshal(created.Body.Bytes(), &snapshot); err != nil || created.Code != http.StatusCreated || snapshot.ID == "" {
			t.Fatalf("cannot submit named checkout: %d %v", created.Code, err)
		}
		return created, snapshot
	}
	created, snapshot := submitCI(t, "fixture-named-checkout-reader")

	get := func(t *testing.T, path, credential string, want int, change ...func(*http.Request)) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+credential)
		for _, update := range change {
			update(req)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != want || response.Header().Get("Cache-Control") != "no-store" ||
			response.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("GET %s = %d, want %d: %s", path, response.Code, want, response.Body)
		}
		if want >= 400 {
			forbidden := []string{"s3://", "candidateArtifact", credential, "object unavailable", snapshot.ID}
			for _, value := range forbidden {
				if strings.Contains(response.Body.String(), value) {
					t.Fatalf("GET %s exposed internal data", path)
				}
			}
			if response.Header().Get("Content-Digest") != "" || response.Header().Get("X-Perfeng-Run-Id") != "" {
				t.Fatalf("GET %s exposed evidence headers on failure", path)
			}
		}
		return response
	}
	developer := token("developer", "console")
	path := "/v1/runs/" + snapshot.ID
	t.Run("reader requires the Service grant table privilege", func(t *testing.T) {
		get(t, path, developer, 500)
	})
	exec(`GRANT SELECT ON perfeng_control.service_grants TO ` + runtimeRole)
	response := get(t, path, developer, 200)
	if !bytes.Equal(response.Body.Bytes(), created.Body.Bytes()) {
		t.Fatal("reader did not receive the exact ordinary Run snapshot")
	}
	get(t, path, "legacy-reader-fixture", 401)
	get(t, path, ci, 403)
	get(t, path, token("other", "console"), 404)

	original, err := contract.ReportContentFiles.ReadFile("report-content/examples/analysis/slo-pass-regression-fail.json")
	if err != nil {
		t.Fatal(err)
	}
	// Bind the reviewed fixture to the freshly allocated checkout, preserving
	// the original JSON representation for every field outside the binding.
	original = []byte(strings.NewReplacer(
		"perf-20260902-130000-a1b2c3d5", snapshot.ID,
		`"testId": "search-browser"`, `"testId": "`+request.TestSuite+`"`,
		`"id": "search-browser"`, `"id": "`+request.Policy.ID+`"`,
		`"version": "1.0.0"`, `"version": "`+request.Policy.Version+`"`,
		"566a9d13e277db0b492c4a7b55294a2e479c9d449768317c072f0f4dda988646", request.Policy.SHA256,
	).Replace(string(original)))
	digest := sha256.Sum256(original)
	key := "runs/" + snapshot.ID + "/analysis/result.json"
	bucket.set(key, original)
	report := run.Artifact{
		ID: "88888888-8888-4888-8888-888888888888", RunID: snapshot.ID, Kind: "normalized",
		URI: "s3://perfeng-example/" + key, SHA256: fmt.Sprintf("%x", digest), SizeBytes: int64(len(original)),
		MediaType: "application/json", Format: "analysis-result/v1",
	}
	if err := repository.RegisterArtifact(t.Context(), serviceaccess.NamedCheckoutOwner, report); err != nil {
		t.Fatal(err)
	}

	listPath := path + "/artifacts"
	contentPath := listPath + "/" + report.ID + "/content"
	var collection struct{ Artifacts []run.Artifact }
	listed := get(t, listPath, developer, 200)
	if err := json.Unmarshal(listed.Body.Bytes(), &collection); err != nil || len(collection.Artifacts) != 1 || collection.Artifacts[0] != report {
		t.Fatalf("artifact metadata did not match the retained registration: %v", err)
	}
	download := get(t, contentPath, developer, 200)
	if !bytes.Equal(download.Body.Bytes(), original) {
		t.Fatal("download changed the registered bytes")
	}
	for _, name := range []string{"Content-Encoding", "Content-Range", "Location", "Content-Location", "ETag"} {
		if len(download.Header().Values(name)) != 0 {
			t.Errorf("download included %s", name)
		}
	}
	for name, value := range map[string]string{
		"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff",
		"Content-Type": "application/octet-stream", "Content-Length": strconv.Itoa(len(original)),
		"Content-Digest":                "sha-256=:" + base64.StdEncoding.EncodeToString(digest[:]) + ":",
		"X-Perfeng-Evidence-Media-Type": "application/json", "X-Perfeng-Evidence-Format": "analysis-result/v1",
		"X-Perfeng-Run-Id": snapshot.ID, "X-Perfeng-Artifact-Id": report.ID, "X-Perfeng-Artifact-Run-Id": report.RunID,
	} {
		if values := download.Header().Values(name); len(values) != 1 || values[0] != value {
			t.Errorf("%s = %q, want %q", name, values, value)
		}
	}

	assertReadAudit := func(t *testing.T, want map[string]string, forbidden ...string) {
		t.Helper()
		var entry map[string]any
		if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
			t.Fatalf("expected one named read audit record: %v", err)
		}
		for key, value := range want {
			if entry[key] != value {
				t.Errorf("audit field %s = %v, want %s", key, entry[key], value)
			}
		}
		for _, value := range forbidden {
			if strings.Contains(logOutput.String(), value) {
				t.Fatal("named read audit included excluded data")
			}
		}
	}

	t.Run("audit authorized and scoped denied reads", func(t *testing.T) {
		logOutput.Reset()
		get(t, contentPath, developer, 200)
		assertReadAudit(t, map[string]string{
			"msg": "named checkout read", "operation": "read_artifact", "outcome": "ok",
			"service_issuer": "urn:services", "service_id": "checkout",
			"actor_issuer": issuer, "actor_id": "developer", "caller_issuer": issuer, "caller_id": "client:console",
			"run_id": snapshot.ID, "artifact_id": report.ID, "creator_issuer": issuer, "creator_id": "pipeline",
		}, developer, ci, report.URI, "candidateArtifact")

		unrelated := token("other", "console")
		logOutput.Reset()
		get(t, contentPath, unrelated, 404)
		assertReadAudit(t, map[string]string{
			"msg": "named checkout read", "operation": "read_artifact", "outcome": "not_found",
			"actor_id": "other", "caller_id": "client:console", "service_id": "checkout",
			"run_id": snapshot.ID, "artifact_id": report.ID,
		}, unrelated, report.URI, "creator_issuer", "creator_id", "pipeline")
	})

	t.Run("syntax rejects before storage", func(t *testing.T) {
		reads := bucket.calls
		for _, header := range []string{
			"Range", "If-Range", "If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "X-Perfeng-Service",
		} {
			get(t, contentPath, developer, 400, func(r *http.Request) { r.Header.Set(header, "untrusted") })
		}
		get(t, contentPath+"?", developer, 400)
		get(t, contentPath+"?uri=s3://internal/secret", developer, 400)
		get(t, path+"/artifacts/invalid/content", developer, 400)
		get(t, strings.Replace(path, "perf-", "%70erf-", 1), developer, 400)
		get(t, contentPath, developer, 400, func(r *http.Request) {
			r.Body = io.NopCloser(strings.NewReader("untrusted request body"))
		})
		if bucket.calls != reads {
			t.Fatal("invalid selection accessed storage")
		}
	})

	revoke := func(enabled bool) {
		exec(`UPDATE perfeng_control.service_grants SET enabled=$2 WHERE
			service_issuer='urn:services' AND service_id='checkout' AND actor_issuer=$1 AND actor_id='developer' AND permission='run:read'`,
			issuer, enabled)
	}
	t.Run("scope and next-request revocation", func(t *testing.T) {
		foreign := serviceaccess.CheckoutAuthority{
			Service: serviceaccess.Identity{Issuer: "urn:services", ID: "other"},
			Actor:   serviceaccess.Identity{Issuer: issuer, ID: "pipeline"},
			Caller:  serviceaccess.Identity{Issuer: issuer, ID: "client:ci"}, ReviewReference: "review/385",
		}
		exec(`INSERT INTO perfeng_control.service_grants VALUES
			('urn:services','other',$1,'pipeline','run:create',true,'review/385'),
			('urn:services','other',$1,'developer','run:read',true,'review/388')`, issuer)
		foreignRun, err := repository.AcceptNamedCheckout(t.Context(), foreign, "fixture-foreign-service", request)
		if err != nil {
			t.Fatal(err)
		}
		legacyRun, err := repository.Accept(t.Context(), "operator", "fixture-legacy-read-run", request, run.ExecutionTargetKubernetes)
		if err != nil {
			t.Fatal(err)
		}
		related := foreign
		related.Service.ID = "checkout"
		otherRun, err := repository.AcceptNamedCheckout(t.Context(), related, "fixture-other-run-same-service", request)
		if err != nil {
			t.Fatal(err)
		}
		reads := bucket.calls
		scoped404 := func(path, token string) {
			t.Helper()
			response := get(t, path, token, 404)
			var body struct{ Code, Message, RequestID string }
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
				body.Code != "NOT_FOUND" || body.Message != "Not Found" || body.RequestID == "" {
				t.Fatalf("GET %s did not use the uniform scoped envelope: %v", path, err)
			}
		}
		unknownRun := unknownFixtureRun(snapshot.ID)
		for _, suffix := range []string{"", "/artifacts", "/artifacts/" + report.ID + "/content"} {
			scoped404("/v1/runs/"+foreignRun.Run.ID+suffix, developer)
			scoped404("/v1/runs/"+legacyRun.Run.ID+suffix, developer)
			scoped404("/v1/runs/"+unknownRun+suffix, developer)
			scoped404(path+suffix, token("other", "console"))
		}
		empty := get(t, "/v1/runs/"+otherRun.Run.ID+"/artifacts", developer, 200)
		if empty.Body.String() != "{\"artifacts\":[]}\n" {
			t.Fatal("empty artifact collection lost the native wire shape")
		}
		scoped404("/v1/runs/"+otherRun.Run.ID+"/artifacts/"+report.ID+"/content", developer)
		scoped404(listPath+"/11111111-1111-4111-8111-111111111111/content", developer)
		exec(`UPDATE perfeng_control.identity_delegations SET enabled=false WHERE issuer=$1 AND actor_id='developer'`, issuer)
		scoped404(contentPath, developer)
		exec(`UPDATE perfeng_control.identity_delegations SET enabled=true WHERE issuer=$1 AND actor_id='developer'`, issuer)
		revoke(false)
		for _, suffix := range []string{"", "/artifacts", "/artifacts/" + report.ID + "/content"} {
			scoped404(path+suffix, developer)
		}
		revoke(true)
		if bucket.calls != reads {
			t.Fatal("a denied read touched object storage")
		}
	})

	t.Run("rollback only the reader mount option", func(t *testing.T) {
		legacyRun, err := repository.Accept(t.Context(), "operator", "fixture-rollback-legacy-run", request, run.ExecutionTargetKubernetes)
		if err != nil {
			t.Fatal(err)
		}
		rollback := mount
		rollback.ReaderClientID = ""
		rollbackConfig := config
		rollbackConfig.NamedCheckoutConfigFile = filepath.Join(t.TempDir(), "checkout.json")
		writeMixedJSON(t, rollbackConfig.NamedCheckoutConfigFile, rollback)
		rollbackResources, err := newStartupResources(t.Context(), rollbackConfig, builders)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := rollbackResources.Close(); err != nil {
				t.Error(err)
			}
		})
		previous := handler
		handler = start(rollbackConfig, rollbackResources)
		defer func() { handler = previous }()

		legacyPath := "/v1/runs/" + legacyRun.Run.ID
		get(t, legacyPath, "legacy-reader-fixture", 200)
		get(t, legacyPath+"/artifacts", "legacy-reader-fixture", 200)
		get(t, path, "legacy-reader-fixture", 404)
		get(t, path, developer, 401)
		_, afterRollback := submitCI(t, "fixture-ci-create-after-reader-rollback")
		if afterRollback.ID == snapshot.ID {
			t.Fatal("signed CI did not create a fresh Run after reader rollback")
		}
	})

	t.Run("verified report and creator-only report are independent", func(t *testing.T) {
		exec(`INSERT INTO perfeng_control.service_grants VALUES ('urn:services','checkout',$1,'pipeline','run:read',true,'review/388')`, issuer)
		resources.NamedReportIdentity = resources.namedCheckout.authenticator
		handler = start(config, resources)
		creatorPath := strings.TrimSuffix(contentPath, "/content") + "/report-content"
		get(t, creatorPath, developer, 404)
		get(t, creatorPath, ci, 200)
		get(t, contentPath, ci, 403)
		get(t, contentPath, developer, 200)
		resources.NamedReportIdentity = nil
		handler = start(config, resources)
	})

	t.Run("refused objects release no bytes", func(t *testing.T) {
		register := func(artifact run.Artifact) string {
			t.Helper()
			if err := repository.RegisterArtifact(t.Context(), serviceaccess.NamedCheckoutOwner, artifact); err != nil {
				t.Fatal(err)
			}
			return listPath + "/" + artifact.ID + "/content"
		}
		reads := bucket.calls
		unsupported := report
		unsupported.ID = "22222222-2222-4222-8222-222222222222"
		unsupported.Format = "normalized-result/v1"
		get(t, register(unsupported), developer, 422)
		unsupported.ID = "33333333-3333-4333-8333-333333333333"
		unsupported.Format = report.Format
		unsupported.MediaType = "application/zip"
		get(t, register(unsupported), developer, 422)
		oversize := report
		oversize.ID = "44444444-4444-4444-8444-444444444444"
		oversize.SizeBytes = reportcontent.MaxBytes + 1
		get(t, register(oversize), developer, 422)
		if bucket.calls != reads {
			t.Fatal("unsupported or advertised oversized evidence accessed storage")
		}

		for _, tc := range []struct {
			name string
			body []byte
			id   string
		}{
			{"schema", []byte(`{"runId":"` + snapshot.ID + `","candidateArtifact":{"runId":"` + snapshot.ID + `"}}`), "55555555-5555-4555-8555-555555555555"},
			{"report run", bytes.Replace(original, []byte(snapshot.ID), []byte(unknownFixtureRun(snapshot.ID)), 1), "66666666-6666-4666-8666-666666666666"},
			{"candidate run", bytes.Replace(original, candidateRunLink(snapshot.ID), candidateRunLink(unknownFixtureRun(snapshot.ID)), 1), "77777777-7777-4777-8777-777777777777"},
			{"retained policy", bytes.Replace(original, []byte(request.Policy.SHA256), []byte(strings.Repeat("a", 64)), 1), "99999999-9999-4999-8999-999999999999"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if bytes.Equal(tc.body, original) {
					t.Fatal("bad fixture is unchanged")
				}
				reg := report
				reg.ID, reg.SizeBytes, reg.SHA256 = tc.id, int64(len(tc.body)), fmt.Sprintf("%x", sha256.Sum256(tc.body))
				bucket.set(key, tc.body)
				get(t, register(reg), developer, 503)
			})
		}
		changedBytes := bytes.Clone(original)
		changedBytes[0] ^= 1
		bucket.set(key, changedBytes)
		get(t, contentPath, developer, 503)
		bucket.set(key, append(bytes.Clone(original), make([]byte, 4096)...))
		get(t, contentPath, developer, 503) // declared size mismatch
		bucket.declaredLength = int64(len(original))
		get(t, contentPath, developer, 503) // storage advertises the expected size but streams more
		if bucket.bytesRead != len(original)+1 {
			t.Fatalf("read %d bytes from overflowing storage stream", bucket.bytesRead)
		}
		bucket.set(key, original)
		bucket.failure = errors.New("object unavailable s3://private/fixture")
		get(t, contentPath, developer, 503)
		bucket.failure = nil
	})

	t.Run("object read deadline releases no evidence", func(t *testing.T) {
		boundedConfig := config
		boundedConfig.HTTPServer.WriteTimeout = time.Second
		previous := handler
		handler = start(boundedConfig, resources)
		defer func() { handler = previous }()

		var stopped error
		bucket.awaitRead = func(ctx context.Context) error {
			timer := time.NewTimer(3 * time.Second)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				stopped = ctx.Err()
			case <-timer.C:
				stopped = errors.New("storage deadline was not propagated")
			}
			return errors.New("object unavailable s3://private/deadline")
		}
		defer func() { bucket.awaitRead = nil }()
		logOutput.Reset()
		response := get(t, contentPath, developer, 503)
		var failure struct{ Code, Message, RequestID string }
		if err := json.Unmarshal(response.Body.Bytes(), &failure); err != nil ||
			failure.Code != "UNAVAILABLE" || failure.Message != "Service Unavailable" || failure.RequestID == "" {
			t.Fatalf("timed-out read did not return the safe unavailable response: %v", err)
		}
		if !errors.Is(stopped, context.DeadlineExceeded) || bucket.bytesRead != 0 {
			t.Fatalf("object read stopped with %v after streaming %d bytes", stopped, bucket.bytesRead)
		}
		assertReadAudit(t, map[string]string{
			"outcome": "unavailable", "actor_id": "developer", "run_id": snapshot.ID, "artifact_id": report.ID,
		}, developer, "s3://", "object unavailable", "candidateArtifact", "creator_id")
	})

	t.Run("revocation during object read", func(t *testing.T) {
		bucket.beforeRead = func() { revoke(false) }
		logOutput.Reset()
		get(t, contentPath, developer, 404)
		assertReadAudit(t, map[string]string{"outcome": "not_found"}, "creator_id", "creator_issuer", "pipeline")
		bucket.beforeRead = nil
		revoke(true)
	})

	t.Run("CI rotation preserves the retained Run", func(t *testing.T) {
		rotated := namedCheckoutFile{
			SchemaVersion: 1, Issuer: issuer, Audience: "checkout-api", JWKSEndpoint: issuer + "/keys",
			CAFile: caFile, Subject: "rotated-pipeline", ClientID: "rotated-ci", ReaderClientID: "console",
			ServiceIssuer: "urn:services", ServiceID: "checkout", ReviewReference: "review/385",
			Profile: request.Profile, Catalogue: request.Catalogue, Environment: request.Environment, Policy: request.Policy,
		}
		writeMixedJSON(t, config.NamedCheckoutConfigFile, rotated)
		rotatedMount, err := loadNamedCheckoutMount(config.NamedCheckoutConfigFile, reviewed)
		if err != nil {
			t.Fatal(err)
		}
		previous := resources.namedCheckout
		resources.namedCheckout, err = newNamedCheckoutRuntime(rotatedMount, resources.Database, reviewed)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			resources.namedCheckout.authenticator.Stop()
			resources.namedCheckout = previous
		}()
		handler = start(config, resources)
		exec(`UPDATE perfeng_control.service_grants SET enabled=false
			WHERE service_id='checkout' AND actor_id='pipeline' AND permission='run:create'`)
		logOutput.Reset()
		get(t, contentPath, developer, 200)
		assertReadAudit(t, map[string]string{"outcome": "ok", "creator_id": "pipeline"}, "rotated-pipeline")
	})
}

// checkoutReaderLogin applies the documented runtime grants used by these
// routes. The schema owner provisions fixtures and grants on a separate connection.
func checkoutReaderLogin(t *testing.T, writer *pgx.Conn) (dsn, quotedRole string) {
	t.Helper()
	config := writer.Config()
	role := "reader_" + config.Database
	quotedRole = pgx.Identifier{role}.Sanitize()
	if _, err := writer.Exec(t.Context(), "CREATE ROLE "+quotedRole+" LOGIN"); err != nil {
		t.Fatal("cannot create disposable reader runtime login")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := writer.Exec(ctx, "DROP OWNED BY "+quotedRole); err != nil {
			t.Error("cannot remove disposable reader runtime grants")
		}
		if _, err := writer.Exec(ctx, "DROP ROLE "+quotedRole); err != nil {
			t.Error("cannot remove disposable reader runtime login")
		}
	})
	for _, grant := range []string{
		`GRANT USAGE ON SCHEMA perfeng_control TO `,
		`GRANT SELECT, INSERT, UPDATE ON perfeng_control.runs, perfeng_control.create_bindings TO `,
		`GRANT SELECT ON perfeng_control.artifacts TO `,
		`GRANT SELECT ON perfeng_control.identity_enrollments, perfeng_control.identity_delegations,
			perfeng_control.run_services TO `,
		`GRANT EXECUTE ON FUNCTION perfeng_control.lock_named_checkout_authority(text,text,text,text,text),
			perfeng_control.bind_named_checkout(text,text,text,text,text,text,text,text) TO `,
	} {
		if _, err := writer.Exec(t.Context(), grant+quotedRole); err != nil {
			t.Fatal("cannot grant disposable reader runtime privileges")
		}
	}
	address := url.URL{Scheme: "postgres", User: url.User(role), Path: "/" + config.Database,
		Host: net.JoinHostPort(config.Host, strconv.Itoa(int(config.Port))), RawQuery: "sslmode=disable"}
	return address.String(), quotedRole
}

func candidateRunLink(runID string) []byte {
	return []byte(fmt.Sprintf(`"runId": "%s",
    "kind"`, runID))
}

func unknownFixtureRun(runID string) string {
	suffix := "deadbeef"
	if strings.HasSuffix(runID, suffix) {
		suffix = "deadbef0"
	}
	return runID[:len(runID)-8] + suffix
}

type namedReaderBucket struct {
	objectstore.S3HeadObjectAPI
	key            string
	content        []byte
	declaredLength int64
	failure        error
	beforeRead     func()
	awaitRead      func(context.Context) error
	calls          int
	bytesRead      int
}

func (bucket *namedReaderBucket) set(key string, data []byte) {
	bucket.key = key
	bucket.content = data
	bucket.declaredLength = int64(len(data))
}

func (bucket *namedReaderBucket) GetObject(ctx context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	bucket.calls++
	bucket.bytesRead = 0
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) <= 0 || aws.ToString(in.Key) != bucket.key || aws.ToString(in.Bucket) != "perfeng-example" {
		return nil, run.ErrUnavailable
	}
	if bucket.beforeRead != nil {
		bucket.beforeRead()
	}
	if bucket.awaitRead != nil {
		return nil, bucket.awaitRead(ctx)
	}
	if bucket.failure != nil {
		return nil, bucket.failure
	}
	reader := &observedObjectRead{Reader: bytes.NewReader(bucket.content), count: &bucket.bytesRead}
	return &s3.GetObjectOutput{
		Body: io.NopCloser(reader), ContentType: aws.String("application/json"), ContentLength: aws.Int64(bucket.declaredLength),
	}, nil
}

type observedObjectRead struct {
	io.Reader
	count *int
}

func (reader *observedObjectRead) Read(buffer []byte) (int, error) {
	count, err := reader.Reader.Read(buffer)
	*reader.count += count
	return count, err
}
