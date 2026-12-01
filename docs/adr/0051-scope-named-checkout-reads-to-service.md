# ADR-0051: Scope named checkout reads to the selected Service

- Status: Proposed
- Date: 2026-12-01
- Milestone: M05 — Operator Visibility and Diagnostics
- Deciders: Repository owner
- Issue: [#388](https://github.com/stanimirivanov/perfeng-control-plane/issues/388)
- Supersedes: None
- Superseded by: None

## TL;DR

- Enable three checkout GETs by adding the exact dedicated HUMAN reader client
  ID to the reviewed checkout mount.
- Check current actor enrollment, caller delegation and Service `run:read`
  against the immutable CI checkout binding for every read.
- Verify the directly registered original Analysis Report against the pinned
  byte profile and recheck scope after object storage I/O.
- Remove the reader field to restore ordinary GET routing.

## Decision and consequences

The reader uses the Keycloak issuer, audience and verifier selected in
[ADR-0050](0050-admit-named-ci-checkout.md). The optional `readerClientId` selects
one issuer-attested HUMAN calling client. Choose a client ID distinct from
the configured CI client. The startup route choice selects named identity
exclusively for Run detail, artifact metadata and `/content` GETs.

An observation in PostgreSQL binds the current HUMAN enrollment, exact caller
delegation and selected Service grant to the selected Run's durable admission
record. A CI creator or caller rotation preserves visibility of existing
checkout Runs for the selected Service. Authentication and Service policy
remain current across requests. A read interrupted by revocation during
object I/O checks the updated authority before releasing bytes. No database
transaction spans the object read.

A successful download uses the independently registered size, SHA-256 and
storage locator and checks the canonical Analysis Report schema, Run identity
and retained policy reference. The selected contract is the
[direct evidence operation](https://github.com/stanimirivanov/perfeng-contracts/blob/22d2638d4983abafe845d63a228e523bd30d2e00/docs/run-evidence-reads.md)
from bundle 0.30.0 and Run API 0.7.0, limited here to directly registered
`analysis-result/v1`. Its schema matches the existing report reader's pinned
schema byte for byte. The separate `/report-content` operation keeps its
creator authorization and its own contract pin.

## Rollout and verification

Follow the [operator guide](../named-checkout-admission.md#enable-the-named-reader)
for the mount, scope grants and rollback. `make db-validate` exercises the
signed mounted identity with disposable PostgreSQL and verified storage
fixtures. The [release qualification](../named-checkout-release-qualification.md)
covers the published image and live identity, checkout and download evidence.
