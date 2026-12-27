"""End-to-end local task review, scoped runner and independent audit copy."""
import hashlib
import http.client
import json
from pathlib import Path
import os
import secrets
import subprocess
import sys
import tempfile
import time
from urllib.parse import urlsplit

root = Path(__file__).resolve().parents[1]
binary = Path(sys.argv[1]).resolve(strict=True)
env = {k: os.environ[k] for k in ("SYSTEMROOT", "WINDIR", "TEMP", "TMP") if k in os.environ}
keys = {role: secrets.token_hex(32) for role in ("operator", "approver", "runner")}
config = "".join(f"demo {r} {hashlib.sha256(k.encode()).hexdigest()} user-{r}\n" for r, k in keys.items())


def test(folder):
    source = folder / "journal"
    archive = folder / "copy"

    def copy(*args, ok=True):
        rc = subprocess.run([sys.executable, root / "scripts/audit_copy.py", source, archive, *args],
                            timeout=10, capture_output=True).returncode
        assert (rc == 0) == ok

    broker = subprocess.Popen([binary, "tasks", "serve", "--listen", "127.0.0.1:0",
                               "--journal", source, "--init-journal"], stdin=subprocess.PIPE,
                              stdout=subprocess.PIPE, env=env)
    try:
        broker.stdin.write(config.encode())
        broker.stdin.close()
        base = broker.stdout.readline().decode().strip()
        url = urlsplit(base)
        assert url.hostname == "127.0.0.1" and url.port
        conn = http.client.HTTPConnection(url.hostname, url.port, timeout=5)
        conn.request("GET", "/epoch")
        epoch = conn.getresponse().read().decode()

        def post(role, action, args):
            conn.request("POST", "/v1/demo/" + action, json.dumps(args), {
                "Content-Type": "application/json", "Authorization": "Bearer " + keys[role],
                "X-Request-ID": f"{epoch}.{int(time.time())}.{secrets.token_hex(16)}"})
            response = conn.getresponse()
            assert response.status == 200
            return json.loads(response.read())

        scope = ["--project", "demo", "--target", "lab", "--state-sha256", hashlib.sha256(b"lab").hexdigest()]
        plan = (root / "examples/iac/risk.json").read_bytes()
        fingerprint = subprocess.check_output([binary, "tasks", "fingerprint", *scope],
                                              env=env, input=plan, timeout=10).decode().strip()
        job = post("operator", "submit", ["iac-plan", fingerprint])
        copy("--init")
        old = archive.read_bytes()
        post("approver", "approve", [job["id"], "iac-plan", fingerprint, "user-operator"])
        conn.close()
        state = folder / "sandbox.state"
        state.write_bytes(b"STALE_PRIVATE_CANARY")
        stale = subprocess.run([binary, "tasks", "runner", "--server", base, "--action",
                                "iac-plan", "--reviewed", "--state-file", state, *scope],
                               input=plan, timeout=25, capture_output=True,
                               env=dict(env, OPENDEVOPS_RUNNER_TOKEN=keys["runner"]))
        assert stale.returncode == 1 and b"CANARY" not in stale.stdout + stale.stderr
        state.write_bytes(b"lab")
        result = subprocess.check_output([binary, "tasks", "runner", "--server", base, "--action",
                                          "iac-plan", "--reviewed", "--state-file", state, *scope], input=plan, timeout=25,
                                         env=dict(env, OPENDEVOPS_RUNNER_TOKEN=keys["runner"]))
        assert result.strip() == b"blocked"
        copy()
        copy()
        saved = archive.read_bytes()
        assert saved.startswith(old) and b"blocked" in saved and b"user-approver" in saved
        assert all(k.encode() not in saved for k in keys.values())
    finally:
        broker.terminate()
        broker.wait(timeout=10)
    sealed = folder / "snapshot.odexport"
    tool = [sys.executable, root / "scripts/audit_export.py", sealed]
    receipt = json.loads(subprocess.check_output([*tool,"--seal-from",archive,"--days","30"], timeout=10))
    verify = [*tool,"--expect",receipt["sha256"]]
    assert not json.loads(subprocess.check_output(verify,timeout=10))["deleted"]
    assert subprocess.run([*verify,"--delete-expired"],capture_output=True,timeout=10).returncode
    assert sealed.exists()
    # Only the temporary test export is backdated. The old external anchor must now reject it.
    sealed.write_bytes(sealed.read_bytes().replace(str(receipt["expires"]).encode(),b"1",1))
    assert subprocess.run(verify,capture_output=True,timeout=10).returncode
    expired = hashlib.sha256(sealed.read_bytes()).hexdigest()
    assert json.loads(subprocess.check_output([*tool,"--expect",expired,"--delete-expired"],timeout=10))["deleted"]
    assert not sealed.exists() and archive.read_bytes()==saved
    print("PASS separate process sealed export, anchor and expiry refusal")
    source.write_bytes(old)
    copy(ok=False)
    source.write_bytes(saved.replace(b"blocked", b"altered"))
    copy(ok=False)
    assert saved == archive.read_bytes()


with tempfile.TemporaryDirectory() as folder:
    test(Path(folder))
print("PASS scoped CLI review and external append-only audit copy")
