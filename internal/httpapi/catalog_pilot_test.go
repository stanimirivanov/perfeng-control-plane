package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	if mode != "multi" && mode != "single" {
		t.Fatal("expected multi or single fixture mode")
	}
	var seed []struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&seed); err != nil {
		t.Fatal(err)
	}
	h, now := catalogHandler(t)
	*now = time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	h.authenticate = func(_ context.Context, token string) (Identity, error) {
		if token != "local-catalog-pilot" {
			return Identity{}, errors.New("unknown fixture credential")
		}
		return Identity{Principal: "argus-service", ReadCatalog: true}, nil
	}
	issuer := "https://provider.example/identity"
	items := []map[string]any{}
	if mode == "multi" {
		for i := range catalogPageSize {
			items = append(items, map[string]any{"kind": "environment", "state": "ACTIVE", "displayName": "filler environment",
				"reference": contract.CatalogReference{CatalogIdentity: contract.CatalogIdentity{Issuer: issuer, ID: "pilot-env-" + strconv.Itoa(i)}, Revision: "1", SHA256: strings.Repeat("a", 64)}})
		}
	}
	for _, page := range seed {
		items = append(items, page.Items...)
	}
	h.catalog.source = catalogSourceFunc(func(_ context.Context, _ string, _ func(context.Context, string, string) (baseline.Record, error)) (contract.CatalogProjection, error) {
		return contract.CatalogProjection{Issuer: issuer, PrincipalIssuer: "https://auth.example/tenant", ProducerVersion: "1.0.0", Items: items}, nil
	})
	server := httptest.NewServer(h)
	defer server.Close()
	fmt.Println(server.URL + "/v1/performance-catalog")
	// The parent owns the process lifetime. The upper bound avoids leaked
	// fixture processes even when their caller is interrupted.
	time.Sleep(55 * time.Second)
}
