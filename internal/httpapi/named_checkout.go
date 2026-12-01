package httpapi

import (
	"context"
	"net/http"

	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
)

// NewNamedCheckoutOperation adapts authenticated admission to the ordinary
// CreateRun wire contract. The caller provides a current-authorization operation.
func NewNamedCheckoutOperation(
	accept func(context.Context, NamedIdentity, string, run.Request) (run.Accepted, error),
) NamedOperation {
	return func(w http.ResponseWriter, r *http.Request, identity NamedIdentity) {
		if r.URL.RawQuery != "" || r.URL.ForceQuery ||
			len(r.Header.Values("X-Perfeng-Actor")) != 0 || len(r.Header.Values("X-Perfeng-Caller")) != 0 ||
			len(r.Header.Values("X-Perfeng-Service")) != 0 || len(r.Header.Values("X-Perfeng-Principal")) != 0 {
			fail(w, http.StatusBadRequest, "BAD_REQUEST")
			return
		}
		serveCreate(w, r, func(ctx context.Context, key string, request run.Request) (run.Accepted, error) {
			return accept(ctx, identity, key, request)
		})
	}
}
