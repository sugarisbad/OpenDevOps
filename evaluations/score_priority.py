"""One-shot synthetic assessment. No gold file is read until predictions finish."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import statistics
import subprocess
import time

cli = argparse.ArgumentParser(description=__doc__)
cli.add_argument("binary", type=Path)
cli.add_argument("--local-pilot", action="store_true",
                 help="authorize synthetic IDs only on the dedicated isolated CI runner")
args = cli.parse_args()
if args.local_pilot and not (os.getenv("GITHUB_ACTIONS") == "true" and os.getenv("RUNNER_OS") == "Linux"):
    cli.error("pilot requires the dedicated Linux workflow")
binary = args.binary.resolve(strict=True)
env = {k: os.environ[k] for k in ("SYSTEMROOT", "WINDIR", "TEMP", "TMP") if k in os.environ}


def read(name, digest):
    raw = Path(__file__).with_name(name + ".jsonl").read_bytes().replace(b"\r\n", b"\n")
    if hashlib.sha256(raw).hexdigest() != digest:
        raise SystemExit("Qualification data changed")
    return [json.loads(line) for line in raw.splitlines()]


def run(params, raw):
    start = time.monotonic()
    proc = subprocess.run([binary, *params], input=raw, capture_output=True, env=env, timeout=32)
    elapsed = (time.monotonic() - start) * 1000
    if proc.returncode:
        return None, elapsed
    return json.loads(proc.stdout), elapsed


def predict(case):
    params = ["diagnose", "--file", "-", "--json"]
    text = "\n".join(v["line"] for v in case["observations"])
    plain, elapsed = run(params, text.encode())
    ids = list(dict.fromkeys(v["id"] for v in plain["findings"]))
    first = ids[0] if ids else None
    report, duration = run(params + ["--priority", "--as-of", "2026-05-19T09:20:00Z"], json.dumps(case).encode())
    d = report["priority"]
    assert d["state"] in ("check", "needs_evidence", "no_priority")
    assert (d["state"] == "check") == bool(d.get("id"))
    assert d["state"] != "needs_evidence" or d.get("request")
    assert case["scope"] not in json.dumps(report)
    result = {"first": (first, elapsed), "scoped": (d.get("id"), duration), "state": d["state"]}
    if args.local_pilot:
        chosen = first
        extra = 0
        result["called"] = len(ids) >= 2
        if result["called"]:
            response, extra = run(["ru", "triage", "--provider", "local", "--local-url",
                                   "http://127.0.0.1:18089/v1", "--model", "od-pilot", *ids], b"yes\n")
            chosen = response["priority"] if response and response.get("priority") in ids else "invalid"
        result["assisted"] = (chosen, elapsed + extra)
    return result


inputs = read("priority_inputs", "b0ac4eb312425b0a5d15eb4307e56e5c92928977e60b6b3030b812c730977c23")
predictions = [predict(case) for case in inputs]
gold = read("priority_gold", "23c1dc6785631363c5eda061b0bdb3febb747b1cca7c94f7c56817f5e9ca9052")
assert len(inputs) == len(gold) == 128
pairs = list(zip(predictions, gold))
for method in ["first", "scoped"] + (["assisted"] if args.local_pilot else []):
    group = [(p[method][0], g[1]) for p, g in pairs]
    print(method, json.dumps({
        "correct_priority_or_abstention": sum(a == b for a, b in group),
        "expected_priority": sum(b is not None for _, b in group),
        "correct_priority": sum(a == b and b is not None for a, b in group),
        "false_priority": sum(a not in (None, "invalid") and b is None for a, b in group),
        "wrong_priority": sum(a not in (None, "invalid", b) and b is not None for a, b in group),
        "missed_priority": sum(a is None and b is not None for a, b in group),
        "invalid": sum(a == "invalid" for a, _ in group),
        "median_ms": round(statistics.median(p[method][1] for p in predictions), 2),
    }))
print("scoped exact state and priority", sum(p["state"] == g[0] and p["scoped"][0] == g[1] for p, g in pairs))
if args.local_pilot:
    calls = [(p, g) for p, g in pairs if p["called"]]
    valid = sum(p["assisted"][0] != "invalid" for p, _ in calls)
    print("local model calls", len(calls), "valid", valid,
          "correct", sum(p["assisted"][0] == g[1] for p, g in calls),
          "matched first baseline", sum(p["first"][0] == g[1] for p, g in calls))
    if not valid:
        raise SystemExit("No accepted model responses")
if any(g[1] is None and p["scoped"][0] is not None for p, g in pairs):
    raise SystemExit("False priority in a required abstention case")
