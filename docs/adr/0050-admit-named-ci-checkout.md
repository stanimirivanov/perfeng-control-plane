# ADR-0050: Admit named CI checkout with atomic authority retention

- Status: Proposed
- Date: 2026-12-01
- Milestone: M05 — Operator Visibility and Diagnostics
- Deciders: Repository owner
- Issue: [#385](https://github.com/stanimirivanov/perfeng-control-plane/issues/385)
- Supersedes: None
- Superseded by: None

## TL;DR

- Use the existing CreateRun route and checkout execution under an explicit
  startup-selected CI-only authority boundary.
- Reserve one internal execution principal to preserve ordinary dispatch and
  isolate named idempotency and ownership from static credentials.
- Fence current enrollment, caller delegation and Service create grant inside
  the acceptance transaction. Retain the verified caller in the binding audit.
- Preserve the original live receipt across profile changes. An authority
  change cannot replay or replace another authority's key.

## Decision and consequences

A trusted mount binds the exact issuer, audience, issuer-attested CI client,
CI subject, Service and Kubernetes checkout registry selection. Startup
composes the existing Keycloak verifier and selects the named CreateRun
handler for the ordinary route. The default uses the legacy handler. The
authentication boundaries operate independently, and named rejection ends the
request. The mount selects the established registry trust for admission of new
work. The body supplies the ordinary CreateRun references and candidate.

The dedicated registry principal is reserved from static authentication and
legacy PostgreSQL acceptance. It is an internal execution identity separate
from the verified CI creator and Service. After authentication, the ordinary
key scope is locked before checking exact current enrollment, delegation and
`run:create` rows in that order. Revocation serializes against the relevant row
lock. Scoped PostgreSQL security-definer routines provide the necessary locks
and binding insert while leaving policy and audit writes with their established
owners. The Run, idempotency pointer, Service and CI creator binding and
existing transaction-triggered BIND_RUN audit commit together. The nullable
caller fields preserve existing imported and rerun records.

The original snapshot is kept for active exact retries by the same actor,
caller and Service before consultation of current registry profile. After the
ordinary 24-hour expiry, the same authority can create fresh work with that
key through current admission. A new allocation leaves the old Run's binding
and audit immutable. A changed actor, caller or Service cannot inherit the key
after a rollout. Keep reviewed registry entries for previously accepted Runs
until their existing reconciliation finishes.

## Rollout, rollback and verification

Follow the [operator guide](../named-checkout-admission.md) for role grants,
migration, mounted policy and rollback. Reference [ADR 0046](0046-select-issuer-and-bff-delegation-trust.md),
[ADR 0047](0047-retain-current-identity-policy.md),
[ADR 0048](0048-isolate-named-http-authentication.md) and the
[reviewed Service identity contract](https://github.com/stanimirivanov/perfeng-contracts/blob/4ad2582/docs/service-identity.md).
The route uses the pinned CreateRun wire shape and ordinary execution.
Named reads and release qualification have their own acceptance gates.
