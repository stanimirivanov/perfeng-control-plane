"""Contract tests for the provider's restricted intake handoff."""

import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest


COMMAND = Path(__file__).with_name("intake.py")
ROOT = COMMAND.parents[2]
PROVIDER = "stanimirivanov/perfeng-control-plane"
WORKFLOW_SHA = "1" * 40
WORKFLOW = f"{PROVIDER}/.github/workflows/owner-build.yml@{WORKFLOW_SHA}"
BASE = "a" * 40
HEAD = "b" * 40
START = "2026-12-03T08:00:00Z"


class RestrictedHandoffTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.store = Path(directory.name)
        workflow = self.put((ROOT / ".github/workflows/validate.yml").read_bytes())
        approved = self.put({
            "version": 1, "validationWorkflow": workflow, "targetBranch": "main",
            "actions": ["opened", "synchronize", "reopened"], "buildWorkflows": [WORKFLOW],
        })
        self.cursor = self.put({
            "version": 1, "approvedAt": START, "ciPolicy": approved, "afterSequence": 12,
            "afterDelivery": "delivery-12", "firstLedgerSequence": 7,
        })

    def put(self, value):
        raw = value if isinstance(value, bytes) else json.dumps(value, indent=1).encode() + b"\n"
        digest = hashlib.sha256(raw).hexdigest()
        path = self.store / digest
        path.write_bytes(raw)
        path.chmod(0o600)
        return "sha256:" + digest

    def event(self, sequence, *, action="synchronize", branch="main", number=391, base=BASE,
              head=HEAD, merged=False, builds=None, links=None):
        raw = self.put({
            "action": action, "number": number,
            "repository": {"id": 1354503944, "full_name": PROVIDER},
            "pull_request": {
                "number": number, "merged": merged, "updated_at": f"2026-12-03T09:{sequence:02}:00Z",
                "merged_at": "2026-12-03T09:14:00Z" if merged else None,
                "base": {"sha": base, "ref": branch, "repo": {"id": 1354503944}},
                "head": {"sha": head},
            },
        })
        return {
            "sequence": sequence, "delivery": f"delivery-{sequence}", "event": raw,
            "observedAt": f"2026-12-03T09:{sequence:02}:00Z",
            "builds": builds or [], "linkedPullRequests": links or [],
        }

    def run_handoff(self, events, through=None):
        if through is None:
            through = events[-1]["sequence"] if events else 12
        source = self.put({
            "version": 1, "cursor": self.cursor, "throughSequence": through, "events": events,
            "throughObservedAt": "2026-12-03T10:00:00Z",
        })
        return subprocess.run(
            [sys.executable, COMMAND, "--store", self.store, "--source", source,
             "--cursor", self.cursor], capture_output=True, check=False,
        )

    def handoff(self, events):
        result = self.run_handoff(events)
        self.assertEqual(result.returncode, 0, result.stderr.decode())
        return json.loads(result.stdout)

    def test_retains_an_eligible_gap_and_a_policy_exclusion(self):
        linked = [{"provider": PROVIDER, "number": 123}]
        eligible = self.event(13)
        excluded = self.event(14, branch="staging", number=392, links=linked)
        result = self.handoff([eligible, excluded])
        ledger = result["ledger"]
        self.assertEqual(ledger["firstSequence"], 7)
        self.assertEqual(ledger["throughSequence"], 8)
        row, exclusion = ledger["revisions"]
        self.assertEqual(row, {
            "sequence": 7, "observedAt": "2026-12-03T09:13:00Z", "event": eligible["event"],
            "pullRequest": {"number": 391, "head": HEAD}, "base": BASE,
            "mode": "prospective", "eligibility": "eligible",
        })
        self.assertEqual(exclusion["eligibility"], "excluded")
        self.assertEqual(exclusion["reason"], "pull request targets a branch outside the approved main policy")
        self.assertEqual(exclusion["linkedPullRequests"], linked)
        self.assertEqual(result["handoff"][0]["gaps"], ["missing baseline build", "missing candidate build"])
        self.assertEqual([entry["event"] for entry in result["events"]], [eligible["event"], excluded["event"]])

    def image(self, commit, contents=b"layer"):
        image_type = "application/vnd.oci.image"
        layer = {"digest": "sha256:" + hashlib.sha256(contents).hexdigest(),
                 "size": len(contents), "mediaType": f"{image_type}.layer.v1.tar"}

        def document(value, media):
            raw = json.dumps(value, separators=(",", ":")).encode()
            return raw, {"digest": "sha256:" + hashlib.sha256(raw).hexdigest(),
                         "size": len(raw), "mediaType": f"{image_type}.{media}"}

        config, config_entry = document({
            "architecture": "amd64", "os": "linux",
            "config": {"Labels": {"org.opencontainers.image.revision": commit}},
            "rootfs": {"type": "layers", "diff_ids": [layer["digest"]]},
        }, "config.v1+json")
        manifest, entry = document({
            "schemaVersion": 2, "config": config_entry, "layers": [layer],
        }, "manifest.v1+json")
        entry["platform"] = {"architecture": "amd64", "os": "linux"}
        files = {
            "oci-layout": b'{"imageLayoutVersion":"1.0.0"}',
            "index.json": json.dumps({"schemaVersion": 2, "manifests": [entry]}).encode(),
            "blobs/sha256/" + entry["digest"][7:]: manifest,
            "blobs/sha256/" + config_entry["digest"][7:]: config,
            "blobs/sha256/" + layer["digest"][7:]: contents,
        }
        buffer = io.BytesIO()
        with tarfile.open(fileobj=buffer, mode="w") as archive:
            for name, raw in files.items():
                member = tarfile.TarInfo(name)
                member.size = len(raw)
                archive.addfile(member, io.BytesIO(raw))
        return self.put(buffer.getvalue()), entry["digest"]

    def receipt(self, commit, output, *, run_id=1234, attempt=1, **changes):
        artifact, manifest = output
        run = self.put({
            "id": run_id, "run_attempt": attempt, "repository": {"full_name": PROVIDER},
            "path": ".github/workflows/owner-build.yml", "head_sha": WORKFLOW_SHA,
            "status": "completed", "conclusion": "success",
        })
        return self.put({
            "version": 1, "workflow": WORKFLOW, "run": run, "runID": run_id, "attempt": attempt,
            "sourceRepository": PROVIDER, "checkoutSHA": commit,
            "completedAt": "2026-12-03T09:38:00Z",
            "artifact": artifact, "manifest": manifest,
        } | changes)

    def builds(self, baseline, candidate):
        return {"baseline": baseline, "candidate": candidate, "observedAt": "2026-12-03T09:40:00Z"}

    def test_hands_off_verified_oci_pins_and_preserves_receipt_mismatches(self):
        base_image, head_image = self.image(BASE), self.image(HEAD)
        exact_base, exact_head = self.receipt(BASE, base_image), self.receipt(HEAD, head_image)
        merge = self.receipt("c" * 40, self.image("c" * 40))
        wrong = self.receipt(HEAD, head_image, manifest=base_image[1])
        result = self.handoff([
            self.event(13, builds=[self.builds(exact_base, exact_head)]),
            self.event(14, number=392, builds=[self.builds(exact_base, merge)]),
            self.event(15, number=393, builds=[self.builds(exact_base, wrong)]),
        ])
        accepted, merge_ref, artifact_mismatch = result["handoff"]
        self.assertEqual(accepted["request"], {
            "pullRequest": {"number": 391, "head": HEAD}, "base": BASE,
            "baselineSHA256": base_image[1][7:], "candidateSHA256": head_image[1][7:],
        })
        row = result["ledger"]["revisions"][0]
        receipt_bytes = (self.store / row["buildReceipt"][7:]).read_bytes()
        self.assertEqual(row["buildReceipt"], "sha256:" + hashlib.sha256(receipt_bytes).hexdigest())
        receipt = json.loads(receipt_bytes)
        self.assertEqual(receipt["baseline"]["receipt"], exact_base)
        self.assertEqual(receipt["candidate"]["receipt"], exact_head)
        self.assertEqual(receipt["candidate"]["artifact"], head_image[0])
        self.assertEqual(merge_ref["gaps"], ["candidate build checkout does not match the exact PR head"])
        self.assertEqual(artifact_mismatch["gaps"], ["candidate OCI manifest does not match the build receipt"])
        self.assertNotIn("request", merge_ref)
        self.assertNotIn("request", artifact_mismatch)
        self.assertEqual([row["eligibility"] for row in result["ledger"]["revisions"]], ["eligible"] * 3)

    def test_retains_retries_but_deduplicates_an_exact_pair(self):
        base_image, head_image = self.image(BASE), self.image(HEAD)
        exact_base, exact_head = self.receipt(BASE, base_image), self.receipt(HEAD, head_image)
        retry = self.receipt(HEAD, head_image, attempt=2)
        rebuilt = self.image(HEAD, b"rebuilt bytes")
        new_build = self.receipt(HEAD, rebuilt, run_id=1235)
        new_base = "d" * 40
        newer_base = self.receipt(new_base, self.image(new_base))
        new_head = "e" * 40
        newer_head = self.receipt(new_head, self.image(new_head))
        links = [{"provider": PROVIDER, "number": 123}]

        events = [
            self.event(13),
            self.event(14, builds=[self.builds(exact_base, exact_head)]),
            self.event(15, builds=[self.builds(exact_base, retry)], links=links),
            self.event(16, builds=[self.builds(exact_base, new_build)]),
            self.event(17, base=new_base, builds=[self.builds(newer_base, new_build)]),
            self.event(18, base=new_base, head=new_head, builds=[self.builds(newer_base, newer_head)]),
        ]
        result = self.handoff(events)
        self.assertEqual(self.handoff(events), result)
        rows = result["ledger"]["revisions"]
        self.assertEqual([row["sequence"] for row in rows], [7, 8, 9, 10])
        self.assertEqual([row["event"] for row in rows], [events[i]["event"] for i in [0, 3, 4, 5]])
        self.assertEqual([row["base"] for row in rows], [BASE, BASE, new_base, new_base])
        self.assertEqual(rows[0]["linkedPullRequests"], links)
        self.assertEqual(rows[-1]["pullRequest"]["head"], new_head)
        self.assertEqual([event["sequence"] for event in result["events"]], [13, 14, 15, 16, 17, 18])
        self.assertEqual(result["events"][2]["builds"][0]["candidate"], retry)
        self.assertEqual(result["handoff"][1]["request"]["candidateSHA256"], rebuilt[1][7:])

    def test_prospective_pair_reported_after_merge_stays_an_eligible_gap(self):
        exact_base = self.receipt(BASE, self.image(BASE))
        exact_head = self.receipt(HEAD, self.image(HEAD))
        events = [
            self.event(13, builds=[self.builds(exact_base, exact_head)]),
            self.event(14, action="closed", merged=True),
        ]
        result = self.handoff(events)
        self.assertEqual(result["ledger"]["revisions"][0]["eligibility"], "eligible")
        self.assertNotIn("buildReceipt", result["ledger"]["revisions"][0])
        self.assertEqual(result["handoff"][0]["gaps"], ["exact build pair was observed at or after merge"])
        self.assertEqual(result["events"][1]["event"], events[1]["event"])

    def test_selects_policy_revision_by_the_source_cursor_and_rejects_a_gap(self):
        actual = self.put((ROOT / ".github/workflows/validate.yml").read_bytes())
        updated = self.put(b"name: Updated\non:\n  pull_request:\n    types: [opened]\n")
        policy = self.put({
            "version": 1, "validationWorkflow": actual, "targetBranch": "main",
            "actions": ["opened", "synchronize", "reopened"], "buildWorkflows": [WORKFLOW],
            "changes": [{"fromSequence": 14, "validationWorkflow": updated, "actions": ["opened"]}],
        })
        self.cursor = self.put({
            "version": 1, "approvedAt": START, "ciPolicy": policy, "afterSequence": 12,
            "afterDelivery": "delivery-12", "firstLedgerSequence": 7,
        })
        first, second = self.event(13), self.event(14, number=392)
        result = self.handoff([first, second])
        self.assertEqual([row["eligibility"] for row in result["ledger"]["revisions"]],
                         ["eligible", "excluded"])
        self.assertEqual([event["validationWorkflow"] for event in result["events"]], [actual, updated])
        gap = self.run_handoff([second], through=13)
        self.assertNotEqual(gap.returncode, 0)
        self.assertIn(b"consecutive delivery order", gap.stderr)
        self.assertEqual(gap.stdout, b"")

    def test_rejects_tampered_original_event_bytes(self):
        event = self.event(13)
        (self.store / event["event"][7:]).write_bytes(b"{}")
        result = self.run_handoff([event])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"does not match its digest", result.stderr)
        self.assertEqual(result.stdout, b"")

    def test_keeps_an_empty_observed_window(self):
        result = self.handoff([])
        self.assertEqual(result["ledger"]["firstSequence"], 7)
        self.assertEqual(result["ledger"]["throughSequence"], 6)
        self.assertEqual(result["ledger"]["revisions"], [])

    def test_records_unapproved_workflow_and_detects_a_corrupted_oci_blob(self):
        image = self.image(HEAD)
        exact_base = self.receipt(BASE, self.image(BASE))
        other = self.receipt(HEAD, image, workflow=WORKFLOW[:-40] + "2" * 40)
        archive = (self.store / image[0][7:]).read_bytes()
        self.assertIn(b"layer\0", archive)
        damaged = self.put(archive.replace(b"layer\0", b"error\0", 1))
        corrupt = self.receipt(HEAD, (damaged, image[1]))
        result = self.handoff([
            self.event(13, builds=[self.builds(exact_base, other)]),
            self.event(14, number=392, builds=[self.builds(exact_base, corrupt)]),
        ])
        self.assertEqual([entry["gaps"] for entry in result["handoff"]], [
            ["candidate build workflow lacks owner approval"],
            ["candidate OCI blob does not match its descriptor"],
        ])

    def test_retains_distinct_lineage_from_repeated_policy_exclusions(self):
        first = self.event(13, action="labeled", links=[{"provider": PROVIDER, "number": 123}])
        second = self.event(14, action="labeled", links=[{"provider": PROVIDER, "number": 456}])
        result = self.handoff([first, second])
        self.assertEqual(len(result["ledger"]["revisions"]), 1)
        self.assertEqual(result["ledger"]["revisions"][0]["linkedPullRequests"], [
            {"provider": PROVIDER, "number": 123}, {"provider": PROVIDER, "number": 456},
        ])
        self.assertEqual([entry["event"] for entry in result["events"]], [first["event"], second["event"]])
