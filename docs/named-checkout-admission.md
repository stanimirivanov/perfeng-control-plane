# Named CI checkout admission

## TL;DR

- Leave `PERFENG_NAMED_CHECKOUT_CONFIG_FILE` unset for ordinary static Run
  creation. Set it to a reviewed mount to dedicate `POST /v1/runs` to one
  Keycloak CI actor and caller for one Service.
- Apply migration 0030 and provision exact current CI enrollment, delegation
  and `run:create` before enabling the mount.
- Add the optional `readerClientId` and provision current HUMAN enrollment,
  caller delegation and `run:read` for named checkout evidence reads.
- Keep the selected checkout registry entry and its internal owner available
  while accepted Runs reconcile. Use the same key and payload for retries.
- Remove the setting to restore legacy creation. Keep all existing Runs, exact
  bindings and audits. Live release qualification is tracked in [#384](https://github.com/stanimirivanov/perfeng-control-plane/issues/384).

## Review and configure

Mount one bounded, versioned JSON object read-only and set
`PERFENG_NAMED_CHECKOUT_CONFIG_FILE` to its canonical absolute path. Supply
every required field below. Use the actual issuer realm, audience and signed Keycloak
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
| `readerClientId` (optional) | Exact dedicated, unprefixed BFF client ID for delegated HUMAN reads. Use a different ID from `clientId` |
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
The ordinary Run and idempotency table privileges still apply.

As the schema owner, use an authenticated PostgreSQL session over verified TLS
for [identity policy provisioning](adr/0047-retain-current-identity-policy.md).
In `psql`, replace the example values with the reviewed mount's exact issuer,
subject and client ID. Prefix the caller ID with `client:`. Use the same stable
review reference in the mount and both policy rows.

```sql
\set ON_ERROR_STOP on
\set issuer 'https://identity.example/realm'
\set subject 'checkout-pipeline'
\set caller 'client:checkout-ci'
\set review_ref 'review/385'
BEGIN;
SET LOCAL statement_timeout = '15s';
SET LOCAL lock_timeout = '5s';
INSERT INTO perfeng_control.identity_enrollments
    (issuer, actor_id, actor_kind, enabled, review_ref)
    VALUES (:'issuer', :'subject', 'CI', true, :'review_ref');
INSERT INTO perfeng_control.identity_delegations
    (issuer, actor_id, caller_id, enabled, review_ref)
    VALUES (:'issuer', :'subject', :'caller', true, :'review_ref');
COMMIT;
```

Inspect policy and audit in a verified schema-owner session before enabling
the mount. Roll back an open transaction after a failed insert. If either key
already exists or the commit outcome is uncertain, use these reads before
considering another write.

```sql
BEGIN READ ONLY;
SET LOCAL statement_timeout = '15s';
SET LOCAL lock_timeout = '5s';
SELECT e.issuer, e.actor_id, e.actor_kind, e.enabled, e.review_ref,
       d.caller_id, d.enabled AS delegation_enabled, d.review_ref AS delegation_review_ref
FROM perfeng_control.identity_enrollments e
LEFT JOIN perfeng_control.identity_delegations d
    ON d.issuer = e.issuer AND d.actor_id = e.actor_id AND d.caller_id = :'caller'
WHERE e.issuer = :'issuer' AND e.actor_id = :'subject';
SELECT sequence, at, administrator, actor_kind, caller_id, enabled, review_ref
FROM perfeng_control.identity_policy_audit
WHERE issuer = :'issuer' AND actor_id = :'subject'
    AND (caller_id IS NULL OR caller_id = :'caller')
ORDER BY sequence DESC
LIMIT 20;
COMMIT;
```

Confirm an enabled `CI` enrollment and enabled exact caller delegation with the
reviewed reference, and their audit records under the expected administrator.
An existing key aborts the insert transaction. A disabled row requires an
explicitly reviewed re-enrollment or delegation decision before it is enabled.
The Service operator provisions `run:create` for the same issuer and subject
on the reviewed Service through the [scoped grant path](service-access.md).
Admission and replay both require current identity policy and a current grant.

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

## Enable the named reader

Use `readerClientId` only with the reviewed Keycloak BFF client for the issuer
and audience in this mount. In the schema-owner session, provision an enabled
`HUMAN` enrollment for the named reader's exact signed subject and enabled
delegation for the same actor to `client:<readerClientId>`, using the
appropriate reviewed reference. Use the same enrollment and delegation
procedure as for CI above, with the HUMAN kind and BFF caller. The Service
operator grants `run:read` to the HUMAN actor for the selected Service with
the [scoped grant path](service-access.md). The runtime login also needs:

```sql
GRANT SELECT ON perfeng_control.service_grants TO perfeng_runtime;
```

The mount activates named authentication for these three GETs:

- `/v1/runs/{runId}`
- `/v1/runs/{runId}/artifacts`
- `/v1/runs/{runId}/artifacts/{artifactId}/content`

These paths require the signed reader credential and current Service
authorization. The original CI binding persists across CI identity rotation.
Run detail and artifact metadata use the ordinary JSON shapes. The retained
artifact locator in the metadata is a private provider identifier. Request
content by artifact ID through the provider. The byte response is the
original registered Analysis Report with a verified digest and size. The
provider validates the report and candidate Run linkage and the Run's policy
reference. Keep report access behind the approved BFF boundary.

A 401 indicates a missing or invalid credential or inactive enrollment.
A scoped 404 covers missing or unrelated evidence, lost caller delegation and
revoked Service authority. A registered unsupported or advertised oversized
object returns 422 after scope checks. On 503, inspect approved internal
register-and-storage diagnostics for deadline, object availability or
integrity failures. The response omits object details.

The application log records authenticated reads that reach Service scope
resolution. Each record includes the actor, caller, selected Service, validated
Run and optional artifact IDs, and a fixed outcome. It includes the retained CI
creator when the scope lookup authorizes access, including the final lookup
after a content read. The records omit credentials, object locators, evidence
bytes and backend error text.

Remove only `readerClientId` and restart to restore existing Run read routing
while keeping named CI admission. Revoke the Service grant or caller delegation
to stop the reader immediately. Rollback keeps Run ownership, artifact
registrations and the separately configured creator-scoped `/report-content`.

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
existing binding and audit tables and replaces the binding audit function. It
takes `ACCESS EXCLUSIVE` locks on `perfeng_control.run_services` and
`perfeng_control.service_access_audit` and holds each through constraint
validation and transaction commit. Validation can scan both tables while reads
and writes wait. Use the normal bounded migration window. The migration
requires no data rewrite or backfill. Older inserts leave caller columns null,
and already retained identities remain intact.

## Verification

Run `make verify` and `make db-validate` against the dedicated disposable
PostgreSQL service. The named checkout workflow test sends a signed CI token
through the mounted application handler and verifies that the accepted Run
completes via fake Kubernetes Jobs and verified artifact fixtures. It checks the
retained Service and creator, one Job per stage, the registered report bytes
and policy, and the original acceptance after completion. The mounted reader
test uses the documented runtime grants on a restricted PostgreSQL login. It
verifies all three GETs, side-effect-free scoped denials, original bytes and
headers, a bounded object-read failure, and next-request revocation with the
same signed HUMAN credential. It also removes only `readerClientId` and
checks that legacy reads resume while signed CI can create a fresh Run.
The published image, actual Keycloak and Kubernetes execution remain part of the
[release qualification](named-checkout-release-qualification.md).
