package postgres

import (
	"context"
	"database/sql"

	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
)

type namedCheckoutAdmission struct {
	authority  serviceaccess.CheckoutAuthority
	replayOnly bool
}

// ReplayNamedCheckout returns the original acceptance for a live exact key and
// current CI authority. False means a new request may be considered under the
// current registry. Revoked or foreign keys are never eligible for replacement.
func (r *Repository) ReplayNamedCheckout(
	ctx context.Context, authority serviceaccess.CheckoutAuthority, key string, request run.Request,
) (run.Accepted, bool, error) {
	return r.namedCheckout(ctx, authority, key, request, true)
}

// AcceptNamedCheckout atomically retains the normal Run and idempotency
// snapshot, its exact Service and original CI creator, and its caller audit.
// The caller supplies verified authority and a request approved by the registry.
func (r *Repository) AcceptNamedCheckout(
	ctx context.Context, authority serviceaccess.CheckoutAuthority, key string, request run.Request,
) (run.Accepted, error) {
	accepted, _, err := r.namedCheckout(ctx, authority, key, request, false)
	return accepted, err
}

func (r *Repository) namedCheckout(
	ctx context.Context, authority serviceaccess.CheckoutAuthority, key string, request run.Request, replayOnly bool,
) (run.Accepted, bool, error) {
	if !authority.Valid() || request.TestSuite != serviceaccess.CheckoutTestSuite {
		return run.Accepted{}, false, run.ErrForbidden
	}
	return r.accept(ctx, serviceaccess.NamedCheckoutOwner, key, request, run.ExecutionTargetKubernetes,
		&namedCheckoutAdmission{authority: authority, replayOnly: replayOnly})
}

func lockNamedCheckoutAuthority(ctx context.Context, tx *sql.Tx, a serviceaccess.CheckoutAuthority) error {
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT perfeng_control.lock_named_checkout_authority($1,$2,$3,$4,$5)`,
		a.Actor.Issuer, a.Actor.ID, a.Caller.ID, a.Service.Issuer, a.Service.ID).Scan(&allowed)
	return checkoutAuthorityResult(allowed, err)
}

func checkNamedCheckoutBinding(ctx context.Context, tx *sql.Tx, runID string, a serviceaccess.CheckoutAuthority) error {
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM perfeng_control.run_services
		WHERE run_id=$1 AND owner_principal=$2 AND service_issuer=$3 AND service_id=$4
			AND creator_issuer=$5 AND creator_id=$6 AND creator_kind='CI' AND caller_issuer=$5 AND caller_id=$7)`,
		runID, serviceaccess.NamedCheckoutOwner, a.Service.Issuer, a.Service.ID,
		a.Actor.Issuer, a.Actor.ID, a.Caller.ID).Scan(&allowed)
	return checkoutAuthorityResult(allowed, err)
}

func bindNamedCheckout(ctx context.Context, tx *sql.Tx, runID, key string, a serviceaccess.CheckoutAuthority) error {
	var bound bool
	err := tx.QueryRowContext(ctx, `SELECT perfeng_control.bind_named_checkout($1,$2,$3,$4,$5,$6,$7,$8)`,
		runID, key, a.Actor.Issuer, a.Actor.ID, a.Caller.ID, a.Service.Issuer, a.Service.ID, a.ReviewReference).Scan(&bound)
	return checkoutAuthorityResult(bound, err)
}

func checkoutAuthorityResult(allowed bool, err error) error {
	if err != nil {
		return storageError(err)
	}
	if !allowed {
		return run.ErrForbidden
	}
	return nil
}
