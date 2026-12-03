# Retain Perfeng PR and build evidence for Argus

## TL;DR

- Approve the opening delivery cursor and CI policy. Continue collecting original
  GitHub deliveries in order while the Argus route is being set up.
- Retain the original protected build receipts and OCI archives for the exact
  base and head. Run the offline handoff from reviewed Perfeng code in the
  restricted evidence store.
- Give the ledger custodian the draft ledger and event index. Give the
  authorized Argus operator the verified request and artifact references.
  Approval, freeze, metered controls, and closure are operator actions.

## Collect originals

The Perfeng owner and custodian authorize the restricted source, build, and
artifact store before collection. Record the last GitHub delivery included at
rule approval and use the original delivery sequence thereafter. Capture the
authenticated webhook body bytes, original delivery ID, observation time,
and source ordinal. Retain the source export from the owner-approved collector,
including merged close events with their original merge times. Preserve every
delivery and known lineage link, including links on excluded revisions. Review
consecutiveness against the original stream before any controls are opened.
Redeliveries of the cursor's opening delivery remain in the event history with
the `cursor-redelivery` disposition. They produce no new rows or requests.
Each repeated delivery ID within the window must have the same event digest.

Tie the owner policy mapping to the workflow file bytes in effect at each
delivery. The current [Validate workflow](../../.github/workflows/validate.yml)
implicitly runs on `opened`, `synchronize`, and `reopened`. This collection
uses its action policy for every revision targeting `main` without a
catalog-specific path filter. Validate builds the synthetic merge commit
identified by `GITHUB_SHA` and continues to govern merge decisions.

Stage the originals as regular files named with their lowercase SHA-256 hex
in one directory readable only by the operator. Refer to the bytes using
`sha256:<hex>`. Keep the restricted index mapping those references to
immutable coordinates. For the custodian's replay, retain the hash of each
original before staging and keep the opening cursor digest independently.

| Record | JSON fields |
| --- | --- |
| Approved cursor | `version` 1, `approvedAt` (RFC 3339), `ciPolicy` (policy digest), `afterSequence` (last source ordinal, 0 at genesis), `afterDelivery` (last original delivery ID when the ordinal is nonzero), `firstLedgerSequence` (positive, normally 1). |
| Policy mapping | `version` 1, `targetBranch` `main`, `validationWorkflow` (digest of the original Validate workflow bytes), `actions`, `buildWorkflows` (approved immutable build workflow identities), and optional `changes` entries with `fromSequence`, `validationWorkflow`, and `actions` in original source order. |
| Source export index | `version` 1, `cursor` (approved digest), `throughSequence` (last original delivery ordinal, or the cursor ordinal for an empty window), `throughObservedAt` (RFC 3339 evidence boundary), and `events` in original order. |
| Event index entry | `sequence`, `delivery`, `observedAt` (RFC 3339), `event` (original webhook body digest), `builds` (array), and optional `linkedPullRequests` (array of `{provider,number}` coordinates). |
| Pair observation | Original `observedAt` of both retained receipts or of the observed gap, and `baseline` and `candidate` (original builder receipt digests or null). Preserve each attempt. An empty `builds` array records absence. |

## Produce exact build receipts

Use a separate owner-approved build workflow definition at an immutable revision
and record its full identity as `owner/repo/.github/workflows/file.yml@<commit>`.
Keep the checkout, build, and receipt generation in the reviewed workflow.
Fetch the original event's base and head by exact SHA into separate clean
checkouts, and compare the actual `git rev-parse HEAD` for each one to the
corresponding event pin before building. Use the same reviewed Linux AMD64 build
recipe and worker class for both sides.

The subject build can execute PR code. Run it on an isolated disposable worker
with read-only source access and without store or registry credentials, writable
tokens, signing keys, or shared trusted caches. Generate the receipt outside
subject-controlled code, using the observed checkout, workflow identity and
digest of the actual build output. Transfer evidence through the owner's
restricted channel. The [existing image publisher](../../.github/workflows/publish-image.yml)
covers main ancestry. Its publication credentials and workflow stay separate
from the pre-merge build. Never place raw receipts, event exports or images in
public CI artifacts or logs.

In the build sandbox, produce a single-image OCI archive from each checkout
using the provider build inputs. Set `EXPECTED_SHA` and `OCI_ARCHIVE` from the
reviewed outer workflow.

```sh
set -eu
test "$(git rev-parse HEAD)" = "$EXPECTED_SHA"
docker buildx build --platform linux/amd64 --provenance=false --sbom=false \
  --build-arg "VCS_REF=$EXPECTED_SHA" --output "type=oci,dest=$OCI_ARCHIVE" .
```

The authorized builder retains its original receipt JSON with `version` 1,
`workflow`, `runID`, `attempt`, `run` (digest of the original successful
Actions run-attempt response), `sourceRepository` (`stanimirivanov/perfeng-control-plane`),
`checkoutSHA` (observed Git commit), `completedAt` (RFC 3339), `artifact`
(SHA-256 of the entire OCI tar), and `manifest` (OCI image manifest digest
from its index). Retain the original response returned for that run attempt
with `id`, `run_attempt`, `repository.full_name`, `path`, `head_sha`,
`status`, and `conclusion`. Run the protected build workflow from the reviewed
workflow revision so its attempt metadata anchors the workflow pin. The image
label corroborates the recorded checkout. Authority for the builder receipt
and observation times comes from the owner's authenticated source and custody.

## Hand off and close

Run the offline handoff with Python 3.11 or newer and `jq`. Use the digest of
the original source index and the separately retained cursor digest. Set
`PRIVATE_REVIEW` to an existing review directory accessible only to the operator.

```bash
(
  set -eu
  umask 077
  review=$(mktemp -d "$PRIVATE_REVIEW/argus-review.XXXXXXXX")
  trap 'rm -f -- "$review/argus-handoff.json" "$review/draft-ledger.json"; rmdir -- "$review"' EXIT

  python3 tools/argus-intake/intake.py --store "$PRIVATE_OBJECTS" \
    --source "$SOURCE_EXPORT_SHA256" --cursor "$APPROVED_CURSOR_SHA256" \
    > "$review/argus-handoff.json"
  jq -e '.ledger' "$review/argus-handoff.json" > "$review/draft-ledger.json"

  trap - EXIT
  printf 'Review files staged in %s\n' "$review"
)
```

Share files from the printed directory after both commands succeed. Each run
stages its output in a fresh private directory and preserves earlier reviews.

The command verifies raw record hashes, the successful approved run attempt,
exact base and head checkouts, archive bytes, the single OCI image manifest,
configuration, layer descriptors and digests, root filesystem shape, and
corroborating revision label. The `events` history keeps original delivery
IDs, times, lineage, receipt references, and build gaps. An empty build array
on an eligible delivery records missing baseline and candidate builds at the
delivery time. A later verified pair clears the active `handoff` gap while
the original gap stays in history.

The first row for a revision uses its delivery time. A rebuild row uses the
original pair observation time. The earliest verified observation of the
same pair sets the normalized build receipt, with source ordinal and attempt
order breaking timestamp ties. Changes to base, head, or the manifest pair
get their own row. Merge-time checks use the original close event and pair
observation time.

For rows with verified pairs, give the Argus operator the `handoff[].request`
block and `buildReceipt` digest. The normalized receipt references both
original receipts, run attempts, archive digests and OCI manifest and config
digests. Verify and resolve the same bytes from restricted storage on the
authorized runner, and match the loaded image identity to the recorded config
before executing either side. The M2 request carries each manifest SHA-256
without the prefix. Keep the approved enrollment and paired workflow records
separately. Validate that the revision is still open and that enrollment
is frozen before merge using the original enrollment and provider records.

For closure, the custodian reviews the source and build records, the distinct
rows and lineage, and the original source boundary for the first approved
pre-merge enrollment. Each row keeps the lineage known at its source delivery.
Review later links from the event history during Release Verification closure
and reconcile them against the original frozen enrollment. Record the SHA-256
of the approved closed ledger bytes in a separately retained private location
before opening controls. In the
Release Verification intake manifest give policy exclusions their ledger
reason. For eligible rows with no original enrollment use the corresponding
handoff gap or missing approval reason in the manifest revision. Keep eligible
ledger rows free of those later enrollment reasons. Preserve incomplete
closures separately and append new original observations from the saved source
cursor. Replay the cumulative source from the original approved opening cursor
to preserve deduplication across windows.

The local suite is `make argus-intake-check`. Live activation requires the
approved cursor, source exporter, restricted evidence store, CI credentials
and worker authorization, Argus route, and the metered workflow and cost owner.
