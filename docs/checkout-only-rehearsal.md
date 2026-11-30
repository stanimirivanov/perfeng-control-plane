# Checkout-only Control Plane rehearsal

## TL;DR

- The selected Control Plane release completed the normal `checkout-api` Run on
  an authorized disposable Linux kind target. The original report matched the
  registered 1,584 bytes and SHA-256 through the private storage read path.
- The same authenticated principal received HTTP `403 FORBIDDEN` for
  `pod-startup-k8s`. The Run, idempotency, reservation, and Kubernetes Job
  observations stayed unchanged. The graph supplies only checkout authority.
- This record is ready for Packaging, Environment, Control Plane, and
  Infrastructure owner review. Retained activation requires its own approved
  binding and decision.

## Exact selection

| Input | Reviewed pin |
|:--|:--|
| Environment GitOps root | `c7e71d0cb966ef8fe93aea00da10da09f566f50f` |
| Environment foundation charts and sample candidate source | `8a61a8e02733dc90214bc94eca9de36f7862a3ae` |
| Environment Deployment Lock | `deployments/local-checkout-control-plane.json`, SHA-256 `d08724236c2adcdc701c74a3bf92ad1354b8774a9aacd8e2cee6bed4f9d130c8` |
| Infrastructure profile | `a9b6eb0e69c6314a7b04c82e5c51f248be09229e`, kind `v0.31.0`, Argo CD `v3.5.2`, Kubernetes `v1.35.0`, node digest `sha256:452d707d4862f52530247495d180205e029056831160e22870e37e3f6c1ac31f` |
| Checkout identity | `local-kind-checkout-linux` `1.0.0`, descriptor SHA-256 `adc1fb60f6ef1f64f62084cb4bc902fefa468226f6b1f9616fd700a0ac9a3024`, profile fingerprint `dbf7130efe97be5235cc1f786843ec2f2d6de15ddbc87c94cc972078ebca542d` |
| Control Plane | `2a74a20f69773fd9d43072e41668087612cdbf9e`, `ghcr.io/stanimirivanov/perfeng-control-plane@sha256:e251a378be0915c68f30c7c1e5fa523ecd6d3efaae996b430933718c19e9c3b3` |
| Packaging chart, bundle and package | `226554ce56be6ff73dccb40d1329e7d7b0c47457`, chart `0.4.0`, `bundles/local-kind-checkout/1.0.0`, `packages/runtime-inputs/local-kind-checkout-1.0.0` |
| Bundle provenance and runtime inputs | `9d2c153608ce19552ada82291dd7c74cc118e44f`, `perfeng-control-plane-runtime-315a2eede8ff`, `perfeng-runtime-registry-dc50bed2238f` |
| Policy | `checkout-api` `1.0.0`, Contracts `0.13.0`, observe mode, 498 bytes, SHA-256 `e64925fbc0c95880be672687c123a182917d129bc472edff07cac3e1f699abf1` |
| Checkout producer | `perfeng-k6` `2.2.0`, `a916ef3bcbfe9337504bdba6ddddcafe46f32b81`, digest `sha256:f40f15780dd4eb8124a327c5d7a051848276494bec77f2c18590520be5c5c962` |
| Normalization and reporting producer | `perfeng-analysis` `0.8.1`, `4eba58456f9b8dd3e75e2e986da60db51b13fb99`, digest `sha256:450de3e28fe4b61627d49e053549c94e7f0a6bb4dc3df8d53bbabe5474f02ed9` |
| Sample SUT | Chart `0.2.0`, normal fixture mode, `python:3.12.14-slim-bookworm` digest `sha256:782412e85d0f0984994c290652577d4018aff08145c85b262bb63dc0c7522254` |
| PostgreSQL | Chart `0.2.0`, `postgres:17.11-bookworm` digest `sha256:051f7b7b3abdd564d5d1bd1e8c4b9c1b6e77087d1dd22020ede611c096a272e0` |
| SeaweedFS | Chart `0.3.0`, `chrislusf/seaweedfs:4.45` digest `sha256:fc9f76fa993ad69966ffeb2f65d0318fcae39c6f8e20cf68ef7b3a5cb97769e5`, `haproxy:3.2.23-alpine` digest `sha256:6343ce34a132a5dceaa24767d739df2bd519f8f7c1079ae39e4821334e8eb42e` |
| Bucket preparation | `amazon/aws-cli:2.36.37@sha256:be6228bd99b4b0b9787543952aebfe93c66b5503121b68a724647c523c957a9d` |
| Execution registry preparation | `gcr.io/go-containerregistry/crane@sha256:fbdf6d55c5ae90d9ae637b9bd9f10119496fdf18a3b5f9cd3078ae6044161c18` |

## Publication, loader and graph

The published Linux AMD64 Control Plane image pulled at the selected digest.
Its OCI source revision label matched the reviewed Git SHA and the publisher's
build receipt reported that digest. The image's `validate-registry` binary
accepted the exact five mounted files in a network-disabled container.
[Control Plane publication receipt]

Packaging `make runtime-registry` passed using clean Control Plane loader
`703d9d11fda3f94e52b4cf4fad749d73cf52247f`. The nine invocations covered the
fixture, five Windows bundles, two integration bundles, and checkout `1.0.0`.
[Packaging loader gate]

The Environment preview and Kustomize render checked the Deployment Lock,
reviewed profile and private binding. The root selected one checkout AppProject,
three namespaces, three foundation Applications, and the Control Plane
Application with manual sync and pruning disabled. The runtime package mounted
`registry.json`, `jobs/analysis.yaml`, `jobs/checkout.json`,
`jobs/reporting.yaml`, and `policies/checkout-smoke.json`. The exact registry
entries cover only `checkout-api`. The reviewed graph contains no benchmark job
template or runner authority. Live health verified both immutable ConfigMaps
against the exact selected package. The Control Plane service account could
create Jobs in `perf-generators`. Bounded authorization queries denied creation
of namespaces, cluster roles, cluster role bindings, and service accounts or
RBAC in `perf-generators`.
[Environment fresh install] [Packaging selection decision]

## Disposable rehearsal

On 2026-12-01, the Environment substrate check matched the dedicated kind API and
observed `kube-system` UID to the approved private binding. Three Linux AMD64
nodes ran the reviewed node image, including a control plane and the selected
workload topology. All seven Argo CD workloads were Ready before root creation.
The live Argo CD inventory contained the `perfeng-local-checkout` AppProject and
the five expected Applications `perfeng-local-checkout-root`,
`perfeng-local-checkout-postgres`, `perfeng-local-checkout-seaweedfs`,
`perfeng-local-checkout-sample-sut`, and `perfeng-local-checkout-control-plane`.
The inventory showed zero benchmark AppProjects and Applications. The root and
all three foundation Applications synced at their reviewed revisions.
The foundation Services and sample workload were Ready. Argo CD tracking, the
PostgreSQL and SeaweedFS StatefulSet Pod and volume references, and the bound PV
claim UIDs matched. The Control Plane workload and `perfeng_control` schema were
absent before preparation.

A scoped preparer ran the six native Jobs in order. Each Job reported
`Complete=True` with its owned successful Pod. Read-only inspection of kubelet
`Pulled` events confirmed actual pulls of the pinned AWS CLI and crane
preparation images. The registry check verified k6 and Analysis manifest
digests. The kubelet also recorded actual pulls of those two images, the private
Control Plane migrator, the sample SUT, and the foundation images. The Ready
Control Plane Deployment used the same digest already pulled on its node. The
k6, normalization, and reporting Jobs owned three successful Pods for the
original Run. k6 ran on the generator worker and Analysis ran on the control-plane
node, with the reviewed Linux placement and exact runtime image IDs.

The bucket, database roles, migration, schema qualification, and shared runtime
grants passed. After definite policy absence the owner published the reviewed
bytes once with `If-None-Match: *`. A bounded read with the restricted runtime
profile matched all 498 bytes and the policy digest. Control Plane was manually
synced through the pinned Argo CD CLI. The readiness check passed after its
rollout. Only the private Control Plane image required a real pull credential.

The disposable rehearsal omitted the default
`argocd/perfeng-github-repository-credentials` Secret because Argo CD fetched the
public Environment and Packaging repositories anonymously. This deviated from
the pinned Environment fresh-install procedure, which calls for delivering that
Secret before root creation. Environment must review the deviation and record
its disposition before a retained activation can rely on anonymous Git access.
[Environment repository credential step]

The existing Environment smoke client submitted one `checkout-api` request to
`POST /v1/runs` against the pinned sample SUT. Its first polling attempt stopped
on a transient HTTP `503`. The same Run was recovered through authenticated GETs
with its original request unchanged and reached `COMPLETED` at revision 8.
The Run API registered `k6-summary-json`, `k6-json-points`, `raw-result/v2`,
`normalized-result/v1`, and `analysis-result/v1`.

An independent bounded S3 GET with the restricted runtime credential returned
the registered `analysis-result/v1` bytes through the pinned AWS CLI and
UID-checked SeaweedFS Service. Its range response proved a total of
1,584 bytes and the original bytes hashed to
`6accfc420e78be002128ae5b02a5d05e50c3ee9a80e471e3d77d2cbe958401e9`, equal to
the API registration. The report's Run, test, and normalized candidate artifact
matched the authenticated Run and its registration. Its policy matched the
Run's policy ID, version, digest, and the original stored policy's mode. The
Run request linked the report to the selected Linux descriptor. The descriptor
hash, checked profile, and live UID binding established the Linux identity.

The same scoped principal successfully read the checkout Run and sent one
schema-valid request assembled from the historical `local-kind-integration`
`1.0.1` benchmark entry. The request used its pinned pause image and upstream
revision `6c4fa68d5d88b3192862652c344b42c7738ecfc8`, corroborated by the
pause build change and the image creation time. The publisher's promotion
record pins the exact image digest. Live `POST /v1/runs` returned `403 FORBIDDEN` without a Run
location. The published handler validates the request and checks authorization
before repository acceptance. Read-only PostgreSQL snapshots and Kubernetes
Job identity inventories matched before, immediately after, and 30 seconds
after the request. They showed the same single completed checkout Run and
idempotency record, zero benchmark Runs, zero benchmark reservations, and zero
new Jobs. [Historical registry] [Pause build trigger] [Pause promotion]
[Published request handler]

## Handoff and rollout order

1. Packaging, Environment, Control Plane, and Infrastructure review these exact
   pins and the live and offline observations. The private handoff retains the
   target, Job and Pod identities, original report, registered locator, and
   credential delivery records under the approved scope.
2. Infrastructure verifies the separately approved target binding and Argo CD.
   Environment reviews the retained state and the exact Environment and
   Packaging selections under its retained operator tasks.
3. Environment reconciles the owned foundations and uses the reviewed
   preparation or adoption path for that target. The owner verifies the policy
   bytes, database grants, and image access before manually syncing Control Plane.
4. After the synced readiness check, Environment owns authorization and
   execution of its first retained checkout and return visit.

Environment issue #434 is closed and records the provisioning and private
handoff decision. Retained activation still requires separate authorization
under Environment operator tasks #407 and #408. Packaging, Environment, Control
Plane, and Infrastructure owner review remains pending. Benchmark qualification
and scoped report API adoption have separate owner gates.
[Control Plane issue] [Packaging issue] [Environment #434] [Environment #407]
[Environment #408]

[Control Plane issue]: https://github.com/stanimirivanov/perfeng-control-plane/issues/379
[Control Plane publication receipt]: https://github.com/stanimirivanov/perfeng-control-plane/actions/runs/38770304772/job/116544060162#step:7:1
[Published request handler]: https://github.com/stanimirivanov/perfeng-control-plane/blob/2a74a20f69773fd9d43072e41668087612cdbf9e/internal/httpapi/handler.go#L257-L280
[Packaging issue]: https://github.com/stanimirivanov/perfeng-k8s/issues/73
[Packaging loader gate]: https://github.com/stanimirivanov/perfeng-k8s/blob/226554ce56be6ff73dccb40d1329e7d7b0c47457/Makefile#L61-L71
[Packaging selection decision]: https://github.com/stanimirivanov/perfeng-k8s/blob/226554ce56be6ff73dccb40d1329e7d7b0c47457/docs/decisions/0005-separate-checkout-package-from-benchmark-qualification.md
[Environment fresh install]: https://github.com/stanimirivanov/perfeng-environment/blob/c7e71d0cb966ef8fe93aea00da10da09f566f50f/docs/checkout-fresh-install.md
[Environment repository credential step]: https://github.com/stanimirivanov/perfeng-environment/blob/c7e71d0cb966ef8fe93aea00da10da09f566f50f/docs/checkout-fresh-install.md#L88-L91
[Environment #434]: https://github.com/stanimirivanov/perfeng-environment/issues/434
[Environment #407]: https://github.com/stanimirivanov/perfeng-environment/issues/407
[Environment #408]: https://github.com/stanimirivanov/perfeng-environment/issues/408
[Historical registry]: https://github.com/stanimirivanov/perfeng-k8s/blob/4c762262422420a1a223e1d56c2c469ab1c38c89/bundles/local-kind-integration/1.0.1/registry.json
[Pause build trigger]: https://github.com/kubernetes/kubernetes/pull/132363
[Pause promotion]: https://github.com/kubernetes/k8s.io/pull/8261
