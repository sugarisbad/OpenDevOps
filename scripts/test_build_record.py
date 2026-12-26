"""Exercise the CLI with an ephemeral in-memory key. Never persist private material."""
import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

binary = str(Path(sys.argv[1]).resolve())


def call(args, data=b"", code=0):
    result = subprocess.run([binary, "ru", *args], input=data, capture_output=True, timeout=30)
    if result.returncode != code or b"PRIVATE KEY" in result.stdout + result.stderr:
        raise RuntimeError("unexpected CLI result for " + args[0])
    return json.loads(result.stdout)


def openssl(*args, data=b""):
    return subprocess.run(["openssl", *args], input=data, capture_output=True,
                          check=True, timeout=15).stdout


with tempfile.TemporaryDirectory() as root:
    tmp = Path(root)
    private = openssl("genpkey", "-algorithm", "ED25519")
    pub = tmp / "public.pem"
    pub.write_bytes(openssl("pkey", "-pubout", data=private))
    target, policy, record = [tmp / name for name in ("job", "expected", "signed")]
    verify = ["verify-build", policy, pub, record, tmp]
    if os.getenv("GITHUB_ACTIONS") == "true":
        job = dict(provider="github", project=os.environ["GITHUB_REPOSITORY"],
                   workflow="ci.yml", run=os.environ["GITHUB_RUN_ID"],
                   sha=os.environ["GITHUB_SHA"], issuer="github-ci-test")
    else:
        job = dict(provider="github", project="demo/app", workflow="ci.yml",
                   run="41", sha="a"*40, issuer="local-test")
    target.write_text(json.dumps(job))
    signed = call(["sign-build", target, binary], private)
    record.write_text(json.dumps(signed))
    expected = dict(job, digest="sha256:" + hashlib.sha256(Path(binary).read_bytes()).hexdigest())
    for key, value in [("issuer", "other"), ("digest", "sha256:"+"0"*64),
                       ("project", "other"), ("run", "other")]:
        policy.write_text(json.dumps({**expected, key: value}))
        assert call(verify, code=1)["state"] == "scope_mismatch"
    policy.write_text(json.dumps(expected))
    record.write_text(json.dumps(dict(signed, payload=base64.b64encode(b"{}").decode())))
    assert call(verify, code=1)["state"] == "invalid_signature"
    record.write_text(json.dumps(signed))
    assert call(verify)["state"] == "ok"
    assert call(verify, code=1)["state"] == "replay"
    # Exercise the release entry point using exact bytes of a synthetic manifest.
    snap = json.loads(Path("examples/cloud/release-check.json").read_text())
    b = snap["build"]
    manifest = tmp / "manifest"
    manifest.write_bytes(b'{"schemaVersion":2}')
    digest = "sha256:" + hashlib.sha256(manifest.read_bytes()).hexdigest()
    raw = json.dumps(snap).replace(b["digest"], digest).replace('"completed"', '"success"').encode()
    job = {**b, "issuer": "synthetic", "run": str(b["run"])}
    del job["digest"]
    target.write_text(json.dumps(job))
    policy.write_text(json.dumps(dict(job, digest=digest)))
    record.write_text(json.dumps(call(["sign-build", target, manifest], private)))
    release = ["release", "--verify", *verify[1:]]
    assert call(release, raw.replace(digest.encode(), b"sha256:" + b"0"*64), 1)[-1]["state"] == "scope_mismatch"
    for bad in (raw.replace(b'"success"', b'"completed"'), raw.replace(b'"success"', b'"failed"'),
                raw.replace(b'"total_count": 1', b'"total_count": 2'), raw.replace(b'"demo"', b'"other"', 1)):
        assert call(release, bad, 1)[-1]["state"] == "release_unverified"
    assert call(release, raw)[-1]["state"] == "ok"
    assert call(release, raw, 1)[-1]["state"] == "replay"
    for provider in ("gitflic", "sourcecraft"):
        export = json.loads(raw)
        project = "42" if provider == "gitflic" else "demo/app"
        workflow = "" if provider == "gitflic" else "ci.yaml"
        export["scope"]["project"] = project
        for section in ("ci", "build"):
            export[section].update(provider=provider, project=project, workflow=workflow)
        spec = dict(job, provider=provider, project=project, workflow=workflow)
        target.write_text(json.dumps(spec))
        policy.write_text(json.dumps(dict(spec, digest=digest)))
        record.write_text(json.dumps(call(["sign-build", target, manifest], private)))

        def review(code=1):
            return call(release, json.dumps(export).encode(), code)[-1]["state"]

        if provider == "sourcecraft":
            export["ci"].update(slug="job", pages=[dict(id="abc", slug="job", status="success")])
            assert review() == "release_unverified"
            continue
        row = dict(id=b["run"], sha=b["sha"], status="success")
        export["ci"]["pages"] = [[row]]
        assert review() == "project_unverified"
        row["project_id"] = 43
        assert review() == "release_unverified"
        row["project_id"] = 42
        assert review(0) == "ok" and review() == "replay"
    print("PASS signed GitVerse/GitFlic exports, incomplete evidence retry, SourceCraft status only")
    print("PASS ephemeral CLI signing, independent hash, issuer, project, run, tamper, release and replay")
