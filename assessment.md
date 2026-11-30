# Consumer impact for PR #380

1 newly broken

Newly broken: <code>stanimirivanov/argus</code>

Target <code>performance-catalog-pilot</code> · Counts cover disclosed consumer revisions.

Assessment <code>79bab7add96de62a2630a953794d0c9d84bca54c3a734e07368cc64b09382d90</code> · Population <code>5b0017201705d765695c4f492461c6e333cb4467958313385ce90f3eb5767598</code>

Provider <code>stanimirivanov/perfeng-control-plane</code> · Target <code>performance-catalog-pilot</code>

| Live build | Source revision | Artifact SHA-256 |
| --- | --- | --- |
| Baseline | <code>35a57a3793703be81f824900c199bdf4bb76e7e9</code> | <code>70af284d23e482b1571d77b76da0257adcd7064a26f22f6f1bfc3c34187bcb95</code> |
| Candidate | <code>68b46a16f2d890424e837446344b57fb24900533</code> | <code>bead5fcfd7f5a33134660c93edd9b395e4d8161360a66b001b9a4e8b68a253bb</code> |

### newly exposed failure · <code>stanimirivanov/argus</code>

- Owner: <code>argus-pilot</code>
- Expected: <code>continuation</code>
- Consumer revision: <code>57a049a43a713571184e72fea6570b9aee5eca26d1cb24a3d2515328d302b952</code>
- Assertion revision: <code>57a049a43a713571184e72fea6570b9aee5eca26d1cb24a3d2515328d302b952</code>
- Registration revision: <code>31c7c225450e44fac4eb71ec0c24c3be6aec7f16879a11a80be75e96ea49fddc</code>
- [Pinned replay bundle](https://github.com/stanimirivanov/perfeng-control-plane/blob/bf36ca5d4837be56ac121b65ed804d387d05b9c6/replay-case.json) · [Consumer CI input](replay-case-reference.json)
- Observed <code>baseline: approvedBaseline=&#34;approved-baseline&#34;&#44; catalog=&#34;accepted complete snapshot&#34;&#44; pages=2&#44; profile=&#34;checkout-smoke&#34;</code>
- Observed <code>candidate: catalog=&#34;rejected incomplete snapshot&#34;&#44; pages=1</code>

### passed · <code>stanimirivanov/argus</code>

- Owner: <code>argus-pilot</code>
- Expected: <code>single-page</code>
- Consumer revision: <code>57a049a43a713571184e72fea6570b9aee5eca26d1cb24a3d2515328d302b952</code>
- Assertion revision: <code>57a049a43a713571184e72fea6570b9aee5eca26d1cb24a3d2515328d302b952</code>
- Registration revision: <code>80b739d4a69f21961bd21cdb4375a18a5e6f37c84ba883c7f35f0ae0cdf943a4</code>
- Observed <code>baseline: approvedBaseline=&#34;approved-baseline&#34;&#44; catalog=&#34;accepted complete snapshot&#34;&#44; pages=1&#44; profile=&#34;checkout-smoke&#34;</code>
- Observed <code>candidate: approvedBaseline=&#34;approved-baseline&#34;&#44; catalog=&#34;accepted complete snapshot&#34;&#44; pages=1&#44; profile=&#34;checkout-smoke&#34;</code>

### unverified · <code>stanimirivanov/argus</code>

- Owner: <code>argus-pilot</code>
- Expected: <code>unavailable</code>
- Consumer revision: <code>57a049a43a713571184e72fea6570b9aee5eca26d1cb24a3d2515328d302b952</code>
- Assertion revision: <code>57a049a43a713571184e72fea6570b9aee5eca26d1cb24a3d2515328d302b952</code>
- Registration revision: <code>a5b3ed6db4aa0836641c1b7c6bfbaf2c3dcdb1879e1f946c5c20ca62ad5edfec</code>
- Missing evidence: <code>registered runner has no configured route</code>

Raw attempts and captures are restricted.
