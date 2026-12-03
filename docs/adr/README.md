# Architecture decision records

## TL;DR

- Use an ADR for durable decisions affecting contracts, persistence, security,
  topology, ownership or cross-component behavior.
- Number ADRs sequentially and never reuse a number.
- Allocate from fresh repository state and renumber concurrent collisions.
- Accepted ADRs are historical records; supersede rather than rewrite them.
- Record alternatives, consequences, migration, operations and validation.

## When an ADR is required

Create an ADR when a decision materially affects public compatibility,
persistence or data meaning, security or authorization, service/repository/
deployment topology, foundational technology, or cross-component operational
behavior. Cheap local implementation choices do not need an ADR.

## Naming and lifecycle

Use a four-digit sequence and a short kebab-case name:

```text
0001-select-reconciliation-ownership.md
```

Statuses are Proposed, Accepted, Rejected, Deprecated or Superseded. Add every
ADR to the index. Do not rewrite an accepted decision or its consequences.

Immediately before creating an ADR, refresh the branch as the workflow allows
and inspect the index and directory. Allocate the lowest unused four-digit
number. If concurrent work collides, rename the later ADR to the next available
number and update its title, index and references. Published numbers remain
immutable.

## Template

```markdown
# ADR-NNNN: Decision title

- Status: Proposed
- Date: YYYY-MM-DD
- Milestone: MNN — Outcome
- Deciders:
- Supersedes:
- Superseded by:

## Context

What forces a decision now? Include constraints and quality attributes.

## Decision

State the decision and scope precisely.

## Alternatives considered

### Alternative

- Benefits:
- Costs and risks:
- Reason not selected:

## Consequences

### Positive

### Negative

### Neutral or follow-up

## Compatibility and migration

## Security and operations

## Validation

How will assumptions and consequences be verified?
```

## Index

| ADR | Decision | Status |
|:--|:--|:--|
| [0001](0001-use-expiring-native-lease-capabilities.md) | Use expiring capabilities for native execution ownership | Accepted |
| [0002](0002-isolate-native-worker-presence-by-api-generation.md) | Isolate Native Worker presence by API generation | Proposed |
| [0003](0003-version-native-lease-authority.md) | Version the shared Native Worker lease authority | Proposed |
| [0004](0004-separate-native-upload-signing-endpoint.md) | Separate the native upload signing endpoint from artifact reads | Proposed |
| [0005](0005-serialize-native-worker-discovery.md) | Serialize native discovery before presence exists | Proposed |
| [0006](0006-reserve-benchmark-targets-before-dispatch.md) | Reserve benchmark targets before dispatch | Proposed |
| [0007](0007-fence-and-verify-benchmark-cleanup.md) | Fence and verify benchmark cleanup before releasing a target | Proposed |
| [0008](0008-resolve-evidence-contracts-per-registry-entry.md) | Resolve evidence contracts per authorized registry entry | Proposed |
| [0009](0009-pin-performance-catalog-contracts.md) | Pin performance catalog contract conformance | Proposed |
| [0010](0010-publish-authorized-performance-catalog.md) | Publish authorized performance catalog snapshots | Proposed |
| [0011](0011-pin-performance-integration-contracts.md) | Pin performance integration contract conformance | Proposed |
| [0012](0012-bind-integration-admission-to-reviewed-registry.md) | Bind integration admission to reviewed registry entries | Proposed |
| [0013](0013-retain-integration-admission-atomically.md) | Retain correlated admission atomically | Proposed |
| [0014](0014-expose-authenticated-integration-http.md) | Expose authenticated integration admission and reads | Proposed |
| [0015](0015-recover-integration-cancellation.md) | Recover integration cancellation from durable state | Proposed |
| [0016](0016-pin-analysis-publication-contract.md) | Pin the analysis publication contract | Proposed |
| [0017](0017-return-owned-native-admission-resolution.md) | Return owned native admission resolution | Proposed |
| [0018](0018-retain-native-bindings-with-integration-admission.md) | Retain native bindings with integration admission | Proposed |
| [0019](0019-compose-native-capture-for-authenticated-admission.md) | Compose native capture for authenticated admission | Proposed |
| [0020](0020-build-publications-from-retained-analysis-evidence.md) | Build publications from retained analysis evidence | Proposed |
| [0021](0021-retain-analysis-publications-atomically.md) | Retain analysis publications atomically | Proposed |
| [0022](0022-return-reviewed-analysis-verification-inputs.md) | Return reviewed analysis verification inputs | Proposed |
| [0023](0023-retain-reviewed-analysis-verification.md) | Retain reviewed analysis verification | Proposed |
| [0024](0024-materialize-historical-analysis-publications.md) | Materialize historical analysis publications | Proposed |
| [0025](0025-prepare-scoped-publication-evidence.md) | Prepare scoped publication evidence | Proposed |
| [0026](0026-compose-replay-first-publication-workflow.md) | Compose replay-first publication workflow | Proposed |
| [0027](0027-expose-scoped-analysis-publication-reads.md) | Expose scoped analysis publication reads | Proposed |
| [0028](0028-resolve-scoped-admission-by-native-run.md) | Resolve scoped admission by native Run | Proposed |
| [0029](0029-gate-reporting-completion-on-publication.md) | Gate reporting completion on opt-in publication | Proposed |
| [0030](0030-compose-scoped-reporting-publication.md) | Compose scoped reporting publication | Proposed |
| [0031](0031-retain-publication-event-reservations.md) | Retain publication event reservations | Proposed |
| [0032](0032-enable-durable-reporting-publication.md) | Enable durable reporting publication explicitly | Proposed |

| [0033](0033-support-linux-hosts.md) | Support Linux development and native browser hosts | Proposed |
| [0034](0034-retain-service-ownership-and-grants.md) | Retain immutable service ownership and revocable grants | Proposed |
| [0035](0035-retain-report-time-comparison-inputs.md) | Retain report-time comparison inputs before dispatch | Proposed |
| [0036](0036-retain-atomic-rerun-acceptance.md) | Retain atomic rerun intent and acceptance before serving | Proposed |
| [0037](0037-scope-worker-rerun-selection-to-child.md) | Scope worker rerun selection to immutable child identity | Proposed |
| [0038](0038-plan-rerun-reports-from-retained-selection.md) | Plan rerun reports from the retained source selection | Proposed |
| [0039](0039-seal-rerun-dispatch-templates.md) | Seal reusable rerun dispatch templates before side effects | Proposed |
| [0040](0040-consume-sealed-rerun-validation-and-cleanup.md) | Consume sealed rerun templates for validation and cleanup | Proposed |
| [0041](0041-recheck-current-rerun-validation-eligibility.md) | Recheck current rerun validation eligibility | Proposed |
| [0042](0042-dispatch-reruns-from-claim-qualified-seals.md) | Dispatch reruns from claim-qualified seals | Proposed |
| [0043](0043-preserve-retained-schemas-across-evidence-collectors.md) | Preserve retained schemas across evidence collectors | Proposed |
| [0044](0044-bind-rerun-raw-approval-to-sealed-execution.md) | Bind rerun raw approval to sealed execution | Proposed |
| [0045](0045-bind-rerun-normalization-to-registered-evidence.md) | Bind rerun normalization to registered evidence | Proposed |
| [0046](0046-select-issuer-and-bff-delegation-trust.md) | Select issuer and BFF delegation trust | Accepted |
| [0047](0047-retain-current-identity-policy.md) | Retain current identity enrollment and delegation | Proposed |
| [0048](0048-isolate-named-http-authentication.md) | Isolate named HTTP authentication from legacy authority | Proposed |
| [0049](0049-bind-policy-applicability-by-reviewed-test-selection.md) | Bind policy applicability by reviewed test selection | Accepted |
| [0050](0050-admit-named-ci-checkout.md) | Admit named CI checkout with atomic authority retention | Proposed |
| [0051](0051-scope-named-checkout-reads-to-service.md) | Scope named checkout reads to the selected Service | Proposed |
| [0052](0052-retain-perfeng-pr-and-build-evidence.md) | Retain Perfeng PR and build evidence for Argus | Proposed |
