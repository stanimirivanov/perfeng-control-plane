package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stanimirivanov/perfeng-control-plane/internal/memory"
	"github.com/stanimirivanov/perfeng-control-plane/internal/registry"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
)

func TestNamedCheckoutStartupFailsClosedForMissingMount(t *testing.T) {
	config := validApplicationConfig(t)
	config.NamedCheckoutConfigFile = filepath.Join(t.TempDir(), "missing.json")
	resources, err := newStartupResources(t.Context(), config, validStartupResourceBuilders(t, nil, &startupDatabaseStub{}))
	if resources != nil || !errors.Is(err, ErrInvalidConfiguration) {
		t.Fatalf("configured missing mount = %v, %v", resources, err)
	}
}

func TestNamedCheckoutRuntimeSelectsOneAuthorityAndPreservesWire(t *testing.T) {
	_, entries, runs := mixedBundleFixture(t)
	entry, request := entries[0], runs[0].Request
	entry.Principals = append(entry.Principals, serviceaccess.NamedCheckoutOwner)
	alternate := entry
	alternate.Profile = "average"
	reviewed, err := registry.NewReportPolicyRegistry([]registry.ReportPolicyEntry{entry, alternate})
	if err != nil {
		t.Fatal(err)
	}
	issuer, caFile, token := checkoutTokenFixture(t)
	config := validApplicationConfig(t)
	digest := sha256.Sum256([]byte("legacy-checkout-fixture"))
	writeMixedJSON(t, config.Authentication.CredentialFile, map[string]any{
		"schemaVersion": 1,
		"credentials": []map[string]any{{
			"tokenSha256": hex.EncodeToString(digest[:]), "principal": "operator",
			"permissions": []string{"runs:create", "runs:read"},
		}},
	})
	store := &checkoutRuntimeStore{legacy: memory.New(nil), permit: true}
	builders := validStartupResourceBuilders(t, nil, store)
	builders.authentication = NewAuthentication
	builders.registry = func(RegistryConfig, ArtifactVerificationConfig) (*registry.ReportPolicyRegistry, error) {
		return reviewed, nil
	}
	start := func(config ApplicationConfig) http.Handler {
		t.Helper()
		resources, err := newStartupResources(t.Context(), config, builders)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := resources.Close(); err != nil {
				t.Error(err)
			}
		})
		runtime, err := NewApplicationRuntime(config, resources, testLogger())
		if err != nil {
			t.Fatal(err)
		}
		return runtime.server.(*http.Server).Handler
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	post := func(handler http.Handler, path, credential string, data []byte, change func(*http.Request), status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
		r.Header.Set("Authorization", "Bearer "+credential)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "fixture-checkout-key")
		if change != nil {
			change(r)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		if response.Code != status || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("POST %s = %d, want %d: %s", path, response.Code, status, response.Body)
		}
		if strings.Contains(response.Body.String(), credential) {
			t.Fatal("response contains credential")
		}
		return response
	}
	path := "/v1/runs"
	ci := token("pipeline", "ci")
	legacy := start(config)
	post(legacy, path, "legacy-checkout-fixture", body, nil, 201)
	post(legacy, path, ci, body, nil, 401)

	mount := namedCheckoutFile{
		SchemaVersion: 1, Issuer: issuer, Audience: "checkout-api", JWKSEndpoint: issuer + "/keys",
		CAFile: caFile, Subject: "pipeline", ClientID: "ci", ServiceIssuer: "urn:services", ServiceID: "checkout",
		ReviewReference: "review/385", Profile: request.Profile, Catalogue: request.Catalogue,
		Environment: request.Environment, Policy: request.Policy,
	}
	config.NamedCheckoutConfigFile = filepath.Join(t.TempDir(), "checkout.json")
	mountJSON, err := json.Marshal(mount)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []struct {
		name        string
		field       string
		replacement string
	}{
		{"subject alias", `"subject":`, `"Subject":"different-pipeline","subject":`},
		{"service alias", `"serviceId":`, `"serviceID":"different-service","serviceId":`},
		{"catalogue digest alias", `"sha256":`, `"SHA256":`},
		{"environment digest alias", `"environment":{`, `"environment":{"SHA256":"unused",`},
		{"policy digest alias", `"policy":{`, `"policy":{"SHA256":"unused",`},
		{"reader alias", `"clientId":`, `"ReaderClientId":"console","clientId":`},
		{"empty reader client", `"clientId":`, `"readerClientId":"","clientId":`},
		{"null reader client", `"clientId":`, `"readerClientId":null,"clientId":`},
		{"shared reader and CI client", `"clientId":`, `"readerClientId":"ci","clientId":`},
	} {
		t.Run(invalid.name, func(t *testing.T) {
			changed := bytes.Replace(mountJSON, []byte(invalid.field), []byte(invalid.replacement), 1)
			if bytes.Equal(changed, mountJSON) {
				t.Fatal("fixture field not replaced")
			}
			if err := os.WriteFile(config.NamedCheckoutConfigFile, changed, 0o600); err != nil {
				t.Fatal(err)
			}
			resources, err := newStartupResources(t.Context(), config, builders)
			if resources != nil {
				if err := resources.Close(); err != nil {
					t.Error(err)
				}
				t.Fatal("ambiguous mount started")
			}
			if !errors.Is(err, ErrInvalidConfiguration) {
				t.Fatalf("ambiguous mount startup = %v", err)
			}
		})
	}
	writeMixedJSON(t, config.NamedCheckoutConfigFile, mount)
	named := start(config)
	post(named, path, "legacy-checkout-fixture", body, nil, 401)
	post(named, path, token("maya", "human"), body, nil, 401)
	post(named, path, token("different-pipeline", "ci"), body, nil, 403)
	post(named, path+"?service=foreign", ci, body, nil, 400)
	post(named, path, ci, body, func(r *http.Request) { r.Header.Set("X-Perfeng-Service", "foreign") }, 400)
	forged := append([]byte(`{"createdBy":"foreign",`), body[1:]...)
	post(named, path, ci, forged, nil, 422)
	wrongProfile := bytes.Replace(body, []byte(`"profile":"smoke"`), []byte(`"profile":"average"`), 1)
	post(named, path, ci, wrongProfile, nil, 403)
	store.permit = false
	post(named, path, ci, body, nil, 403)
	if store.writes != 0 {
		t.Fatalf("rejected request created %d Runs", store.writes)
	}

	store.permit = true
	first := post(named, path, ci, body, nil, 201)
	var snapshot run.Run
	if err := json.Unmarshal(first.Body.Bytes(), &snapshot); err != nil || snapshot.Request != request || snapshot.State != run.StateCreated ||
		first.Header().Get("Location") != path+"/"+snapshot.ID || first.Header().Get("Idempotency-Key-Expires-At") == "" {
		t.Fatalf("accepted Run wire format = %v, %v", snapshot, err)
	}
	if store.authority.Actor.ID != "pipeline" || store.authority.Actor.Issuer != issuer ||
		store.authority.Caller.ID != "client:ci" || store.authority.Service != (serviceaccess.Identity{Issuer: "urn:services", ID: "checkout"}) {
		t.Fatalf("admission authority = %v", store.authority)
	}
	mount.Profile = alternate.Profile
	writeMixedJSON(t, config.NamedCheckoutConfigFile, mount)
	restarted := start(config)
	replay := post(restarted, path, ci, body, nil, 201)
	if replay.Body.String() != first.Body.String() || replay.Header().Get("Location") != first.Header().Get("Location") ||
		replay.Header().Get("Idempotency-Key-Expires-At") != first.Header().Get("Idempotency-Key-Expires-At") || store.writes != 1 {
		t.Fatal("retry after profile drift changed the acceptance")
	}
	store.permit = false
	post(restarted, path, ci, body, nil, 403)

	for _, credential := range []string{"legacy-checkout-fixture", ci} {
		read := httptest.NewRequest(http.MethodGet, path+"/"+snapshot.ID, nil)
		read.Header.Set("Authorization", "Bearer "+credential)
		response := httptest.NewRecorder()
		named.ServeHTTP(response, read)
		if response.Code != 404 && response.Code != 401 {
			t.Fatal("named checkout created a legacy or named read alias")
		}
	}
	config.NamedCheckoutConfigFile = ""
	post(start(config), path, "legacy-checkout-fixture", body, nil, 201)
}

type checkoutRuntimeStore struct {
	startupDatabaseStub
	legacy    *memory.Repository
	permit    bool
	authority serviceaccess.CheckoutAuthority
	receipt   run.Accepted
	writes    int
}

func (s *checkoutRuntimeStore) Accept(ctx context.Context, principal, key string, request run.Request, target run.ExecutionTarget) (run.Accepted, error) {
	return s.legacy.Accept(ctx, principal, key, request, target)
}

func (s *checkoutRuntimeStore) Get(ctx context.Context, principal, id string) (run.Run, error) {
	return s.legacy.Get(ctx, principal, id)
}

func (*checkoutRuntimeStore) IdentityAdmission(context.Context, serviceaccess.Identity, serviceaccess.Identity, string) (bool, bool, error) {
	return true, true, nil
}

func (s *checkoutRuntimeStore) ReplayNamedCheckout(context.Context, serviceaccess.CheckoutAuthority, string, run.Request) (run.Accepted, bool, error) {
	if !s.permit {
		return run.Accepted{}, false, run.ErrForbidden
	}
	return s.receipt, s.receipt.Run.ID != "", nil
}

func (s *checkoutRuntimeStore) AcceptNamedCheckout(ctx context.Context, authority serviceaccess.CheckoutAuthority, key string, request run.Request) (run.Accepted, error) {
	accepted, err := s.legacy.Accept(ctx, serviceaccess.NamedCheckoutOwner, key, request, run.ExecutionTargetKubernetes)
	if err != nil {
		return run.Accepted{}, err
	}
	s.authority, s.receipt = authority, accepted
	s.writes++
	return accepted, nil
}

func checkoutTokenFixture(t *testing.T) (string, string, func(string, string) string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/realm/keys" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected JWKS request")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "checkout-fixture",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB",
		}}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	issuer := server.URL + "/realm"
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return issuer, caFile, func(subject, client string) string {
		t.Helper()
		now := time.Now()
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": issuer, "sub": subject, "azp": client, "aud": []string{"checkout-api"},
			"typ": "Bearer", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
		})
		token.Header["kid"] = "checkout-fixture"
		signed, err := token.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
}
