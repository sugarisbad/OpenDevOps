"""Run only inside the dedicated networkless Linux CI fixture."""
import hashlib
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import zipfile

ROOT = Path("/lab")
PROVIDERS = {
    "terraform": ("registry.terraform.io/hashicorp/random",
                  "7b8434212eef0f8c83f5a90c6d76feaf850f6502b61b53c329e85b3b281cba34"),
    "tofu": ("registry.opentofu.org/hashicorp/random",
             "9b0ac4c1d8e36a86b59ced94fa517ae9b015b1d044b3455465cc6f0eab70915d"),
}
TOOLS = {
    "terraform": "1eaed12ca41fcfe094da3d76a7e9aa0639ad3409c43be0103ee9f5a1ff4b7437",
    "tofu": "15b7bed76420b50da3e121769c43341df8cd57d751ca14e6dbe9c850124c6dac",
}


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def archive(name, expected):
    data = (ROOT / name).read_bytes()
    if sha(data) != expected:
        raise ValueError("untrusted archive")
    return data


def exercise(tool, checksum, work):
    exe = work / tool
    import io
    with zipfile.ZipFile(io.BytesIO(archive(tool + ".zip", checksum))) as package:
        exe.write_bytes(package.read(tool))
    exe.chmod(0o500)
    provider, provider_sha = PROVIDERS[tool]
    mirror = work / "mirror"
    registry = mirror / provider
    registry.mkdir(parents=True)
    (registry / "terraform-provider-random_3.7.2_linux_amd64.zip").write_bytes(archive(tool + "-provider.zip", provider_sha))
    config = work / "tools.rc"
    config.write_text('provider_installation {\n filesystem_mirror {\n path = "' + str(mirror) + '"\n }\n}\n')
    env = {"HOME": str(work), "TF_CLI_CONFIG_FILE": str(config), "CHECKPOINT_DISABLE": "1",
           "TF_IN_AUTOMATION": "1", "PATH": "/usr/bin:/bin"}
    (work / "main.tf").write_text('''terraform {
  backend "local" {
    path = "sandbox.tfstate"
  }
  required_providers {
    random = {
      source  = "PROVIDER_ADDRESS"
      version = "= 3.7.2"
    }
  }
}
resource "random_id" "sandbox" {
  byte_length = 4
}
'''.replace('PROVIDER_ADDRESS', provider))
    state = work / "sandbox.tfstate"
    initial = dict(version=4, terraform_version="1.0.0", serial=7,
                   lineage="11111111-2222-4333-8444-555555555555", outputs={}, resources=[])
    state.write_text(json.dumps(initial))
    original = state.read_bytes()
    lock = work / ".terraform.lock.hcl"
    def lockfile(value):
        return f'provider "{provider}" {{\n version = "3.7.2"\n constraints = "3.7.2"\n hashes = ["zh:{value}"]\n}}\n'

    def run(*args, fail=False):
        result = subprocess.run([exe, *args], cwd=work, env=env, capture_output=True, timeout=45)
        if fail:
            assert result.returncode and b"checksum" in (result.stdout + result.stderr).lower()
        elif result.returncode:
            # Generated config and synthetic provider only. No user data.
            raise RuntimeError(result.stderr.decode(errors="replace")[:1200])
        return result.stdout

    init = ("init", "-input=false", "-no-color", "-lockfile=readonly")
    lock.write_text(lockfile("0"*64))
    run(*init, fail=True)
    lock.write_text(lockfile(provider_sha))
    # The verified zip authenticates installation. Validation subsequently
    # hashes the unpacked directory and needs the engine-generated h1 entry.
    run("init", "-input=false", "-no-color")
    approved_lock = lock.read_bytes()
    assert b"h1:" in approved_lock and provider_sha.encode() in approved_lock
    run(*init)
    run("validate", "-no-color")
    run("plan", "-input=false", "-refresh=false", "-no-color", "-out=review.bin")
    assert state.read_bytes() == original and lock.read_bytes() == approved_lock
    with zipfile.ZipFile(work / "review.bin") as plan:
        # The plan state carries the backend lineage and serial. The
        # pre-refresh copy can have zeroed identity for an empty backend.
        previous = json.loads(plan.read("tfstate"))
    assert previous["lineage"] == initial["lineage"] and previous["serial"] == initial["serial"]
    raw = run("show", "-json", "review.bin")
    assert [c["change"]["actions"] for c in json.loads(raw)["resource_changes"]] == [["create"]]

    def fingerprint():
        return subprocess.check_output([ROOT / "od", "tasks", "fingerprint", "--project", "demo",
                                        "--target", "sandbox", "--state-sha256", sha(state.read_bytes())],
                                       input=raw, cwd=work, env=env, timeout=10)
    approved = fingerprint()
    for change in ({"serial": 8}, {"lineage": "22222222-2222-4333-8444-555555555555"}):
        state.write_text(json.dumps(initial | change))
        assert fingerprint() != approved
    state.write_bytes(original)
    assert fingerprint() == approved
    print("VERSION",tool,json.loads(run("version","-json"))["terraform_version"])
    print("PASS", tool, "bad lock refused, verified mirror, saved plan, serial and lineage changes invalidate fingerprint")


    if os.environ.get("OD_LOCAL_LAB") == "disposable-only":
        from test_local_iac import exercise_local
        exercise_local(ROOT / "od", tool, work, run, approved_lock, provider)


if __name__ == "__main__":
    if not __debug__ or os.getuid() == 0:
        raise SystemExit("require assertions and non-root execution")
    assert {name for _, name in socket.if_nameindex()} == {"lo"}
    for name, checksum in TOOLS.items():
        with tempfile.TemporaryDirectory() as folder:
            exercise(name, checksum, Path(folder))
