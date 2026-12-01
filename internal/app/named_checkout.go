package app

import (
	"context"
	"crypto/x509"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/stanimirivanov/perfeng-control-plane/internal/authentication"
	"github.com/stanimirivanov/perfeng-control-plane/internal/httpapi"
	"github.com/stanimirivanov/perfeng-control-plane/internal/jsondocument"
	"github.com/stanimirivanov/perfeng-control-plane/internal/registry"
	"github.com/stanimirivanov/perfeng-control-plane/internal/run"
	"github.com/stanimirivanov/perfeng-control-plane/internal/serviceaccess"
)

const namedCheckoutConfigVariable = "PERFENG_NAMED_CHECKOUT_CONFIG_FILE"
const maximumNamedCheckoutFileBytes = 64 << 10

type namedCheckoutFile struct {
	SchemaVersion   int           `json:"schemaVersion"`
	Issuer          string        `json:"issuer"`
	Audience        string        `json:"audience"`
	JWKSEndpoint    string        `json:"jwksEndpoint"`
	CAFile          string        `json:"caFile"`
	Subject         string        `json:"subject"`
	ClientID        string        `json:"clientId"`
	ReaderClientID  string        `json:"readerClientId,omitempty"`
	ServiceIssuer   string        `json:"serviceIssuer"`
	ServiceID       string        `json:"serviceId"`
	ReviewReference string        `json:"reviewReference"`
	Profile         string        `json:"profile"`
	Catalogue       run.Reference `json:"catalogue"`
	Environment     run.Reference `json:"environment"`
	Policy          run.Reference `json:"policy"`
}

type namedCheckoutMount struct {
	identity       NamedIdentityConfig
	authority      serviceaccess.CheckoutAuthority
	profile        run.Request
	readerClientID string
}

func loadNamedCheckoutMount(path string, registry *registry.ReportPolicyRegistry) (*namedCheckoutMount, error) {
	if path == "" {
		return nil, nil
	}
	data, err := readNamedCheckoutFile(path)
	if err != nil {
		return nil, err
	}
	var document namedCheckoutFile
	if !decodeNamedCheckoutFile(data, &document) ||
		document.SchemaVersion != 1 || !validCanonicalAbsolutePath(document.CAFile) {
		return nil, configurationError(namedCheckoutConfigVariable)
	}
	authority := serviceaccess.CheckoutAuthority{
		Service:         serviceaccess.Identity{Issuer: document.ServiceIssuer, ID: document.ServiceID},
		Actor:           serviceaccess.Identity{Issuer: document.Issuer, ID: document.Subject},
		Caller:          serviceaccess.Identity{Issuer: document.Issuer, ID: "client:" + document.ClientID},
		ReviewReference: document.ReviewReference,
	}
	profile := run.Request{
		TestSuite: serviceaccess.CheckoutTestSuite, Catalogue: document.Catalogue,
		Profile: document.Profile, Environment: document.Environment, Policy: document.Policy,
	}
	if !authority.Valid() || !registry.HasNamedCheckoutProfile(profile) {
		return nil, configurationError(namedCheckoutConfigVariable)
	}
	ca, err := readNamedCheckoutFile(document.CAFile)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, configurationError(namedCheckoutConfigVariable)
	}
	clients := map[string]string{document.ClientID: "CI"}
	if document.ReaderClientID != "" {
		clients[document.ReaderClientID] = "HUMAN"
	}
	return &namedCheckoutMount{
		identity: NamedIdentityConfig{
			Profile: authentication.IdentityProfile{
				Issuer: document.Issuer, Audience: document.Audience, Clients: clients,
			},
			JWKSEndpoint: document.JWKSEndpoint, Roots: roots,
		},
		authority: authority, profile: profile, readerClientID: document.ReaderClientID,
	}, nil
}

func decodeNamedCheckoutFile(data []byte, document *namedCheckoutFile) bool {
	if !jsondocument.Valid(data, maximumNamedCheckoutFileBytes) {
		return false
	}
	fields, exact := jsondocument.ObjectFields(data, []string{
		"schemaVersion", "issuer", "audience", "jwksEndpoint", "caFile", "subject", "clientId",
		"serviceIssuer", "serviceId", "reviewReference", "profile", "catalogue", "environment", "policy",
	}, "readerClientId")
	if !exact {
		return false
	}
	for _, field := range []string{"catalogue", "environment", "policy"} {
		if _, exact := jsondocument.ExactObject(fields[field], "id", "version", "sha256"); !exact {
			return false
		}
	}
	if !jsondocument.Decode(data, document) {
		return false
	}
	_, readerConfigured := fields["readerClientId"]
	return !readerConfigured || (strings.TrimSpace(document.ReaderClientID) != "" && document.ReaderClientID != document.ClientID)
}

func readNamedCheckoutFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, configurationError(namedCheckoutConfigVariable)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maximumNamedCheckoutFileBytes+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil || len(data) > maximumNamedCheckoutFileBytes {
		return nil, configurationError(namedCheckoutConfigVariable)
	}
	return data, nil
}

type namedCheckoutStore interface {
	authentication.IdentityPolicyStore
	// ReplayNamedCheckout checks current authority and returns the original
	// acceptance if a valid matching binding is present.
	ReplayNamedCheckout(context.Context, serviceaccess.CheckoutAuthority, string, run.Request) (run.Accepted, bool, error)
	// AcceptNamedCheckout rechecks current authority and commits the Run, key,
	// Service/creator binding and caller audit atomically.
	AcceptNamedCheckout(context.Context, serviceaccess.CheckoutAuthority, string, run.Request) (run.Accepted, error)
}

type namedCheckoutRuntime struct {
	namedCheckoutMount
	authenticator *NamedIdentityAuthentication
	store         namedCheckoutStore
	registry      RunApprover
}

func newNamedCheckoutRuntime(mount *namedCheckoutMount, database Database, registry RunApprover) (*namedCheckoutRuntime, error) {
	store, ok := database.(namedCheckoutStore)
	if !ok {
		return nil, ErrInvalidConfiguration
	}
	authenticator, err := NewNamedIdentityAuthentication(mount.identity, store, time.Now)
	if err != nil {
		return nil, err
	}
	return &namedCheckoutRuntime{namedCheckoutMount: *mount, authenticator: authenticator, store: store, registry: registry}, nil
}

func (checkout *namedCheckoutRuntime) accept(
	ctx context.Context, identity httpapi.NamedIdentity, key string, request run.Request,
) (run.Accepted, error) {
	if identity.ActorKind != "CI" || identity.Actor != checkout.authority.Actor || identity.Caller != checkout.authority.Caller {
		return run.Accepted{}, run.ErrForbidden
	}
	accepted, found, err := checkout.store.ReplayNamedCheckout(ctx, checkout.authority, key, request)
	if err != nil || found {
		return accepted, err
	}
	if !registry.MatchesNamedCheckoutProfile(checkout.profile, request) {
		return run.Accepted{}, run.ErrForbidden
	}
	target, err := checkout.registry.ApproveRun(ctx, serviceaccess.NamedCheckoutOwner, request)
	if err != nil {
		return run.Accepted{}, err
	}
	if target != run.ExecutionTargetKubernetes {
		return run.Accepted{}, run.ErrForbidden
	}
	return checkout.store.AcceptNamedCheckout(ctx, checkout.authority, key, request)
}

// composeNamedCheckout selects authority by the reviewed route and startup
// configuration before examining credentials. Other routes use their own policy.
func composeNamedCheckout(api http.Handler, checkout *namedCheckoutRuntime, writeTimeout time.Duration) (http.Handler, error) {
	if checkout == nil {
		return api, nil
	}
	named, err := NewNamedIdentityBoundary(true, checkout.authenticator, httpapi.NewNamedCheckoutOperation(checkout.accept))
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/runs" {
			budget := writeTimeout - min(time.Second, writeTimeout/2)
			ctx, cancel := context.WithTimeout(r.Context(), budget)
			defer cancel()
			named.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		api.ServeHTTP(w, r)
	}), nil
}
