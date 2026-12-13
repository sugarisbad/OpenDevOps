"""Verify exported cloud projects against provider schemas, without plan or apply."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


TARGETS = {
    "aws": ("123456789012", "us-east-1"),
    "gcp": ("example-project", "us-central1-a"),
    "azure": ("00000000-0000-0000-0000-000000000001", "westeurope"),
    "selectel": ("a" * 32, "ru-3"),
    "vk": ("b" * 32, "RegionOne"),
}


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
            result = json.loads(subprocess.check_output(args, cwd=root, env=env, timeout=15))
            names = {"main.tf", ".gitignore"}
            if mode == "k3s":
                names.add("bootstrap.yml")
            if result["status"] != "preview" or path.exists() or set(result["files"]) != names:
                raise ValueError(f"Unexpected {cloud} {mode} preview")
            path.mkdir()
            for name in names:
                (path / name).write_bytes(result["files"][name].encode())
            print(f"Checking {cloud} {mode}")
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
