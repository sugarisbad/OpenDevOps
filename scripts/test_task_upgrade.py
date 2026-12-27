"""Offline smoke test for a trusted, already-built OpenDevOps binary."""
import hashlib
import http.client
import os
from pathlib import Path
import secrets
import shutil
import time
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit


def boot(binary, config, token):
    with config.open("rb") as stream:
        proc = subprocess.Popen(
            [binary, "tasks", "serve", "--listen", "127.0.0.1:0"],
            stdin=stream, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
            env={k: os.environ[k] for k in ("SYSTEMROOT", "WINDIR", "TEMP", "TMP") if k in os.environ},
        )
    try:
        url = urlsplit(proc.stdout.readline().decode().strip())
        assert url.hostname == "127.0.0.1" and url.port
        conn = http.client.HTTPConnection(url.hostname, url.port, timeout=5)
        try:
            conn.request("POST", "/v1/demo/history", "[]", {
                "Authorization": "Bearer " + token,
                "Content-Type": "application/json",
            })
            response = conn.getresponse()
            assert response.status == 200
            assert token.encode() not in response.read()
        finally:
            conn.close()
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        proc.stdout.close()


def main(binary):
    with tempfile.TemporaryDirectory(prefix="od-upgrade-") as root:
        folder = Path(root)
        current = folder / binary.name
        shutil.copy2(binary, current)
        config = folder / "access"
        token = secrets.token_hex(32)
        config.write_text("demo viewer " + hashlib.sha256(token.encode()).hexdigest() + "\n")
        boot(current, config, token)
        backup = folder / "backup"
        backup.mkdir()
        for item in (current, config):
            shutil.copy2(item, backup / item.name)
        config.write_text("invalid candidate configuration\n")
        with config.open("rb") as stream:
            failed = subprocess.run(
                [current, "tasks", "serve", "--listen", "127.0.0.1:0"],
                stdin=stream, capture_output=True, timeout=10, check=False,
            )
        assert failed.returncode == 1 and not failed.stdout
        for item in (current, config):
            # Windows can briefly retain an image handle after process exit.
            for attempt in range(11):
                try:
                    shutil.copy2(backup / item.name, item)
                    break
                except PermissionError as exc:
                    if getattr(exc, "winerror", None) != 32 or attempt == 10:
                        raise
                    time.sleep(0.2)
        boot(current, config, token)
    print("PASS isolated binary installation, bad configuration refusal and restore")


if __name__ == "__main__":
    main(Path(sys.argv[1]).resolve(strict=True))
