package app

import (
	"context"
	"net/http"
	"time"

	"github.com/stanimirivanov/perfeng-control-plane/internal/httpapi"
	"github.com/stanimirivanov/perfeng-control-plane/internal/reportcontent"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
)

type namedCheckoutReadStore interface {
	// GetNamedCheckoutReadOwner resolves the retained checkout owner with
	// current HUMAN enrollment, caller delegation and selected Service grant.
	// An unrelated, revoked, missing or unbound Run returns run.ErrNotFound.
	GetNamedCheckoutReadOwner(ctx context.Context, service, actor, caller serviceaccess.Identity, runID string) (string, error)
}

type namedCheckoutReader struct {
	database Database
	scope    namedCheckoutReadStore
	service  serviceaccess.Identity
	reports  *reportcontent.Reader
}

func composeNamedCheckoutReads(api http.Handler, resources *StartupResources, writeTimeout time.Duration) (http.Handler, error) {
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
	reader := &namedCheckoutReader{resources.Database, scope, checkout.authority.Service, reports}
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

func (r *namedCheckoutReader) owner(ctx context.Context, identity httpapi.NamedIdentity, runID string) (string, error) {
	return r.scope.GetNamedCheckoutReadOwner(ctx, r.service, identity.Actor, identity.Caller, runID)
}

// GetRun returns the ordinary Run snapshot after observing current named scope.
func (r *namedCheckoutReader) GetRun(ctx context.Context, identity httpapi.NamedIdentity, runID string) (run.Run, error) {
	owner, err := r.owner(ctx, identity, runID)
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
func (r *namedCheckoutReader) ListArtifacts(ctx context.Context, identity httpapi.NamedIdentity, runID string) ([]run.Artifact, error) {
	owner, err := r.owner(ctx, identity, runID)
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
func (r *namedCheckoutReader) ReadArtifact(ctx context.Context, identity httpapi.NamedIdentity, runID, artifactID string) ([]byte, error) {
	owner, err := r.owner(ctx, identity, runID)
	if err != nil {
		return nil, err
	}
	selected, err := r.ownedRun(ctx, owner, runID)
	if err != nil {
		return nil, err
	}
	body, readErr := r.reports.ReadCheckout(ctx, owner, selected, artifactID)
	if _, err := r.owner(ctx, identity, runID); err != nil {
		return nil, err
	}
	return body, readErr
}
