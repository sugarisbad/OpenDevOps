"""Linux CI only. Upgrade and restore two distinct locally built journal-capable revisions."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import signal
import subprocess
import sys
import tempfile
import time
from urllib.parse import urlsplit


def probe(binary, journal, config, token, create):
    args = [binary, "tasks", "serve", "--listen", "127.0.0.1:0", "--journal", journal]
    if create:
        args.append("--init-journal")
    with config.open("rb") as stdin:
        proc = subprocess.Popen(args, stdin=stdin, stdout=subprocess.PIPE, env={"HOME": str(journal.parent)})
    try:
        url = urlsplit(proc.stdout.readline().decode().strip())
        assert url.hostname == "127.0.0.1" and url.port
        conn = http.client.HTTPConnection(url.hostname, url.port, timeout=5)
        conn.request("GET", "/epoch")
        epoch = conn.getresponse().read().decode()

        def post(action, data, status):
            conn.request("POST", "/v1/demo/" + action, data, {
                "Authorization": "Bearer " + token, "Content-Type": "application/json",
                "X-Request-ID": f"{epoch}.{int(time.time())}.{secrets.token_hex(16)}"})
            response = conn.getresponse()
            assert response.status == status
            return response.read()

        if create:
            post("revoke", "[]", 204)
        history = json.loads(post("history", "[]", 200))
        assert any(e["state"] == "runner_revoked" for e in history["audit"])
        post("submit", '["iac"]', 409)
        conn.close()
    finally:
        proc.send_signal(signal.SIGINT)
        proc.wait(timeout=15)
        proc.stdout.close()
    assert not Path(str(journal) + ".lock").exists()


def main(old, new):
    assert sys.platform == "linux" and os.environ.get("GITHUB_ACTIONS") == "true"
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        cfg = root / "accounts"
        journal = root / "audit"
        binary = root / "agent"
        token = secrets.token_hex(32)
        cfg.write_text("demo operator " + hashlib.sha256(token.encode()).hexdigest())
        binary.write_bytes(old.read_bytes())
        binary.chmod(0o700)
        probe(binary, journal, cfg, token, True)
        backup = {p: p.read_bytes() for p in (binary, cfg, journal)}
        assert backup[binary] != new.read_bytes()
        binary.write_bytes(new.read_bytes())
        probe(binary, journal, cfg, token, False)
        assert journal.read_bytes().startswith(backup[journal])
        journal.write_bytes(journal.read_bytes()[:-3])
        with cfg.open("rb") as stdin:
            failed = subprocess.run([binary, "tasks", "serve", "--journal", journal,
                                     "--listen", "127.0.0.1:0"], stdin=stdin, capture_output=True, timeout=10)
        assert failed.returncode == 1 and not failed.stdout
        for path, data in backup.items():
            path.write_bytes(data)
            assert path.read_bytes() == data
        probe(binary, journal, cfg, token, False)
        print("PASS previous revision, upgraded revocation, damaged journal refusal, full rollback")


if __name__ == "__main__":
    main(Path(sys.argv[1]), Path(sys.argv[2]))
