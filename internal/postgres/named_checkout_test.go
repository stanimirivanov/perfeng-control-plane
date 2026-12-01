package postgres

import (
	"errors"
	"net/url"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
)

func TestNamedCheckoutMigrationPreservesLegacyEvidence(t *testing.T) {
	owner := openTest(t, testDatabase(t))
	migrateBeforeVerification(t, owner, "0030_")
	insertLegacyBinding := func(service string) string {
		t.Helper()
		legacy := accepted(t, owner, "legacy-checkout", "create-"+service)
		if _, err := owner.db.ExecContext(testContext, `
			INSERT INTO perfeng_control.run_services
				(run_id, owner_principal, service_issuer, service_id, creator_issuer, creator_id, creator_kind, review_ref)
			VALUES ($1, 'legacy-checkout', 'urn:services', $2, 'urn:legacy', 'operator', 'HUMAN', 'review/import')
		`, legacy.Run.ID, service); err != nil {
			t.Fatal(err)
		}
		return legacy.Run.ID
	}
	const legacyService = "legacy-service"
	legacyRun := insertLegacyBinding(legacyService)
	if _, err := owner.db.ExecContext(testContext, `
		INSERT INTO perfeng_control.service_grants
			(service_issuer, service_id, actor_issuer, actor_id, permission, enabled, review_ref)
		VALUES ('urn:services', 'legacy-service', 'urn:legacy', 'operator', 'run:read', true, 'review/grant');
		UPDATE perfeng_control.service_grants SET enabled = false, review_ref = 'review/revoke'
		WHERE service_issuer = 'urn:services' AND service_id = 'legacy-service' AND actor_issuer = 'urn:legacy'
			AND actor_id = 'operator' AND permission = 'run:read';
	`); err != nil {
		t.Fatal(err)
	}
	legacyEvidence := func() (binding, audit string) {
		t.Helper()
		if err := owner.db.QueryRowContext(testContext, `
			SELECT to_jsonb(b) - 'caller_issuer' - 'caller_id'
			FROM perfeng_control.run_services b WHERE run_id = $1
		`, legacyRun).Scan(&binding); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := owner.db.QueryRowContext(testContext, `
			SELECT jsonb_agg(to_jsonb(a) - 'caller_issuer' - 'caller_id' ORDER BY sequence), count(*)
			FROM perfeng_control.service_access_audit a WHERE service_id = $1
		`, legacyService).Scan(&audit, &count); err != nil || count != 3 {
			t.Fatalf("legacy BIND_RUN, GRANT and REVOKE audit count = %d, %v", count, err)
		}
		return binding, audit
	}
	bindingBefore, auditBefore := legacyEvidence()

	if err := owner.Migrate(testContext); err != nil {
		t.Fatal(err)
	}
	if current, err := owner.Get(testContext, "legacy-checkout", legacyRun); err != nil || current.ID != legacyRun {
		t.Fatalf("legacy data after upgrade = %v, %v", current, err)
	}
	newRun := insertLegacyBinding("post-upgrade-service")
	if binding, audit := legacyEvidence(); binding != bindingBefore || audit != auditBefore {
		t.Fatal("upgrade changed existing binding or audit fields")
	}

	var bindingCount, auditCount, newAuditCount int
	if err := owner.db.QueryRowContext(testContext, `
		SELECT
			(SELECT count(*) FROM perfeng_control.run_services
				WHERE run_id IN ($1, $2) AND caller_issuer IS NULL AND caller_id IS NULL),
			(SELECT count(*) FROM perfeng_control.service_access_audit
				WHERE service_id = $3 AND caller_issuer IS NULL AND caller_id IS NULL),
			(SELECT count(*) FROM perfeng_control.service_access_audit
				WHERE operation = 'BIND_RUN' AND run_id = $2 AND service_id = 'post-upgrade-service'
					AND actor_issuer = 'urn:legacy' AND actor_id = 'operator' AND review_ref = 'review/import'
					AND caller_issuer IS NULL AND caller_id IS NULL)
	`, legacyRun, newRun, legacyService).Scan(&bindingCount, &auditCount, &newAuditCount); err != nil ||
		bindingCount != 2 || auditCount != 3 || newAuditCount != 1 {
		t.Fatalf("legacy bindings, pre-upgrade audit and post-upgrade audit = %d, %d, %d, %v",
			bindingCount, auditCount, newAuditCount, err)
	}
}

func TestNamedCheckoutAtomicAdmissionAndReplay(t *testing.T) {
	dsn := testDatabase(t)
	owner := openTest(t, dsn)
	if err := owner.Migrate(testContext); err != nil {
		t.Fatal(err)
	}

	runtime := serviceLogin(t, owner, dsn, "checkout")
	var login string
	if err := runtime.db.QueryRow("SELECT session_user").Scan(&login); err != nil {
		t.Fatal(err)
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := owner.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	role := pgx.Identifier{login}.Sanitize()
	exec(`GRANT SELECT, INSERT, UPDATE ON perfeng_control.runs, perfeng_control.create_bindings TO ` + role)
	exec(`GRANT SELECT ON perfeng_control.identity_enrollments,
		perfeng_control.identity_delegations, perfeng_control.run_services TO ` + role)
	exec(`GRANT EXECUTE ON FUNCTION perfeng_control.lock_named_checkout_authority(text,text,text,text,text),
		perfeng_control.bind_named_checkout(text,text,text,text,text,text,text,text) TO ` + role)

	authority := serviceaccess.CheckoutAuthority{
		Service:         serviceaccess.Identity{Issuer: "urn:services", ID: "checkout"},
		Actor:           serviceaccess.Identity{Issuer: "https://identity.example/realm", ID: "pipeline"},
		Caller:          serviceaccess.Identity{Issuer: "https://identity.example/realm", ID: "client:ci"},
		ReviewReference: "review/385",
	}
	request := testRequest(t)
	key := "named-checkout-key"
	accept := func(authority serviceaccess.CheckoutAuthority, key string, want error) run.Accepted {
		t.Helper()
		got, err := runtime.AcceptNamedCheckout(testContext, authority, key, request)
		if !errors.Is(err, want) {
			t.Fatalf("accept = %v, want %v", err, want)
		}
		return got
	}
	exec(`INSERT INTO perfeng_control.identity_enrollments VALUES ('https://identity.example/realm','pipeline','CI',true,'review/385');
		INSERT INTO perfeng_control.identity_delegations VALUES ('https://identity.example/realm','pipeline','client:ci',true,'review/385');
		INSERT INTO perfeng_control.service_grants VALUES ('urn:services','checkout','https://identity.example/realm','pipeline','run:read',true,'review/385')`)
	if enrolled, delegated, err := runtime.IdentityAdmission(testContext, authority.Actor, authority.Caller, "CI"); err != nil ||
		!enrolled || !delegated {
		t.Fatalf("runtime identity policy read = %v, %v, %v", enrolled, delegated, err)
	}
	accept(authority, key, run.ErrForbidden)
	exec(`INSERT INTO perfeng_control.service_grants VALUES ('urn:services','checkout','https://identity.example/realm','pipeline','run:create',true,'review/385')`)

	exec(`CREATE FUNCTION perfeng_control.reject_checkout_audit() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'fixture failure' USING ERRCODE = '55P03'; END $$;
		CREATE TRIGGER reject_checkout_audit BEFORE INSERT ON perfeng_control.service_access_audit
		FOR EACH ROW EXECUTE FUNCTION perfeng_control.reject_checkout_audit()`)
	accept(authority, key, run.ErrUnavailable)
	var count int
	if err := owner.db.QueryRow(`SELECT count(*) FROM perfeng_control.runs`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed audit left a new Run: %d, %v", count, err)
	}
	if _, found, err := runtime.ReplayNamedCheckout(testContext, authority, key, request); err != nil || found {
		t.Fatalf("failed audit left a replay: %v, %v", found, err)
	}
	exec(`DROP TRIGGER reject_checkout_audit ON perfeng_control.service_access_audit`)

	const concurrent = 4
	type attempt struct {
		value run.Accepted
		err   error
	}
	outcomes := make(chan attempt, concurrent)
	var submissions sync.WaitGroup
	for range concurrent {
		submissions.Go(func() {
			got, err := runtime.AcceptNamedCheckout(testContext, authority, key, request)
			outcomes <- attempt{got, err}
		})
	}
	submissions.Wait()
	close(outcomes)
	first := accept(authority, key, nil)
	for outcome := range outcomes {
		if outcome.err != nil || outcome.value != first {
			t.Fatalf("concurrent acceptance = %v, %v, want %v", outcome.value, outcome.err, first)
		}
	}
	if first.Run.ID == "" || first.Run.State != run.StateCreated || first.ExpiresAt.Sub(first.Run.CreatedAt).Hours() != 24 {
		t.Fatalf("initial acceptance = %v", first)
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	address, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid disposable database address")
	}
	address.User = url.User(login)
	runtime = openTest(t, address.String())
	got := accept(authority, key, nil)
	if got != first {
		t.Fatalf("reopened acceptance = %v, want %v", got, first)
	}
	binding, err := owner.GetServiceRunBinding(testContext, authority.Actor, first.Run.ID)
	if err != nil || binding.Service != authority.Service || binding.Creator != authority.Actor ||
		binding.CreatorKind != "CI" || binding.OwnerPrincipal != serviceaccess.NamedCheckoutOwner ||
		binding.ReviewReference != authority.ReviewReference {
		t.Fatalf("service binding = %v, %v", binding, err)
	}
	if err := owner.db.QueryRow(`SELECT count(*) FROM perfeng_control.service_access_audit
		WHERE operation='BIND_RUN' AND run_id=$1 AND actor_issuer=$2 AND actor_id=$3 AND caller_issuer=$2 AND caller_id=$4 AND administrator=$5`,
		first.Run.ID, authority.Actor.Issuer, authority.Actor.ID, authority.Caller.ID, login).Scan(&count); err != nil || count != 1 {
		t.Fatalf("accountable binding audit count = %d, %v", count, err)
	}

	changed := request
	changed.Candidate.GitSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := runtime.AcceptNamedCheckout(testContext, authority, key, changed); !errors.Is(err, run.ErrConflict) {
		t.Fatalf("different request replay = %v", err)
	}
	if _, err := runtime.Accept(testContext, serviceaccess.NamedCheckoutOwner, key, request, run.ExecutionTargetKubernetes); !errors.Is(err, run.ErrForbidden) {
		t.Fatalf("legacy alias attempt = %v", err)
	}
	foreign := authority
	foreign.Actor.ID = "other-pipeline"
	accept(foreign, "other-checkout-key", run.ErrForbidden)
	exec(`INSERT INTO perfeng_control.identity_enrollments VALUES ('https://identity.example/realm','other-pipeline','CI',true,'review/385');
		INSERT INTO perfeng_control.identity_delegations VALUES ('https://identity.example/realm','other-pipeline','client:ci',true,'review/385');
		INSERT INTO perfeng_control.service_grants VALUES ('urn:services','checkout','https://identity.example/realm','other-pipeline','run:create',true,'review/385')`)
	accept(foreign, key, run.ErrForbidden)
	exec(`UPDATE perfeng_control.create_bindings SET expires_at=clock_timestamp()-interval '1 second'
		WHERE principal='perfeng:named-checkout'`)
	accept(foreign, key, run.ErrForbidden)
	if _, found, err := runtime.ReplayNamedCheckout(testContext, authority, key, request); err != nil || found {
		t.Fatalf("expired key still replayed: %v, %v", found, err)
	}
	second := accept(authority, key, nil)
	if second.Run.ID == first.Run.ID {
		t.Fatal("same authority did not advance an expired key")
	}
	if retained, err := owner.GetServiceRunBinding(testContext, authority.Actor, first.Run.ID); err != nil || retained != binding {
		t.Fatalf("expired acceptance lost original binding: %v, %v", retained, err)
	}

	// A replay blocked on current grant policy must observe the committed
	// revocation and cannot disclose the original acceptance.
	revocation, err := owner.begin(testContext)
	if err != nil {
		t.Fatal(err)
	}
	defer revocation.Rollback()
	var blocker int
	if err := revocation.QueryRowContext(testContext, "SELECT pg_backend_pid()").Scan(&blocker); err != nil {
		t.Fatal(err)
	}
	if _, err := revocation.ExecContext(testContext, `UPDATE perfeng_control.service_grants
		SET enabled=false WHERE permission='run:create' AND actor_id='pipeline'`); err != nil {
		t.Fatal(err)
	}
	blocked := make(chan error, 1)
	go func() {
		_, _, err := runtime.ReplayNamedCheckout(testContext, authority, key, request)
		blocked <- err
	}()
	waitForDiscoveryLock(t, owner.db, blocker)
	if err := revocation.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-blocked; !errors.Is(err, run.ErrForbidden) {
		t.Fatalf("waiting replay = %v", err)
	}
	accept(authority, key, run.ErrForbidden)
	accept(authority, "another-checkout-key", run.ErrForbidden)
	for _, statement := range []string{
		`UPDATE perfeng_control.identity_enrollments SET enabled=false`,
		`UPDATE perfeng_control.identity_delegations SET enabled=false`,
		`UPDATE perfeng_control.service_grants SET enabled=true`,
		`UPDATE perfeng_control.service_access_audit SET review_ref='forged'`,
		`INSERT INTO perfeng_control.run_services (run_id) VALUES ('forged')`,
	} {
		if _, err := runtime.db.Exec(statement); err == nil {
			t.Fatalf("restricted runtime executed %s", statement)
		}
	}
}
