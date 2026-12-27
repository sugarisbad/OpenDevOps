"""Exercise first-run setup on a Linux pseudo-terminal with no inherited credentials."""

import errno
import json
import os
from pathlib import Path
import select
import subprocess
import tempfile
import time


PROMPTS = (
    (b"Tool name to configure", b"helm\n"),
    (b"Absolute path to helm", b"relative/helm\n"),
    (b"enter an absolute local path", b"/bin/false\n"),
    (b"Updated helm.", b"\n"),
    (b"Install missing tools", b"\n"),
    (b"Connection names", b"openai,aws,grafana\n"),
    (b"OpenAI model ID", b"\n"),
    (b"Use OpenAI by default", b"\n"),
    (b"OpenAI API key", b"\n"),
    (b"Check openai model metadata", b"n\n"),
    (b"AWS profile name", b"team\n"),
    (b"AWS region", b"us-east-1\n"),
    (b"configure SSO profile", b"\n"),
    (b"grafana origin", b"https://grafana.example\n"),
    (b"grafana bearer token", b"\n"),
    (b"Check grafana", b"n\n"),
    (b"Connection names", b"\n"),
)


def launch(home, first_run):
    # Exclude CI, OPENAI_API_KEY, provider credentials and external CLI tools.
    env = {"HOME": home, "XDG_CONFIG_HOME": home, "PATH": home}
    master, slave = os.openpty()
    with os.fdopen(master, "r+b", buffering=0) as tty:
        with os.fdopen(slave, "rb") as terminal:
            proc = subprocess.Popen(
                ["./opendevops"], env=env, stdin=terminal, stdout=terminal, stderr=terminal
            )
        try:
            deadline = time.monotonic() + 10
            output = b""
            step = 0
            start = 0
            entered_chat = False
            while True:
                remaining = deadline - time.monotonic()
                if remaining <= 0 or not select.select([tty], [], [], remaining)[0]:
                    raise TimeoutError(f"CLI stalled after {step} prompts: {output!r}")
                try:
                    chunk = tty.read(4096)
                except OSError as exc:
                    if exc.errno == errno.EIO:  # Linux closes the last slave descriptor.
                        break
                    raise
                if not chunk:
                    break
                output += chunk
                if not entered_chat and b"OpenDevOps | Try" in output:
                    tty.write(b"/help\n/do\nCheck Grafana\nno\nShow CLI version\n/exit\n")
                    entered_chat = True
                if not first_run:
                    if b"OpenDevOps setup" in output or any(p in output for p, _ in PROMPTS):
                        raise AssertionError("Setup repeated on the second launch")
                elif step < len(PROMPTS) and PROMPTS[step][0] in output[start:]:
                    start = len(output)
                    tty.write(PROMPTS[step][1])
                    step += 1

            expected = (b"Describe a read-only investigation", b"Local dialogs:", b"opendevops 3.0.0",
                        b"https://grafana.example (namespace: default", b"Type yes")
            if proc.wait(timeout=2) != 0 or not entered_chat or not all(text in output for text in expected):
                raise AssertionError(f"Unexpected CLI output (exit {proc.returncode}): {output!r}")
            if first_run and step != len(PROMPTS):
                raise AssertionError(f"Missing prompt: {PROMPTS[step][0]!r}")
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait(timeout=2)


with tempfile.TemporaryDirectory() as home:
    launch(home, first_run=True)
    config = Path(home, "opendevops", "config.json")
    if json.loads(config.with_name("tools.json").read_text()) != {"helm": "/bin/false"}:
        raise AssertionError("Expected the explicit Helm override only")
    if json.loads(config.read_text(encoding="utf-8")) != {
        "guided_setup": True, "aws_profile": "team",
        "connections": {"aws": {"account": "team", "location": "us-east-1"},
                        "grafana": {"origin": "https://grafana.example"}},
    }:
        raise AssertionError("Unexpected settings after first launch")
    launch(home, first_run=False)
