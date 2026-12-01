# Named CI checkout admission

## TL;DR

- Leave `PERFENG_NAMED_CHECKOUT_CONFIG_FILE` unset for ordinary static Run
  creation. Set it to a reviewed mount to dedicate `POST /v1/runs` to one
  Keycloak CI actor and caller for one Service.
- Apply migration 0030 and provision exact current CI enrollment, delegation
  and `run:create` before enabling the mount.
- Keep the selected checkout registry entry and its internal owner available
  while accepted Runs reconcile. Use the same key and payload for retries.
- Remove the setting to restore legacy creation. Keep all existing Runs, exact
  bindings and audits. Named-reader and live release qualification are tracked
  separately in [#384](https://github.com/stanimirivanov/perfeng-control-plane/issues/384).

## Review and configure

Mount one bounded, versioned JSON object read-only and set
`PERFENG_NAMED_CHECKOUT_CONFIG_FILE` to its canonical absolute path. Supply
every field below. Use the actual issuer realm, audience and signed Keycloak
client ID from [qualified identity composition](identity-keycloak-qualification.md).
The mounted CA file is PEM and also uses a canonical absolute path. The
configured JWKS endpoint must share the issuer's HTTPS host and port. The
runtime never discovers keys from a token. Keep bearer credentials in the
established CI credential distribution path.

| JSON field | Reviewed value |
|:--|:--|
| `schemaVersion` | `1` |
| `issuer`, `audience`, `jwksEndpoint`, `caFile` | Exact Keycloak realm and single control-plane audience, fixed HTTPS JWKS endpoint and mounted trust roots |
| `subject`, `clientId` | Exact CI machine subject and unprefixed signed client ID. The runtime represents the caller as `client:<clientId>` |
| `serviceIssuer`, `serviceId` | Exact stable Service tuple |
| `reviewReference` | Reviewed association reference recorded in the binding and audit |
| `profile`, `catalogue`, `environment`, `policy` | One reviewed `checkout-api` registry profile, with `id`, `version` and `sha256` for each resource reference |

Add the reserved internal principal `perfeng:named-checkout` to the chosen
Kubernetes checkout registry entry's `principals`. The process checks that the
exact profile exists for that owner and that it is an ordinary Kubernetes
execution. The registries still approve the immutable candidate image and
provide the normal dispatch, normalization and report policy. A static
credential document containing the reserved owner is invalid in either mode.
Keep any pre-existing legacy principals in their reviewed registry entries.

Malformed or missing provided mounts and unresolved registry selections prevent
startup. When configured, the route requires verified current Keycloak identity
authority. When unset, the route requires the existing static credential. The
named route rejects authority selectors in the CreateRun body, query or Perfeng
actor, caller, Service and principal headers. Named credentials are scoped to
this submission path.

## Provision and enable

Run the [ordinary explicit migrations](postgresql.md) before enabling the
capability. For the existing runtime login, additionally grant:

```sql
GRANT SELECT ON perfeng_control.identity_enrollments,
    perfeng_control.identity_delegations, perfeng_control.run_services
    TO perfeng_runtime;
GRANT EXECUTE ON FUNCTION
    perfeng_control.lock_named_checkout_authority(text,text,text,text,text),
    perfeng_control.bind_named_checkout(text,text,text,text,text,text,text,text)
    TO perfeng_runtime;
```

These grants let the application observe identity policy, fence and retain the
approved binding through the scoped routines, and check its retained association.
The ordinary Run and idempotency table privileges still apply. The schema
owner provisions the exact enabled CI enrollment and caller delegation using
[identity policy administration](identity-admission.md). The Service operator
provisions `run:create` through the [scoped grant path](service-access.md).
The capability uses current policy on every admission and replay. No actor, grant
or role is inferred from possession of a credential or a Run ID.

After starting the reviewed configuration, send the ordinary CreateRun request
and one idempotency key with the dedicated CI bearer. A successful response is
the original `201` Run snapshot with the ordinary Location and idempotency
expiration. Authentication rejection returns `401`; verified authority outside
this checkout selection or a missing current Service grant returns `403`.
Retry an uncertain response with the same unchanged request and key. Before
expiry, that retry keeps the original Service, actor, caller, Run and response
even when the selected profile has changed. A different valid payload for
the same active key returns `409`. After expiry, the same authorized actor,
caller and Service may submit to the currently selected profile using that key.
Any overwritten key pointer leaves the previous Run binding and audit intact.
An authority change cannot take over an earlier key, even after expiry.

## Disable and recover

Remove the setting and restart through the reviewed rollout path to return
ordinary creation to legacy mode. Disable the CI enrollment, caller delegation
or Service grant when the selected identity is no longer authorized. Keep
the expanded schema, old association, audit and required registry entries for
accepted work. An accepted Run can still finish using the ordinary reconciliation
and report pipeline after the admission mode is disabled. Observe the qualified
database binding and report registration with approved operator access. The
separate [release qualification](named-checkout-release-qualification.md)
tracks the remaining provider reads and the subsequent disposable rehearsal.

Migration 0030 adds nullable caller columns and validated constraints on the
existing binding and audit tables and replaces the binding audit function.
Use the normal bounded migration window. Validation can scan both tables under
the schema change locks. It avoids data rewrites or backfills. Older inserts
leave caller columns null, and already retained identities remain intact.

## Verification

Run `make verify` and `make db-validate` against the dedicated disposable
PostgreSQL service. The named checkout workflow test sends a signed CI token
through the mounted application handler and verifies that the accepted Run
completes via fake Kubernetes Jobs and verified artifact fixtures. It checks the
retained Service and creator, one Job per stage, the registered report bytes
and policy, and the original acceptance after completion. The live released
image, actual Keycloak and Kubernetes execution, and the named reader
handoff remain part of the [release qualification](named-checkout-release-qualification.md).
