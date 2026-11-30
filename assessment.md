# Consumer impact for PR #380

1 newly broken

Newly broken: <code>stanimirivanov/argus</code>

Target <code>performance-catalog-pilot</code> · Counts cover disclosed consumer revisions.

Assessment <code>de0dff92ca9a0844d09ba7ba16af0345f2d7d1218fce09d2d6832cbbdfa70d32</code> · Population <code>54bfaa4e9c3c76915b3d1ce5c5fca38a49683243cf2c69d8f09d0441ee172f21</code>

Provider <code>stanimirivanov/perfeng-control-plane</code> · Target <code>performance-catalog-pilot</code>

| Live build | Source revision | Artifact SHA-256 |
| --- | --- | --- |
| Baseline | <code>35a57a3793703be81f824900c199bdf4bb76e7e9</code> | <code>70af284d23e482b1571d77b76da0257adcd7064a26f22f6f1bfc3c34187bcb95</code> |
| Candidate | <code>68b46a16f2d890424e837446344b57fb24900533</code> | <code>bead5fcfd7f5a33134660c93edd9b395e4d8161360a66b001b9a4e8b68a253bb</code> |

### newly exposed failure · <code>stanimirivanov/argus</code>

- Owner: <code>argus-pilot</code>
- Expected: <code>continuation</code>
- Consumer revision: <code>043ad416abcf347ea71a4f5f5c44b2011f154bc254fe661ac63105494385752d</code>
- Assertion revision: <code>043ad416abcf347ea71a4f5f5c44b2011f154bc254fe661ac63105494385752d</code>
- Registration revision: <code>05a56890645d898afcbd1bfdb0ab1d8d50f8af9cbc4639b4e22c12c3d62c5009</code>
- [Pinned replay bundle](https://github.com/stanimirivanov/perfeng-control-plane/blob/bf36ca5d4837be56ac121b65ed804d387d05b9c6/replay-case.json) · [Consumer CI input](replay-case-reference.json)
- Observed <code>baseline: approvedBaseline=&#34;approved-baseline&#34;&#44; catalog=&#34;accepted complete snapshot&#34;&#44; pages=2&#44; profile=&#34;checkout-smoke&#34;</code>
- Observed <code>candidate: catalog=&#34;rejected incomplete snapshot&#34;&#44; pages=1</code>

### passed · <code>stanimirivanov/argus</code>

- Owner: <code>argus-pilot</code>
- Expected: <code>single-page</code>
- Consumer revision: <code>043ad416abcf347ea71a4f5f5c44b2011f154bc254fe661ac63105494385752d</code>
- Assertion revision: <code>043ad416abcf347ea71a4f5f5c44b2011f154bc254fe661ac63105494385752d</code>
- Registration revision: <code>8ae731284c55e2ebdc7f8bddb1e468b5a6184784fdd969e68f2af4b1feed6d2b</code>
- Observed <code>baseline: approvedBaseline=&#34;approved-baseline&#34;&#44; catalog=&#34;accepted complete snapshot&#34;&#44; pages=1&#44; profile=&#34;checkout-smoke&#34;</code>
- Observed <code>candidate: approvedBaseline=&#34;approved-baseline&#34;&#44; catalog=&#34;accepted complete snapshot&#34;&#44; pages=1&#44; profile=&#34;checkout-smoke&#34;</code>

### unverified · <code>stanimirivanov/argus</code>

- Owner: <code>argus-pilot</code>
- Expected: <code>unavailable</code>
- Consumer revision: <code>043ad416abcf347ea71a4f5f5c44b2011f154bc254fe661ac63105494385752d</code>
- Assertion revision: <code>043ad416abcf347ea71a4f5f5c44b2011f154bc254fe661ac63105494385752d</code>
- Registration revision: <code>7f62bf3af342ab66c347bb3f3f9790bf7a3a7c8bbce15a50b8fef3535a3249a8</code>
- Missing evidence: <code>registered runner has no configured route</code>

Raw attempts and captures are restricted.
