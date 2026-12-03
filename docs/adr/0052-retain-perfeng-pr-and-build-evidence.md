# ADR-0052: Retain Perfeng PR and build evidence for Argus

- Status: Proposed
- Date: 2026-12-03
- Milestone: M05 — Operator Visibility and Diagnostics
- Deciders: Repository owner
- Issue: [#391](https://github.com/stanimirivanov/perfeng-control-plane/issues/391)
- Supersedes: None
- Superseded by: None

## Decision and consequences

Perfeng retains the owner-approved opening cursor, historical validation
policy, original GitHub deliveries, and original receipts for each exact PR
base and head build. Collection covers consecutive observations targeting
main under the existing CI policy. Policy exclusions carry their reason.
Missing and late exact-build evidence stays visible as an eligible gap.

The provider handoff verifies SHA-256 references to material staged from the
authorized restricted store. Authority for source order and provenance comes
from the authenticated source exporter and owner-approved, immutable build
workflow. The authorized outer builder records the actual checkout and OCI
output alongside the original workflow run attempt. The OCI archive, manifest,
config, layers and revision label tie the retained bytes to that receipt. The
existing Validate merge-ref image serves the merge gate. An isolated exact-head
build supplies candidate bytes for the Argus control.

A PR, base, head and manifest pair identifies one ledger row across retries.
Keep the original delivery and retry references before deduplication. Retain
distinct artifact pairs and known lineage links. Perfeng supplies the verified
source and build coordinates. Argus owns its approved assertion and paired
runner. The ledger custodian reviews and independently retains the closed
ledger and its digest before outcomes are opened for Release Verification.

## Rollout and verification

Follow the [restricted intake handoff](../development/argus-intake.md). The
offline suite exercises exact build and artifact identity, missing and late
evidence, source order, policy, lineage and retry behavior. Live collection
requires owner-approved custody, a build workflow and worker, the Argus route
and the metered control workflow.
