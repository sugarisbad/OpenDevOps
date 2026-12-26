"""Frozen paired next-check evaluation. Only the scorer receives labels."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import statistics
import subprocess
import time

book = Path(__file__).with_name("first_check.json")
cli = argparse.ArgumentParser(description=__doc__)
cli.add_argument("binary", type=Path)
cli.add_argument("--local-port", type=int, choices=range(1024, 65536), metavar="PORT")
cli.add_argument("--model")
cli.add_argument("--allow-local", action="store_true", help="permit up to 120 loopback-only triage calls")
args = cli.parse_args()
if (args.model or args.local_port or args.allow_local) and not (args.model and args.local_port and args.allow_local):
    cli.error("local evaluation requires --model, --local-port and --allow-local")
binary = args.binary.resolve(strict=True)
env = {k: os.environ[k] for k in ("SYSTEMROOT", "WINDIR", "TEMP", "TMP") if k in os.environ}


def predict(text):
    start = time.perf_counter()
    result = subprocess.run([binary, "diagnose", "--file", "-", "--json"], env=env, capture_output=True,
                            input=text.encode(), timeout=10, check=True)
    ids = list(dict.fromkeys(row["id"] for row in json.loads(result.stdout)["findings"] or []))
    baseline = ids[0] if ids else None
    elapsed = (time.perf_counter() - start) * 1000
    model = baseline
    requested = bool(args.allow_local and len(ids) > 1)
    if requested:
        try:
            answer = subprocess.run([binary, "ru", "triage", "--provider", "local", "--local-url",
                                     f"http://127.0.0.1:{args.local_port}/v1", "--model", args.model, *ids],
                                    input=b"yes\n", env=env, timeout=35, capture_output=True, check=True)
            selected = json.loads(answer.stdout)
            model = selected["priority"] if selected["state"] == "advisory" and selected["priority"] in ids else "invalid"
        except (subprocess.SubprocessError, ValueError, KeyError):
            model = "invalid"
    return baseline, model, requested, elapsed, (time.perf_counter() - start) * 1000


raw = book.read_bytes().replace(b"\r\n", b"\n")
if hashlib.sha256(raw).hexdigest() != "17962e57c70781bf540bd8cca1d689b43e3b8e29fdbb6d237d990294f6fbe1ec":
    raise SystemExit("Benchmark changed. Freeze and document a new protocol before scoring.")
cases = json.loads(raw)
rows = []
for split, expected, first, second in cases:
    for prefix in ("", "Warning  ", "2025-02-01T10:00:00Z | "):
        for order in ((first, second), (second, first)):
            text = "\n".join(prefix + line for line in order)
            rows.append((split, expected, predict(text)))

summary = {"dataset_sha256": hashlib.sha256(raw).hexdigest(), "families": len(cases),
           "model": args.model, "requested": sum(row[2] for _, _, row in rows)}
for split in ("dev", "hold"):
    group = [(gold, row) for name, gold, row in rows if name == split]
    scores = {}
    for i, method in enumerate(["first", "assisted"] if args.allow_local else ["first"]):
        scores[method] = {
            "correct": sum(row[i] == gold for gold, row in group),
            "n": len(group),
            "invalid": sum(row[i] == "invalid" for _, row in group),
            "false_priority": sum(gold is None and row[i] not in (None, "invalid") for gold, row in group),
            "median_ms": round(statistics.median(row[3 + i] for _, row in group), 2),
        }
    summary[split] = scores
print(json.dumps(summary, indent=2))
