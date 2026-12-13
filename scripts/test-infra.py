"""Verify exported cloud projects against provider schemas, without plan or apply."""

import json
import os
from pathlib import Path
import re
import select
import subprocess
import sys
import tempfile
import time


TARGETS = {
    "aws": ("123456789012", "us-east-1"),
    "gcp": ("example-project", "us-central1-a"),
    "azure": ("00000000-0000-0000-0000-000000000001", "westeurope"),
    "selectel": ("a" * 32, "ru-3"),
    "vk": ("b" * 32, "RegionOne"),
}


def export(args, root, env, path, expected):
    """Approve a single fixture export and compare on-disk bytes before running tooling."""
    with subprocess.Popen([*args, "--run"], cwd=root, env=env, stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE, stderr=subprocess.PIPE) as proc:
        try:
            deadline = time.monotonic() + 30
            prompt = b""
            for pattern, answer in ((rb"Type yes to continue: \Z", b"yes"),
                                    (rb"Type approve ([0-9a-f]{64}) to continue: \Z", b"approve ")):
                while not (match := re.search(pattern, prompt)):
                    remaining = deadline - time.monotonic()
                    if remaining <= 0 or not select.select([proc.stderr], [], [], remaining)[0]:
                        raise TimeoutError("Missing local approval prompt")
                    chunk = os.read(proc.stderr.fileno(), 8192)
                    if not chunk or len(prompt) > 512 * 1024:
                        raise ValueError("Unexpected local project review")
                    prompt += chunk
                if path.exists():
                    raise ValueError("Project created before approval")
                proc.stdin.write(answer + (match[1] if match.groups() else b"") + b"\n")
                proc.stdin.flush()
            out, _ = proc.communicate(timeout=30)
        finally:
            if proc.poll() is None:
                proc.kill()
    report = json.loads(out)
    if (proc.returncode or report["status"] != "exported" or report["plan_id"] != match[1].decode()
            or report["files"] != expected or {p.name for p in path.iterdir()} != set(expected)):
        raise ValueError("Export differed from approved preview")
    for name, content in expected.items():
        if (path / name).read_bytes() != content.encode():
            raise ValueError(f"Incorrect bytes for {name}")


def verify(exe, root):
    cache = root / "providers"
    cache.mkdir()
    env = {k: os.environ[k] for k in ("PATH", "SystemRoot", "TEMP", "TMP", "WINDIR") if k in os.environ}
    env.update(HOME=str(root), APPDATA=str(root), XDG_CONFIG_HOME=str(root), CI="true",
               CHECKPOINT_DISABLE="1", TF_IN_AUTOMATION="1", TF_PLUGIN_CACHE_DIR=str(cache))
    for cloud, (account, region) in TARGETS.items():
        for mode, version in (("managed", "1.34"), ("k3s", "v1.34.3+k3s1")):
            path = root / f"{cloud}-{mode}"
            args = [exe, "infra", "--cloud", cloud, "--account", account, "--region", region,
                    "--mode", mode, "--name", "lab", "--version", version, "--workers", "2",
                    "--admin-cidr", "203.0.113.8/32", "--node-hourly-cents", "10",
                    "--output", path, "--json"]
            names = {"main.tf", ".gitignore"}
            if mode == "k3s":
                names.add("bootstrap.yml")
            if cloud in ("selectel", "vk"):
                names.add("terraform.tfvars.json")
                args.extend(["--availability-zone", "ru-3a" if cloud == "selectel" else "MS1"])
                if mode == "k3s":
                    args.extend(["--node-flavor", "worker-id", "--ubuntu-image", "ubuntu-id"])
                elif cloud == "selectel":
                    args.extend(["--volume-type", "fast.ru-3a"])
                else:
                    args.extend(["--node-flavor", "worker-id", "--master-flavor", "master-id"])
            result = json.loads(subprocess.check_output(args, cwd=root, env=env, timeout=15))
            if result["status"] != "preview" or path.exists() or set(result["files"]) != names:
                raise ValueError(f"Unexpected {cloud} {mode} preview")
            print(f"Checking {cloud} {mode}")
            export(args, root, env, path, result["files"])
            subprocess.run(["terraform", "fmt", "-check"], cwd=path, env=env, timeout=30, check=True)
            subprocess.run(["terraform", "init", "-input=false", "-backend=false", "-no-color"],
                           cwd=path, env=env, timeout=240, check=True, stdout=subprocess.DEVNULL)
            # Selectel checks the presence of provider credentials even during offline validation.
            validation = env.copy()
            if cloud == "selectel":
                validation.update(OS_DOMAIN_NAME="123456", OS_USERNAME="fixture", OS_PASSWORD="fixture")
            subprocess.run(["terraform", "validate", "-no-color"], cwd=path, env=validation, timeout=90, check=True)
            if mode == "k3s":
                subprocess.run(["ansible-playbook", "--syntax-check", "-i", "localhost,", "bootstrap.yml"],
                               cwd=path, env=env, timeout=60, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as temp:
        verify(Path(sys.argv[1]).resolve(strict=True), Path(temp).resolve())
