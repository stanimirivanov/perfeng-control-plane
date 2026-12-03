"""Reconcile an owner-retained Perfeng delivery export for Argus and intake."""

import argparse
from bisect import bisect_right
import hashlib
import json
from operator import itemgetter
import os
from datetime import datetime
from pathlib import Path
import re
import sys
import tarfile
import tempfile


PROVIDER = "stanimirivanov/perfeng-control-plane"
PROVIDER_ID = 1354503944
CONSUMER = "stanimirivanov/argus"
DIGEST = re.compile(r"sha256:[0-9a-f]{64}")
COMMIT = re.compile(r"[0-9a-f]{40}")
STAMP = re.compile(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])")
REPOSITORY = re.compile(r"[a-z0-9_.-]+/[a-z0-9_.-]+")
WORKFLOW = re.compile(r"([a-z0-9_.-]+/[a-z0-9_.-]+)/(\.github/workflows/[a-zA-Z0-9_.-]+\.ya?ml)@([0-9a-f]{40})")
OCI_LAYER = re.compile(r"application/vnd\.oci\.image\.layer\.(?:nondistributable\.)?v1\.tar(?:\+gzip|\+zstd)?")
MAX_DOCUMENT = 25 * 1024 * 1024


class Invalid(ValueError):
    """Report a fixed reason without exposing restricted evidence contents."""


def require(condition, reason):
    if not condition:
        raise Invalid(reason)


def matches(pattern, value):
    return isinstance(value, str) and pattern.fullmatch(value) is not None


def positive(value):
    return type(value) is int and value > 0


def timestamp(value):
    require(matches(STAMP, value), "expected an RFC 3339 observation time")
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def digest(raw):
    return "sha256:" + hashlib.sha256(raw).hexdigest()


def unique_object(items):
    result = {}
    for key, value in items:
        require(key not in result, "duplicate JSON key in retained evidence")
        result[key] = value
    return result


class Store:
    """Resolve locally staged originals by digest within one restricted directory."""

    def __init__(self, path):
        require(path.is_dir() and path.stat().st_mode & 0o077 == 0,
                "expected a private evidence directory")
        self.path = path

    def path_of(self, ref):
        require(matches(DIGEST, ref), "expected an immutable evidence digest")
        path = self.path / ref[7:]
        require(path.is_file() and not path.is_symlink() and path.stat().st_mode & 0o077 == 0,
                "retained object is unavailable or has unsafe permissions")
        return path

    def raw(self, ref):
        with self.path_of(ref).open("rb") as stream:
            raw = stream.read(MAX_DOCUMENT + 1)
        require(len(raw) <= MAX_DOCUMENT and digest(raw) == ref,
                "retained document does not match its digest or exceeds the size limit")
        return raw

    def document(self, ref):
        return json_object(self.raw(ref))

    def retain(self, value):
        raw = json.dumps(value, sort_keys=True, indent=2).encode() + b"\n"
        ref = digest(raw)
        destination = self.path / ref[7:]
        # Create once even if two operators reproduce the same handoff concurrently.
        with tempfile.NamedTemporaryFile(dir=self.path) as temporary:
            temporary.write(raw)
            temporary.flush()
            os.fsync(temporary.fileno())
            try:
                os.link(temporary.name, destination)
            except FileExistsError:
                require(self.raw(ref) == raw, "retained build pair does not match its digest")
        return ref


def json_object(raw):
    document = json.loads(raw, object_pairs_hook=unique_object)
    require(isinstance(document, dict), "expected a retained JSON object")
    return document


def oci_image(store, artifact, expected_manifest, checkout):
    with store.path_of(artifact).open("rb") as stream:
        require("sha256:" + hashlib.file_digest(stream, "sha256").hexdigest() == artifact,
                "OCI archive does not match the retained artifact digest")
        stream.seek(0)
        with tarfile.open(fileobj=stream, mode="r:") as archive:
            entries = {}
            for entry in archive:
                require(len(entries) < 2048 and entry.name not in entries, "ambiguous OCI archive entries")
                entries[entry.name] = entry

            def member(name):
                entry = entries.get(name)
                require(entry is not None and entry.isfile(), "OCI archive does not contain its referenced blobs")
                return entry

            def read(name):
                entry = member(name)
                require(entry.size <= MAX_DOCUMENT, "OCI metadata exceeds the size limit")
                with archive.extractfile(entry) as payload:
                    return json_object(payload.read())

            def blob(descriptor):
                ref = descriptor["digest"]
                require(matches(DIGEST, ref), "invalid OCI blob digest")
                name = "blobs/sha256/" + ref[7:]
                entry = member(name)
                size = descriptor["size"]
                require(type(size) is int and entry.size == size, "OCI blob size does not match its descriptor")
                with archive.extractfile(entry) as payload:
                    require("sha256:" + hashlib.file_digest(payload, "sha256").hexdigest() == ref,
                            "OCI blob does not match its descriptor")
                return name

            layout, index = read("oci-layout"), read("index.json")
            require(layout["imageLayoutVersion"] == "1.0.0" and index["schemaVersion"] == 2,
                    "expected an OCI image layout")
            images = index["manifests"]
            require(isinstance(images, list) and len(images) == 1
                    and images[0]["mediaType"] == "application/vnd.oci.image.manifest.v1+json",
                    "expected one OCI image manifest")
            image = images[0]
            require(image["digest"] == expected_manifest, "OCI manifest does not match the build receipt")
            manifest = read(blob(image))
            config_descriptor = manifest["config"]
            require(manifest["schemaVersion"] == 2 and
                    config_descriptor["mediaType"] == "application/vnd.oci.image.config.v1+json",
                    "invalid OCI image manifest")
            config = read(blob(config_descriptor))
            require(config["os"] == "linux" and config["architecture"] == "amd64",
                    "expected the Linux AMD64 control-plane image")
            require(config["config"]["Labels"]["org.opencontainers.image.revision"] == checkout,
                    "OCI revision label does not match the recorded checkout")
            layers = manifest["layers"]
            require(isinstance(layers, list) and layers, "expected a nonempty OCI layer array")
            rootfs = config.get("rootfs")
            require(isinstance(rootfs, dict) and rootfs.get("type") == "layers",
                    "OCI rootfs does not match the layer array")
            diff_ids = rootfs.get("diff_ids")
            require(isinstance(diff_ids, list) and len(layers) == len(diff_ids)
                    and all(matches(DIGEST, ref) for ref in diff_ids),
                    "OCI rootfs does not match the layer array")
            for layer in layers:
                require(isinstance(layer, dict) and matches(OCI_LAYER, layer.get("mediaType")),
                        "invalid OCI layer descriptor")
                blob(layer)
            return config_descriptor["digest"]


def verified_build(store, role, ref, expected, workflows, observed):
    side = "base" if role == "baseline" else "head"
    if ref is None:
        return None, f"missing {role} build"
    try:
        receipt = store.document(ref)
        workflow = receipt["workflow"]
        require(receipt["version"] == 1 and workflow in workflows, "build workflow lacks owner approval")
        owner, path, workflow_sha = WORKFLOW.fullmatch(workflow).groups()
        run = store.document(receipt["run"])
        run_path = run.get("path")
        require(positive(receipt["runID"]) and positive(receipt["attempt"])
                and run["id"] == receipt["runID"] and run["run_attempt"] == receipt["attempt"]
                and run["repository"]["full_name"] == owner
                and isinstance(run_path, str) and run_path.split("@", 1)[0] == path
                and run["head_sha"] == workflow_sha and run["status"] == "completed" and run["conclusion"] == "success",
                "build run attempt does not match the approved workflow and receipt")
        require(receipt["sourceRepository"] == PROVIDER and receipt["checkoutSHA"] == expected,
                f"build checkout does not match the exact PR {side}")
        require(timestamp(receipt["completedAt"]) <= observed, "build receipt postdates the pair observation")
        config = oci_image(store, receipt["artifact"], receipt["manifest"], expected)
        return {
            "receipt": ref, "run": receipt["run"], "checkoutSHA": expected,
            "artifact": receipt["artifact"], "manifest": receipt["manifest"], "config": config,
        }, None
    except Invalid as error:
        return None, f"{role} {error}"
    except (OSError, KeyError, TypeError, ValueError, tarfile.TarError):
        return None, f"{role} build evidence is unreadable or malformed"


def build_observations(record, through):
    require(isinstance(record["builds"], list), "expected the original build pair observations")
    attempts = record["builds"] or [{"observedAt": record["observedAt"], "baseline": None, "candidate": None}]
    observed = timestamp(record["observedAt"])
    for attempt in attempts:
        reported = timestamp(attempt["observedAt"])
        require(observed <= reported <= through, "build observation lies outside the retained source window")
        observed = reported
        yield reported, attempt


def verified_pair(store, row, attempt, workflows, reported, merged):
    baseline, base_gap = verified_build(store, "baseline", attempt.get("baseline"),
                                        row["base"], workflows, reported)
    candidate, head_gap = verified_build(store, "candidate", attempt.get("candidate"),
                                         row["pullRequest"]["head"], workflows, reported)
    gaps = [gap for gap in (base_gap, head_gap) if gap]
    if not gaps and merged is not None and reported >= merged:
        gaps.append("exact build pair was observed at or after merge")
    return baseline, candidate, gaps


def paired_control(store, row, baseline, candidate):
    coordinates = {"pullRequest": row["pullRequest"], "base": row["base"]}
    receipt = store.retain({
        "version": 1, "provider": PROVIDER, "event": row["event"], **coordinates,
        "baseline": baseline, "candidate": candidate,
    })
    request = {
        **coordinates, "baselineSHA256": baseline["manifest"][7:], "candidateSHA256": candidate["manifest"][7:],
    }
    return receipt, request


def lineage_keys(links):
    return {(link["provider"], link["number"]) for link in links}


def ledger_links(keys):
    return [{"provider": provider, "number": number} for provider, number in sorted(keys)]


def revision(event, record, actions):
    request = event["pull_request"]
    base, head = request["base"], request["head"]
    number = event["number"]
    require(positive(number) and number == request["number"]
            and event["repository"]["id"] == PROVIDER_ID
            and event["repository"]["full_name"] == PROVIDER
            and base["repo"]["id"] == PROVIDER_ID
            and matches(COMMIT, base["sha"]) and matches(COMMIT, head["sha"]),
            "invalid provider pull request event")
    links = record.get("linkedPullRequests", [])
    require(isinstance(links, list) and all(
        matches(REPOSITORY, link["provider"]) and positive(link["number"])
        and (link["provider"], link["number"]) != (PROVIDER, number)
        for link in links), "invalid known lineage links")
    row = {
        "pullRequest": {"number": number, "head": head["sha"]},
        "base": base["sha"], "observedAt": record["observedAt"], "event": record["event"],
        "mode": "prospective", "eligibility": "eligible",
    }
    if links:
        row["linkedPullRequests"] = ledger_links(lineage_keys(links))
    reason = None
    if base["ref"] != "main":
        reason = "pull request targets a branch outside the approved main policy"
    elif event["action"] not in actions:
        reason = "pull request action is outside the approved validation policy"
    if reason:
        row.update(eligibility="excluded", reason=reason)
    return row


def validation_policies(store, policy):
    changes = policy.get("changes", [])
    require(isinstance(changes, list) and all(positive(change["fromSequence"]) for change in changes),
            "expected original source ordinals for policy changes")
    policies = [{**policy, "fromSequence": 0}, *changes]
    starts = [version["fromSequence"] for version in policies]
    require(starts == sorted(set(starts)), "policy changes must follow source sequence order")
    for version in policies:
        actions = version["actions"]
        require(isinstance(actions, list) and actions and all(isinstance(action, str) and action for action in actions),
                "expected the approved pull request action policy")
        store.raw(version["validationWorkflow"])
    return starts, policies


def load_events(store, events, after, previous, through, policy):
    starts, policies = validation_policies(store, policy)
    records, seen, merges = [], {}, {}
    for sequence, record in enumerate(events, after + 1):
        observed = timestamp(record["observedAt"])
        require(record["sequence"] == sequence and previous <= observed <= through,
                "source export must preserve consecutive delivery order and observation times")
        previous = observed
        delivery, ref = record["delivery"], record["event"]
        require(isinstance(delivery, str) and delivery and seen.get(delivery, ref) == ref,
                "missing or conflicting source delivery identifier")
        seen[delivery] = ref
        event = store.document(ref)
        applied = policies[bisect_right(starts, sequence) - 1]
        row = revision(event, record, applied["actions"])
        pull = event["pull_request"]
        if event["action"] == "closed" and pull["merged"] is True:
            merged = timestamp(pull["merged_at"])
            require(merged <= observed and merges.get(event["number"], merged) == merged,
                    "invalid or conflicting original merge time")
            merges[event["number"]] = merged
        records.append((record, row, applied["validationWorkflow"]))
    return records, merges


class RevisionRows:
    """Keep the original eligibility and add one row per distinct artifact pair."""

    def __init__(self, ledger, handoff, first, row):
        self.ledger = ledger
        self.handoff = handoff
        self.first = first
        self.builds = set()
        self.pending = self.append(row)

    def append(self, row):
        ledger_row = {**row, "sequence": self.first + len(self.ledger)}
        control = {"sequence": ledger_row["sequence"], "event": row["event"], "gaps": []}
        self.ledger.append(ledger_row)
        self.handoff.append(control)
        return ledger_row, control

    def gap(self, gaps):
        if self.pending is not None:
            control = self.pending[1]
            control["gaps"] = list(dict.fromkeys(control["gaps"] + gaps))

    def accept(self, store, row, baseline, candidate):
        pair = baseline["manifest"], candidate["manifest"]
        if pair in self.builds:
            return
        self.builds.add(pair)
        ledger_row, control = self.pending or self.append(row)
        self.pending = None
        receipt, request = paired_control(store, ledger_row, baseline, candidate)
        ledger_row["buildReceipt"] = receipt
        control.update(buildReceipt=receipt, request=request, gaps=[])


def handoff(store, source_ref, cursor_ref):
    source, cursor = store.document(source_ref), store.document(cursor_ref)
    require(source["version"] == cursor["version"] == 1 and source["cursor"] == cursor_ref,
            "source export does not match the independently supplied approved cursor")
    policy_ref = cursor["ciPolicy"]
    policy = store.document(policy_ref)
    require(policy["version"] == 1 and policy["targetBranch"] == "main",
            "expected the approved main validation policy")
    after = cursor["afterSequence"]
    after_delivery = cursor.get("afterDelivery") if after else None
    first = cursor["firstLedgerSequence"]
    events = source["events"]
    require(type(after) is int and after >= 0 and positive(first)
            and (after == 0 or bool(after_delivery and isinstance(after_delivery, str)))
            and isinstance(events, list) and source["throughSequence"] == after + len(events),
            "source export does not cover the claimed sequence range")
    previous = timestamp(cursor["approvedAt"])
    through = timestamp(source["throughObservedAt"])
    require(previous <= through, "source window ends before the approved cursor")
    workflows = policy["buildWorkflows"]
    require(isinstance(workflows, list) and all(matches(WORKFLOW, entry) for entry in workflows),
            "expected owner-approved immutable build workflows")
    records, merges = load_events(store, events, after, previous, through, policy)
    history, timeline = [], []
    for record, row, validation_workflow in records:
        source_record = {
            "sequence": record["sequence"], "delivery": record["delivery"], "event": row["event"],
            "observedAt": row["observedAt"], "validationWorkflow": validation_workflow,
            "linkedPullRequests": record.get("linkedPullRequests", []), "builds": [],
        }
        history.append(source_record)
        if record["delivery"] == after_delivery:
            source_record.update(disposition="cursor-redelivery", builds=record["builds"])
            continue
        timeline.append((timestamp(row["observedAt"]), row, source_record, None))
        if row["eligibility"] == "excluded":
            source_record["builds"] = record["builds"]
            continue
        for reported, attempt in build_observations(record, through):
            timeline.append((reported, row, source_record, attempt))

    rows, controls = [], []
    revisions, exclusions = {}, set()
    # Stable sorting breaks time ties by original delivery and then attempt order.
    timeline.sort(key=itemgetter(0))
    for reported, row, source_record, attempt in timeline:
        number = row["pullRequest"]["number"]
        revision_key = (number, row["base"], row["pullRequest"]["head"])
        if row["eligibility"] == "excluded":
            exclusion_key = (revision_key, row["reason"])
            if exclusion_key not in exclusions:
                exclusions.add(exclusion_key)
                rows.append({**row, "sequence": first + len(rows)})
            continue
        if attempt is None:
            if revision_key not in revisions:
                revisions[revision_key] = RevisionRows(rows, controls, first, row)
            continue

        revision_rows = revisions[revision_key]
        baseline, candidate, gaps = verified_pair(store, row, attempt, workflows, reported, merges.get(number))
        source_record["builds"].append({**attempt, "gaps": gaps})
        if gaps:
            revision_rows.gap(gaps)
        else:
            rebuilt_row = {**row, "observedAt": attempt["observedAt"]}
            revision_rows.accept(store, rebuilt_row, baseline, candidate)
    return {
        "sourceExport": source_ref, "cursor": cursor_ref, "events": history,
        "throughSequence": source["throughSequence"], "throughObservedAt": source["throughObservedAt"],
        "ledger": {
            "provider": PROVIDER, "consumer": CONSUMER, "ciPolicy": policy_ref,
            "firstSequence": first, "throughSequence": first + len(rows) - 1, "revisions": rows,
        },
        "handoff": controls,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--store", required=True, type=Path)
    parser.add_argument("--source", required=True, help="digest of the original evidence export index")
    parser.add_argument("--cursor", required=True, help="independently retained digest of the approved cursor")
    args = parser.parse_args()
    try:
        result = handoff(Store(args.store), args.source, args.cursor)
    except Invalid as error:
        parser.exit(1, f"intake: {error}\n")
    except (OSError, KeyError, TypeError, ValueError):
        parser.exit(1, "intake: unreadable or malformed retained evidence\n")
    json.dump(result, sys.stdout, indent=2)
    print()


if __name__ == "__main__":
    main()
