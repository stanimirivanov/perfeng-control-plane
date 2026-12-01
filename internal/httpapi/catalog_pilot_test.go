package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stanimirivanov/perfeng-control-plane/internal/baseline"
	"github.com/stanimirivanov/perfeng-control-plane/internal/contract"
)

// TestServeCatalogPilot is a disposable provider entry point used by Argus CI.
// With no explicit pilot mode, the regular provider suite skips it.
func TestServeCatalogPilot(t *testing.T) {
	mode := os.Getenv("PERFENG_CATALOG_PILOT")
	if mode == "" {
		t.Skip("disposable Release Verification provider")
	}
	staging := mode == "staging-single" || mode == "staging-multi"
	if mode != "multi" && mode != "single" && !staging {
		t.Fatal("expected multi, single, staging-single or staging-multi fixture mode")
	}
	token := "local-catalog-pilot"
	if staging {
		token = os.Getenv("PERFENG_CATALOG_STAGING_TOKEN")
		if strings.TrimSpace(token) == "" {
			t.Fatal("staging catalog requires a dedicated fixture credential")
		}
	}
	var seed []struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&seed); err != nil {
		t.Fatal(err)
	}
	h, now := catalogHandler(t)
	*now = time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	if staging {
		h.catalog.now = time.Now
	}
	h.authenticate = func(_ context.Context, supplied string) (Identity, error) {
		if supplied != token {
			return Identity{}, errors.New("unknown fixture credential")
		}
		return Identity{Principal: "argus-service", ReadCatalog: true}, nil
	}
	issuer := "https://provider.example/identity"
	items := []map[string]any{}
	var filler int
	switch mode {
	case "multi":
		filler = catalogPageSize
	case "staging-multi":
		filler = 2 * catalogPageSize
	}
	for i := range filler {
		items = append(items, map[string]any{"kind": "environment", "state": "ACTIVE", "displayName": "filler environment",
			"reference": contract.CatalogReference{CatalogIdentity: contract.CatalogIdentity{Issuer: issuer, ID: "pilot-env-" + strconv.Itoa(i)}, Revision: "1", SHA256: strings.Repeat("a", 64)}})
	}
	for _, page := range seed {
		items = append(items, page.Items...)
	}
	h.catalog.source = catalogSourceFunc(func(_ context.Context, _ string, _ func(context.Context, string, string) (baseline.Record, error)) (contract.CatalogProjection, error) {
		return contract.CatalogProjection{Issuer: issuer, PrincipalIssuer: "https://auth.example/tenant", ProducerVersion: "1.0.0", Items: items}, nil
	})
	var handler http.Handler = h
	if staging {
		if truncateStagingCatalog && mode == "staging-multi" {
			handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				serveTruncatedCatalogPilot(h, w, r)
			})
		}
		if marker := os.Getenv("PERFENG_CATALOG_STAGING_MARKER"); marker != "" {
			fixture := handler
			handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Staging-Catalog-Marker", marker)
				http.SetCookie(w, &http.Cookie{Name: "synthetic-staging-marker", Value: marker})
				fixture.ServeHTTP(w, r)
			})
		}
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	fmt.Println(server.URL + "/v1/performance-catalog")
	// The parent owns the process lifetime. The upper bound avoids leaked
	// fixture processes even when their caller is interrupted.
	time.Sleep(55 * time.Second)
}
