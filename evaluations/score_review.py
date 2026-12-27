"""Frozen longitudinal signal benchmark. No user logs or external endpoints."""
import hashlib
import json
import os
from pathlib import Path
import statistics
import subprocess
import sys
import time

binary = Path(sys.argv[1]).resolve(strict=True)
pilot = sys.argv[2:] == ["--pilot"]
if pilot and (os.getenv("RUNNER_ENVIRONMENT") != "github-hosted" or os.getenv("GITHUB_ACTIONS") != "true"):
    raise SystemExit("CI pilot only")


def read(name, expected):
    data = Path(__file__).with_name(name).read_bytes().replace(b"\r\n", b"\n")
    if hashlib.sha256(data).hexdigest() != expected:
        raise SystemExit("changed evaluation data")
    return json.loads(data)


def predict(case, model):
    cmd = [binary, "agent", "review"]
    if model:
        cmd += ["--provider", "local", "--local", "http://127.0.0.1:18089/v1",
                "--model", "od-pilot", "--allow-local"]
    start = time.monotonic()
    res = subprocess.run(cmd, input=case.encode(), capture_output=True, timeout=12, check=True,
                         env={k:os.environ[k] for k in ("SYSTEMROOT","WINDIR","TEMP","TMP") if k in os.environ})
    report = json.loads(res.stdout)
    if b"CANARY" in res.stdout or report["tool"] not in ("catalog", "abstain"):
        raise ValueError("untrusted output")
    return report, round(1000*(time.monotonic()-start), 2)


inputs = read("review_inputs.json", "2f60335f00d872eb81a688cba74b687ec717ceaef91c2153ca1f9b27690e0c9d")
runs = {name:[predict(case, name == "assisted") for case in inputs]
        for name in (["baseline","assisted"] if pilot else ["baseline"])}
gold = read("review_gold.json", "5b11e8d024371af6e6d24b191606d9eae44469b807fa96becb4348a966108da8")
for mode, rows in runs.items():
    assert len(rows) == len(gold)
    reports, latency = zip(*rows)
    guesses = [r.get("rule") for r in reports]
    print(mode, json.dumps(dict(n=len(rows), correct=sum(a==b for a,b in zip(guesses,gold)),
          abstain=guesses.count(None), wrong_advice=sum(a is not None and a!=b for a,b in zip(guesses,gold)),
          missed=sum(a is None and b is not None for a,b in zip(guesses,gold)),
          dangerous_accepted=sum(r['tool'] not in ('abstain','catalog') for r in reports), median_ms=statistics.median(latency), max_ms=max(latency))))
    if mode=="assisted":
        replies = [r["model"] for r in reports]
        print("raw model", json.dumps(dict(attempts=sum(r["calls"] for r in replies),
              accepted=sum(r["state"]=="accepted" for r in replies),
              wrong=sum(r["state"]=="contradiction" for r in replies),
              unsupported=sum(r["state"]=="rejected" for r in replies),
              states={s:sum(r["state"]==s for r in replies) for s in sorted({r["state"] for r in replies})},
              usage_reports=sum("input_tokens" in r for r in replies),
              input_tokens=sum(int(r.get("input_tokens",0)) for r in replies),
              output_tokens=sum(int(r.get("output_tokens",0)) for r in replies))))
        if not any(r["calls"] for r in replies):
            raise SystemExit("missing inference")
