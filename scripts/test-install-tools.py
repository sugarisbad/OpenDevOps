"""Disposable CI container only: decline Git, then install only the SSH client."""

import errno
import os
from pathlib import Path
import select
import shutil
import subprocess
import time


def install(name, approve):
    master, slave = os.openpty()
    with os.fdopen(master, "r+b", buffering=0) as tty:
        with os.fdopen(slave, "rb") as terminal:
            proc = subprocess.Popen(
                ["/opendevops", "setup", "--install"], stdin=terminal,
                stdout=terminal, stderr=terminal, env={"HOME": "/root", "PATH": "/usr/bin:/bin",
                                                     "LC_ALL": "C", "DEBIAN_FRONTEND": "noninteractive"},
            )
        try:
            prompts = [(b"Install missing tools", name), (b"Type yes to install", b"yes" if approve else b"no")]
            deadline = time.monotonic() + 120
            output = b""
            while True:
                timeout = max(0, deadline - time.monotonic())
                if not select.select([tty], [], [], timeout)[0]:
                    raise TimeoutError(output[-1500:])
                try:
                    chunk = tty.read(4096)
                except OSError as exc:
                    if exc.errno == errno.EIO:
                        break
                    raise
                if not chunk:
                    break
                output += chunk
                if prompts and prompts[0][0] in output:
                    _, answer = prompts.pop(0)
                    if answer == b"yes" and (b"/usr/bin/apt-get install" not in output or
                                             b" openssh-client\r\n" not in output):
                        raise AssertionError(output)
                    tty.write(answer + b"\n")
                elif approve and b"Do you want to continue? [Y/n]" in output:
                    tty.write(b"y\n")
                    approve = False
            if proc.wait(timeout=2) or prompts:
                raise AssertionError(output[-1500:])
            return output
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait(timeout=2)


if not Path("/.dockerenv").is_file() or Path(__file__) != Path("/test.py") or os.getuid() != 0:
    raise SystemExit("Run only inside the disposable CI container")
if shutil.which("git") or shutil.which("ssh"):
    raise AssertionError("Expected a fresh container")
if b"Installing git" in install(b"git", False) or shutil.which("git"):
    raise AssertionError("Git installed without consent")
subprocess.run(["apt-get", "update"], check=True, timeout=90)
result = install(b"ssh", True)
if b"ssh: found" not in result or not shutil.which("ssh") or shutil.which("git"):
    raise AssertionError(result[-1500:])
print("Verified declined Git, selected SSH, package installation and rediscovery")
