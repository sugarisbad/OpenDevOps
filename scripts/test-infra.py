"""Exercise local exports, provider validation and mocked plans; no real cloud operations."""

import base64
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

PROVIDERS = {"aws": "aws", "gcp": "google", "azure": "azurerm", "selectel": "selectel", "vk": "vkcs"}
MANAGED = {
    "aws": 'aws_eks_node_group.workers.scaling_config[0].desired_size == 2 && aws_eks_cluster.cluster.version == "1.34"',
    "gcp": 'google_container_node_pool.workers.node_count == 2 && google_container_cluster.gke.min_master_version == "1.34.10-gke.100"',
    "azure": 'azurerm_kubernetes_cluster.cluster.default_node_pool[0].node_count == 2 && azurerm_kubernetes_cluster.cluster.kubernetes_version == "1.34"',
    "selectel": 'selectel_mks_nodegroup_v1.workers.nodes_count == 2 && selectel_mks_cluster_v1.cluster.kube_version == "1.34.10" && selectel_mks_cluster_v1.cluster.private_kube_api',
    "vk": 'vkcs_kubernetes_node_group_v2.workers.fixed_scale_node_count == 2 && vkcs_kubernetes_cluster_v2.cluster.version == "v1.34.10"',
}
VMS = {
    "aws": "aws_instance.nodes", "gcp": "google_compute_instance.nodes",
    "azure": "azurerm_linux_virtual_machine.node", "selectel": "openstack_compute_instance_v2.node",
    "vk": "vkcs_compute_instance.node",
}


def mock_plan(path, env, cloud, mode):
    # All providers are mocked, including both sides of Selectel's network boundary.
    # Make the newer minor and the lexicographically larger patch incorrect choices.
    data = {
        "aws_availability_zones": {"names": ["us-east-1a", "us-east-1b"]},
        "aws_partition": {"partition": "aws"},
        "google_container_engine_versions": {"release_channel_latest_version": {"REGULAR": "1.34.10-gke.100"}},
        "selectel_mks_kube_versions_v1": {"versions": ["1.34.9", "1.34.10", "1.35.1"]},
        "vkcs_kubernetes_versions_v2": {"k8s_versions": ["v1.34.9", "v1.34.10", "v1.35.1"]},
        "vkcs_networking_network": {"id": "00000000-0000-4000-8000-000000000003"},
    }
    provider = PROVIDERS[cloud]
    blocks = [f'mock_provider "{provider}" {{']
    for kind, defaults in data.items():
        if kind.startswith(provider + "_"):
            blocks.append(f'  mock_data "{kind}" {{ defaults = {json.dumps(defaults)} }}')
    blocks.append("}")
    if cloud == "selectel":
        blocks.append('mock_provider "openstack" {}')
    condition = MANAGED[cloud]
    if mode == "k3s":
        # Wire-format placeholder; no private key is created or loaded.
        key = base64.b64encode(b"\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20" + bytes(range(32))).decode()
        blocks.append(f'variables {{ ssh_public_key = "ssh-ed25519 {key} fixture" }}')
        condition = f"length({VMS[cloud]}) == 3 && length(output.k3s_nodes) == 3"
    blocks.append(f'''run "topology" {{
  command = plan
  assert {{
    condition = {condition}
    error_message = "Unexpected cluster count or version"
  }}
}}''')
    (path / "fixture.tftest.hcl").write_text("\n".join(blocks) + "\n", encoding="utf-8")
    subprocess.run(["terraform", "test", "-filter=fixture.tftest.hcl", "-no-color"],
                   cwd=path, env=env, timeout=120, check=True)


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
                    args.extend(["--node-flavor", "00000000-0000-4000-8000-000000000001",
                                 "--ubuntu-image", "00000000-0000-4000-8000-000000000004"])
                elif cloud == "selectel":
                    args.extend(["--volume-type", "fast.ru-3a"])
                else:
                    args.extend(["--node-flavor", "00000000-0000-4000-8000-000000000001",
                                 "--master-flavor", "00000000-0000-4000-8000-000000000002"])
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
            mock_plan(path, validation, cloud, mode)
            if mode == "k3s":
                subprocess.run(["ansible-playbook", "--syntax-check", "-i", "localhost,", "bootstrap.yml"],
                               cwd=path, env=env, timeout=60, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as temp:
        verify(Path(sys.argv[1]).resolve(strict=True), Path(temp).resolve())
