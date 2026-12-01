package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/stanimirivanov/perfeng-control-plane/internal/httpapi"
	"github.com/stanimirivanov/perfeng-control-plane/internal/reportcontent"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
)

type namedCheckoutReadStore interface {
	// GetNamedCheckoutReadScope resolves the retained owner and original CI creator with
	// current HUMAN enrollment, caller delegation and selected Service grant.
	// An unrelated, revoked, missing or unbound Run returns run.ErrNotFound.
	GetNamedCheckoutReadScope(ctx context.Context, service, actor, caller serviceaccess.Identity, runID string) (string, serviceaccess.Identity, error)
}

type namedCheckoutReader struct {
	database Database
	scope    namedCheckoutReadStore
	service  serviceaccess.Identity
	reports  *reportcontent.Reader
	logger   *slog.Logger
}

func composeNamedCheckoutReads(api http.Handler, resources *StartupResources, writeTimeout time.Duration, logger *slog.Logger) (http.Handler, error) {
	checkout := resources.namedCheckout
	if checkout == nil || checkout.readerClientID == "" {
		return api, nil
	}
	scope, ok := resources.Database.(namedCheckoutReadStore)
	if !ok {
		return nil, ErrInvalidConfiguration
	}
	reports, err := reportcontent.New(resources.Database, resources.ArtifactStorage, writeTimeout)
	if err != nil {
		return nil, err
	}
	reader := &namedCheckoutReader{
		database: resources.Database, scope: scope, service: checkout.authority.Service,
		reports: reports, logger: logger,
	}
	named, err := httpapi.NewNamedIdentityBoundary(true, checkout.authenticator.httpAuthenticate(true), httpapi.NewNamedCheckoutReadOperation(reader))
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && httpapi.IsNamedCheckoutReadPath(r.URL.Path) {
			budget := writeTimeout - min(time.Second, writeTimeout/2)
			ctx, cancel := context.WithTimeout(r.Context(), budget)
			defer cancel()
			named.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		api.ServeHTTP(w, r)
	}), nil
}

func (r *namedCheckoutReader) readScope(ctx context.Context, identity httpapi.NamedIdentity, runID string) (string, serviceaccess.Identity, error) {
	return r.scope.GetNamedCheckoutReadScope(ctx, r.service, identity.Actor, identity.Caller, runID)
}

// GetRun returns the ordinary Run snapshot after observing current named scope.
func (r *namedCheckoutReader) GetRun(ctx context.Context, identity httpapi.NamedIdentity, runID string) (_ run.Run, err error) {
	owner, creator, err := r.readScope(ctx, identity, runID)
	defer func() { r.audit(ctx, "get_run", identity, runID, "", creator, err) }()
	if err != nil {
		return run.Run{}, err
	}
	return r.ownedRun(ctx, owner, runID)
}

func (r *namedCheckoutReader) ownedRun(ctx context.Context, owner, runID string) (run.Run, error) {
	selected, err := r.database.Get(ctx, owner, runID)
	if err != nil {
		return run.Run{}, err
	}
	if selected.ID != runID || selected.Request.TestSuite != serviceaccess.CheckoutTestSuite {
		return run.Run{}, run.ErrUnavailable
	}
	return selected, nil
}

// ListArtifacts returns the directly registered metadata after observing current named scope.
func (r *namedCheckoutReader) ListArtifacts(ctx context.Context, identity httpapi.NamedIdentity, runID string) (_ []run.Artifact, err error) {
	owner, creator, err := r.readScope(ctx, identity, runID)
	defer func() { r.audit(ctx, "list_artifacts", identity, runID, "", creator, err) }()
	if err != nil {
		return nil, err
	}
	artifacts, err := r.database.ListArtifacts(ctx, owner, runID)
	if err != nil {
		return nil, err
	}
	for _, artifact := range artifacts {
		if artifact.RunID != runID || artifact.Validate() != nil {
			return nil, run.ErrUnavailable
		}
	}
	return artifacts, nil
}

// ReadArtifact verifies the scoped original report and observes authority again
// after storage I/O. It holds no database transaction across that I/O.
func (r *namedCheckoutReader) ReadArtifact(ctx context.Context, identity httpapi.NamedIdentity, runID, artifactID string) (_ []byte, err error) {
	owner, creator, err := r.readScope(ctx, identity, runID)
	defer func() { r.audit(ctx, "read_artifact", identity, runID, artifactID, creator, err) }()
	if err != nil {
		return nil, err
	}
	selected, err := r.ownedRun(ctx, owner, runID)
	if err != nil {
		return nil, err
	}
	body, readErr := r.reports.ReadCheckout(ctx, owner, selected, artifactID)
	if _, creator, err = r.readScope(ctx, identity, runID); err != nil {
		return nil, err
	}
	return body, readErr
}

func (r *namedCheckoutReader) audit(
	ctx context.Context, operation string, identity httpapi.NamedIdentity,
	runID, artifactID string, creator serviceaccess.Identity, err error,
) {
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	outcome := "internal_error"
	switch {
	case err == nil:
		outcome = "ok"
	case errors.Is(err, run.ErrNotFound):
		outcome = "not_found"
	case errors.Is(err, run.ErrValidation):
		outcome = "validation_failed"
	case errors.Is(err, run.ErrUnavailable), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		outcome = "unavailable"
	}
	attributes := []slog.Attr{
		slog.String("operation", operation), slog.String("outcome", outcome),
		slog.String("actor_issuer", identity.Actor.Issuer), slog.String("actor_id", identity.Actor.ID),
		slog.String("caller_issuer", identity.Caller.Issuer), slog.String("caller_id", identity.Caller.ID),
		slog.String("service_issuer", r.service.Issuer), slog.String("service_id", r.service.ID),
		slog.String("run_id", runID),
	}
	if artifactID != "" {
		attributes = append(attributes, slog.String("artifact_id", artifactID))
	}
	if creator.Valid() {
		attributes = append(attributes, slog.String("creator_issuer", creator.Issuer), slog.String("creator_id", creator.ID))
	}
	r.logger.LogAttrs(ctx, slog.LevelInfo, "named checkout read", attributes...)
}
