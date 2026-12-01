# Named-user checkout Control Plane release qualification

**Status:** Blocked as of 2026-12-01. [Control Plane #384]

## TL;DR

- The release review verified the source, publication, Linux AMD64 platform,
  and independent pull of the latest visible candidate. That release has the
  legacy checkout path.
- The named-user handoff requires a real CI-created Run with a durable Service
  and creator binding, plus three current-grant reads. The candidate gap starts
  at ordinary Run admission. [Control Plane #385]
- Packaging and Environment need a new approved digest and a disposable
  rehearsal receipt before selecting a named-user checkout release.

## Published candidate

| Evidence | Observed selection |
|:--|:--|
| Publication | [Successful publish step] of workflow run `38770304772` |
| Source commit | `2a74a20f69773fd9d43072e41668087612cdbf9e` |
| Image | `ghcr.io/stanimirivanov/perfeng-control-plane@sha256:e251a378be0915c68f30c7c1e5fa523ecd6d3efaae996b430933718c19e9c3b3` |
| Platform | `linux/amd64` |
| Run contract | Contracts bundle `0.21.0`, Run Management API `0.4.0`, Contracts commit `143daa58774d8807f1745f8410ccab8b610170a0`. [Published contract lock] |

Using the existing scoped registry access, an independent
`docker pull --platform linux/amd64` of the digest resolved that same digest
with the image layers already cached. Image inspection matched Linux AMD64
and the OCI source revision. The following verifier passed. It checks image
metadata and runs `validate-registry -h` in a network-disabled container.

```sh
GOTOOLCHAIN=go1.26.11 go run ./cmd/verify-image verify \
  ghcr.io/stanimirivanov/perfeng-control-plane@sha256:e251a378be0915c68f30c7c1e5fa523ecd6d3efaae996b430933718c19e9c3b3 \
  2a74a20f69773fd9d43072e41668087612cdbf9e
```

The other visible publication runs are earlier ([38740493555], [38219280467],
[34712087273], [34520223055]). The GHCR package-version API returned HTTP 403
and requires `read:packages` for the attempted listing. The finding is bounded
to the visible publish workflow and reviewed source.

The published revision predates both [PR #367's named identity and grant qualification]
and [PR #375's report operation]. The [checkout-only rehearsal] completed a
real `checkout-api` Run with the existing static principal and verified the
original 1,584 report bytes against their registration using a private S3 read.
The legacy Run and storage proof are reusable evidence for that digest. The
named CI admission, named API download and next-request revocation still need
their own live observations on one release.

## Provider gap and reviewed reader contract

[PR #367's named identity and grant qualification] used real Keycloak HUMAN
and CI identities, disposable PostgreSQL and a pre-bound fixture Run. The
qualification exercised current Service Grants, including next-request
revocation, through the private HTTP boundary. The reviewed authority uses
issuer-qualified identities, active enrollment, approved BFF delegation where
applicable, and the current grant for the exact Service. [Identity trust ADR]
[Current identity policy ADR] [Service identity contract]

The reviewed main source at `792fe842a8500ed207be936118139c23c2fcc989`
still starts from static authentication. Ordinary `POST /v1/runs` calls the
legacy `Accept` transaction, which writes the Run and idempotency record.
It lacks an atomic Service and original CI creator binding for a new checkout
Run. The `run_services` insert in the rerun acceptance transaction applies to
rerun children. [Executable startup] [Startup resources] [Ordinary admission]
[Run acceptance transaction] [Rerun acceptance transaction]

Merged [Console PR #168] expects the provider to authorize these operations
through the current Service `run:read` grant and the BFF delegation. Its
[Run reader] is pinned at Console commit
`d8dc55bab81f9281424d259fcdc65545ee753d0f`. Its fixture contract is
Contracts bundle `0.30.0`, Run Management API `0.7.0`, commit
`22d2638d4983abafe845d63a228e523bd30d2e00`. [Console report fixture pin]

- `GET /v1/runs/{runId}`
- `GET /v1/runs/{runId}/artifacts`
- `GET /v1/runs/{runId}/artifacts/{artifactId}/content`

[PR #375's report operation] serves
`GET /v1/runs/{runId}/artifacts/{artifactId}/report-content`.
Its optional named mode requires the retained creator as well as a current
Service read grant. The operation has an independent pin to Contracts bundle
`0.32.0`, Run Management API `0.9.0`, and commit
`253733ca16ea2b3a6f9c516e69ae0bf3f9cac5f1`. The Console reader needs
the three operations above for a Service-granted human whose identity differs
from the CI creator. [Creator-scoped operation] [Report operation contract]

## Remaining handoff gates

1. [Control Plane #385] is the first provider follow-up. It covers opt-in
   checkout admission by the reviewed CI machine and atomic retention of the
   Run, idempotency, exact Service and original creator.
2. [Control Plane #388] provides the three named GETs and enforces current
   grants using the [reviewed reader mount](named-checkout-admission.md#enable-the-named-reader).
   The release owner then approves a
   reviewed source revision and scoped access, publishes a Linux AMD64 digest,
   and verifies the publication, source, applicable contract pins and pull.
3. Before the rehearsal, confirm that the dedicated Kubernetes context and
   live `kube-system` namespace UID match the separately approved disposable
   target binding. Set a timeout on each request. Use the released binary and
   native or existing release clients. Observe CI creating a real checkout
   Run and confirm its durable binding. Have a Service-granted human read Run
   Detail and artifact metadata and download the original Analysis Report.
   Check its byte count, SHA-256, Run and policy linkage against registration
   and the selected policy. Verify that an unrelated human is denied and that
   revocation denies the formerly authorized reader on the next request.
   Record sanitized evidence under the same image digest in GitHub issue
   [Control Plane #384]. Keep sensitive receipts, private locators, and
   credentials in the approved private handoff.

[Packaging #76] can use the completed receipt to publish a compatible Runtime
Input Package, and [Environment #439] can use it for the independent named-user
demo. Retained Environment operations under [Environment #434] are outside
this qualification. This review used publication and source evidence and the
existing pull scope. The live named-user qualification and release handoff
remain pending.

[Control Plane #384]: https://github.com/stanimirivanov/perfeng-control-plane/issues/384
[Control Plane #385]: https://github.com/stanimirivanov/perfeng-control-plane/issues/385
[Control Plane #388]: https://github.com/stanimirivanov/perfeng-control-plane/issues/388
[Successful publish step]: https://github.com/stanimirivanov/perfeng-control-plane/actions/runs/38770304772/job/116544060162#step:7:1
[Published contract lock]: https://github.com/stanimirivanov/perfeng-control-plane/blob/2a74a20f69773fd9d43072e41668087612cdbf9e/internal/contract/snapshot/lock.json#L1-L7
[38740493555]: https://github.com/stanimirivanov/perfeng-control-plane/actions/runs/38740493555
[38219280467]: https://github.com/stanimirivanov/perfeng-control-plane/actions/runs/38219280467
[34712087273]: https://github.com/stanimirivanov/perfeng-control-plane/actions/runs/34712087273
[34520223055]: https://github.com/stanimirivanov/perfeng-control-plane/actions/runs/34520223055
[checkout-only rehearsal]: https://github.com/stanimirivanov/perfeng-control-plane/blob/191cebb69fd349fc9f5bc3d7151723e0034edc94/docs/checkout-only-rehearsal.md#disposable-rehearsal
[PR #367's named identity and grant qualification]: https://github.com/stanimirivanov/perfeng-control-plane/pull/367
[PR #375's report operation]: https://github.com/stanimirivanov/perfeng-control-plane/pull/375
[Identity trust ADR]: adr/0046-select-issuer-and-bff-delegation-trust.md
[Current identity policy ADR]: adr/0047-retain-current-identity-policy.md
[Service identity contract]: https://github.com/stanimirivanov/perfeng-contracts/blob/4ad2582/docs/service-identity.md
[Executable startup]: https://github.com/stanimirivanov/perfeng-control-plane/blob/792fe842a8500ed207be936118139c23c2fcc989/cmd/control-plane/main.go#L65-L86
[Startup resources]: https://github.com/stanimirivanov/perfeng-control-plane/blob/792fe842a8500ed207be936118139c23c2fcc989/internal/app/resources.go#L50-L127
[Ordinary admission]: https://github.com/stanimirivanov/perfeng-control-plane/blob/792fe842a8500ed207be936118139c23c2fcc989/internal/httpapi/handler.go#L265-L296
[Run acceptance transaction]: https://github.com/stanimirivanov/perfeng-control-plane/blob/792fe842a8500ed207be936118139c23c2fcc989/internal/postgres/repository.go#L93-L119
[Rerun acceptance transaction]: https://github.com/stanimirivanov/perfeng-control-plane/blob/792fe842a8500ed207be936118139c23c2fcc989/internal/postgres/rerun.go#L198-L213
[Console PR #168]: https://github.com/stanimirivanov/perfeng-console/pull/168
[Run reader]: https://github.com/stanimirivanov/perfeng-console/blob/d8dc55bab81f9281424d259fcdc65545ee753d0f/src/bff/run-reader.ts#L36-L126
[Console report fixture pin]: https://github.com/stanimirivanov/perfeng-console/blob/d8dc55bab81f9281424d259fcdc65545ee753d0f/tests/fixtures/report-evidence/pin.json
[Creator-scoped operation]: https://github.com/stanimirivanov/perfeng-control-plane/blob/792fe842a8500ed207be936118139c23c2fcc989/internal/httpapi/report_content.go#L65-L95
[Report operation contract]: https://github.com/stanimirivanov/perfeng-control-plane/blob/792fe842a8500ed207be936118139c23c2fcc989/internal/contract/report-content/lock.json#L1-L6
[Packaging #76]: https://github.com/stanimirivanov/perfeng-k8s/issues/76
[Environment #439]: https://github.com/stanimirivanov/perfeng-environment/issues/439
[Environment #434]: https://github.com/stanimirivanov/perfeng-environment/issues/434
