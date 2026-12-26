"""Verify offline CLI previews and export public example inputs for the web app."""

import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile


def previews(cli):
    examples = {}
    with tempfile.TemporaryDirectory() as tmp:
        for cloud, account, region in (
            ("aws", "123456789012", "us-east-1"),
            ("gcp", "example-lab-123", "us-central1-a"),
            ("azure", "11111111-2222-3333-4444-555555555555", "eastus"),
            ("selectel", "0123456789abcdef0123456789abcdef", "ru-3"),
            ("vk", "fedcba9876543210fedcba9876543210", "RegionOne"),
            ("yc", "abcdefghij1234567890", "ru-central1-a"),
        ):
            for mode in ("managed", "k3s"):
                version = "1.34" if mode == "managed" else "v1.34.3+k3s1"
                args = ["--mode", mode, "--workers", "2", "--name", "lab-k8s",
                        "--admin-cidr", "203.0.113.10/32", "--version", version, "--json"]
                if cloud == "yc":
                    command = "provision"
                    args += ["--folder", account, "--zone", region, "--profile", "lab"]
                    if mode == "k3s":
                        for flag, name in (("--identity", "lab"), ("--public-key", "lab.pub"),
                                           ("--known-hosts", "known_hosts")):
                            args += [flag, str(Path(tmp) / name)]
                else:
                    command = "infra"
                    args += ["--cloud", cloud, "--account", account, "--region", region,
                             "--node-hourly-cents", "5", "--output", str(Path(tmp) / "lab")]
                    if mode == "managed":
                        args += ["--control-hourly-cents", "10"]
                result = json.loads(subprocess.check_output([str(cli), command, *args], timeout=15))
                if result["status"] != "preview" or result["command"] != command:
                    raise ValueError(f"Unexpected {cloud}/{mode} response")
                spec = result["spec"]
                if cloud == "yc":
                    if not result["steps"] or not result["estimate"] or any(
                        spec.get(k) for k in ("public_key", "identity", "known_hosts")
                    ):
                        raise ValueError("Invalid Yandex Cloud preview")
                    reference = {"steps": result["steps"], "estimate": result["estimate"]}
                else:
                    reference = result["files"]
                    if not reference["main.tf"] or ("bootstrap.yml" in reference) != (mode == "k3s"):
                        raise ValueError(f"Incomplete {cloud}/{mode} bundle")
                digest = hashlib.sha256(json.dumps(reference, sort_keys=True).encode()).hexdigest()
                examples[f"{cloud}/{mode}"] = {"spec": spec, "sha256": digest}
    return examples


if __name__ == "__main__":
    print(json.dumps(previews(Path(sys.argv[1]).resolve()), sort_keys=True))
