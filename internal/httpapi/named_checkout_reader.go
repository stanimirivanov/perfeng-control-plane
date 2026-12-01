package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/stanimirivanov/perfeng-control-plane/internal/contract"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
)

const runPathPrefix = "/v1/runs/"

// NamedCheckoutReader resolves authorized, Service-scoped snapshots and directly
// registered checkout evidence. Each operation observes current authority.
type NamedCheckoutReader interface {
	// GetRun returns the ordinary Run snapshot for this actor or scoped absence.
	GetRun(context.Context, NamedIdentity, string) (run.Run, error)
	// ListArtifacts returns the Run's ordered native registrations or scoped absence.
	ListArtifacts(context.Context, NamedIdentity, string) ([]run.Artifact, error)
	// ReadArtifact returns fully verified original bytes or scoped, classified failure.
	ReadArtifact(ctx context.Context, identity NamedIdentity, runID, artifactID string) ([]byte, error)
}

// IsNamedCheckoutReadPath recognizes the three named read routes before
// credential selection, including routes containing an invalid identifier.
func IsNamedCheckoutReadPath(path string) bool {
	return namedCheckoutReadPath(path) != nil
}

func namedCheckoutReadPath(path string) []string {
	remainder, ok := strings.CutPrefix(path, runPathPrefix)
	if !ok {
		return nil
	}
	parts := strings.SplitN(remainder, "/", 5)
	if len(parts) == 1 || (len(parts) == 2 && parts[1] == "artifacts") ||
		(len(parts) == 4 && parts[1] == "artifacts" && parts[3] == "content") {
		return parts
	}
	return nil
}

// NewNamedCheckoutReadOperation adapts current Service-scoped reads to the
// existing snapshot and artifact envelopes and the original evidence byte profile.
func NewNamedCheckoutReadOperation(reader NamedCheckoutReader) NamedOperation {
	return func(w http.ResponseWriter, r *http.Request, identity NamedIdentity) {
		parts := namedCheckoutReadPath(r.URL.Path)
		if r.Method != http.MethodGet || parts == nil {
			fail(w, http.StatusNotFound, "NOT_FOUND")
			return
		}
		if identity.ActorKind != "HUMAN" {
			fail(w, http.StatusForbidden, "FORBIDDEN")
			return
		}
		runID := parts[0]
		if !contract.ValidID(runID) || !validNamedCheckoutReadRequest(r) {
			fail(w, http.StatusBadRequest, "BAD_REQUEST")
			return
		}

		ctx := r.Context()
		switch len(parts) {
		case 1:
			result, err := reader.GetRun(ctx, identity, runID)
			if checkoutReadOK(w, ctx, err) {
				writeJSON(w, http.StatusOK, result)
			}
		case 2:
			artifacts, err := reader.ListArtifacts(ctx, identity, runID)
			if checkoutReadOK(w, ctx, err) {
				writeArtifacts(w, artifacts)
			}
		case 4:
			artifactID := parts[2]
			if !reportArtifactID.MatchString(artifactID) {
				fail(w, http.StatusBadRequest, "BAD_REQUEST")
				return
			}
			body, err := reader.ReadArtifact(ctx, identity, runID, artifactID)
			if checkoutReadOK(w, ctx, err) {
				writeAnalysisReportBytes(w, body, runID, artifactID)
			}
		}
	}
}

func checkoutReadOK(w http.ResponseWriter, ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		failRepository(w, err)
		return false
	}
	return true
}

func validNamedCheckoutReadRequest(r *http.Request) bool {
	if r.URL.RawPath != "" || !validEvidenceReadRequest(r) {
		return false
	}
	for _, header := range []string{"X-Perfeng-Actor", "X-Perfeng-Caller", "X-Perfeng-Service", "X-Perfeng-Principal"} {
		if len(r.Header.Values(header)) != 0 {
			return false
		}
	}
	return true
}
