package serviceaccess

import (
	"strings"
	"unicode/utf8"
)

// NamedCheckoutOwner is the internal registry and reconciliation principal for
// named checkout Runs. Static credentials cannot represent this owner.
const NamedCheckoutOwner = "perfeng:named-checkout"

// CheckoutTestSuite identifies the sole workload admitted by named checkout.
const CheckoutTestSuite = "checkout-api"

// CheckoutAuthority holds the reviewed Service and the exact verified CI actor
// and signed caller. The native owner is independent of these identities.
type CheckoutAuthority struct {
	Service, Actor, Caller Identity
	ReviewReference        string
}

// Valid checks the exact same-realm CI authority and retained review reference.
func (authority CheckoutAuthority) Valid() bool {
	client, namespaced := strings.CutPrefix(authority.Caller.ID, "client:")
	return authority.Service.Valid() && authority.Actor.Valid() && authority.Caller.Valid() &&
		authority.Actor.Issuer == authority.Caller.Issuer && namespaced && strings.TrimSpace(client) != "" &&
		utf8.ValidString(authority.ReviewReference) && utf8.RuneCountInString(authority.ReviewReference) <= 1024 &&
		strings.TrimSpace(authority.ReviewReference) != "" && !strings.ContainsRune(authority.ReviewReference, 0)
}
