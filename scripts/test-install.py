#!/usr/bin/env python3
"""Test a native standalone release and an in-place upgrade from v0.5.0."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import tempfile
import urllib.request


BASE_VERSION = "0.5.0"
BASE_URL = f"https://github.com/sugarisbad/OpenDevOps/releases/download/v{BASE_VERSION}"
# Pinned from the published v0.5.0/SHA256SUMS, independent of the candidate.
BASE_HASHES = {
    "linux-amd64": "e1492a28600246e1e43e7754010ea22eaf3452a9724086a1f3c1b98e868ee098",
    "linux-arm64": "1780e61d48cf96fd6e6a86145db1af4fcea03b8e9ce69f24779015e1290eb6f3",
    "darwin-amd64": "e801e28e63ce89a78d130174b0433ff22350f6a432a8531f89997b07aeece1ef",
    "darwin-arm64": "48440ad6595331fd7879663d889586ff9a87f0d1093a9611f0f87c1b83dccae2",
    "windows-amd64": "e9a06a840d0bcd6b863fb3dda54fa07725006bb391fcebe322b5508b33a810a8",
}
FIXTURE = Path(__file__).resolve().parents[1] / "examples" / "rollout.log"


def native_target():
    machine = platform.machine().lower()
    arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(machine, machine)
    return f"{platform.system().lower()}-{arch}"


def verify(data, expected, label):
    actual = hashlib.sha256(data).hexdigest()
    if actual != expected:
        raise ValueError(f"{label}: expected SHA-256 {expected}, got {actual}")
    print(f"{label}: SHA-256 {actual} verified", flush=True)
    return data


def candidate_binary(dist, name):
    manifest = (dist / "SHA256SUMS").read_text(encoding="utf-8")
    hashes = re.findall(rf"^([0-9a-f]{{64}}) [ *]{re.escape(name)}$", manifest, re.MULTILINE)
    if len(hashes) != 1:
        raise ValueError(f"Expected one SHA256SUMS entry for {name}")
    return verify((dist / name).read_bytes(), hashes[0], name)


def previous_binary(target, name):
    with urllib.request.urlopen(f"{BASE_URL}/{name}", timeout=60) as response:
        if not response.url.startswith("https://"):
            raise ValueError("Expected an HTTPS release download")
        return verify(response.read(), BASE_HASHES[target], f"v{BASE_VERSION}/{name}")


class Installation:
    def __init__(self, home):
        self.home = home
        self.exe = home / "bin" / ("opendevops.exe" if os.name == "nt" else "opendevops")
        self.exe.parent.mkdir(parents=True)
        # Match Go's os.UserConfigDir, including macOS where XDG_CONFIG_HOME is ignored.
        config = home / ("Library/Application Support" if platform.system() == "Darwin" else "config")
        self.settings = config / "opendevops" / "config.json"
        self.audit = self.settings.with_name("changes.jsonl")
        # No inherited credentials, provider CLIs, or interactive setup. Status only
        # reads config.json; neither fixture uses the credential store.
        self.env = {
            "HOME": str(home), "USERPROFILE": str(home), "APPDATA": str(config),
            "LOCALAPPDATA": str(home), "XDG_CONFIG_HOME": str(config),
            "TMP": str(home), "TEMP": str(home), "TMPDIR": str(home),
            "PATH": str(self.exe.parent), "KUBECONFIG": str(home / "unused-kubeconfig"),
            "CI": "true",
        }
        if os.name == "nt":
            self.env["SystemRoot"] = os.environ["SystemRoot"]

    def run(self, *args, exit_code=0):
        result = subprocess.run(
            [self.exe, *args], cwd=self.home, env=self.env, stdin=subprocess.DEVNULL,
            capture_output=True, encoding="utf-8", timeout=15,
        )
        if result.returncode != exit_code:
            raise AssertionError(
                f"{' '.join(args)}: expected exit {exit_code}, got {result.returncode}: {result.stderr}"
            )
        return result.stdout.strip()

    def install(self, data, version):
        # Stage a fresh file even for upgrades (avoid overwriting a cached executable).
        staged = self.exe.with_suffix(".new")
        staged.write_bytes(data)
        staged.chmod(0o700)
        staged.replace(self.exe)
        actual = self.run("version")
        if actual != f"opendevops {version}":
            raise AssertionError(f"Expected opendevops {version}, got {actual!r}")

    def check_status(self, profile="none", project="none"):
        expected = {
            f"Config: {self.settings}", "OpenAI: not configured",
            f"Saved AWS profile: {profile}", f"Saved Google Cloud project: {project}",
        }
        if profile == "none":
            expected.add("Setup has not been completed.")
        missing = expected.difference(self.run("setup", "--status").splitlines())
        if missing:
            raise AssertionError(f"Missing setup status lines: {sorted(missing)}")


def check_commands(cli):
    chat = subprocess.run(
        [cli.exe, "chat", "--provider", "offline", "--snapshots", FIXTURE.parent / "rollout",
         "--namespace", "staging"], input="Check the rollout\nyes\n/exit\n",
        cwd=cli.home, env=cli.env, capture_output=True, encoding="utf-8", timeout=15,
    )
    if chat.returncode or "revision 12 (failed)" not in chat.stdout or "Type yes" not in chat.stderr:
        raise AssertionError(f"Chat did not complete the confirmed investigation: {chat.stderr}")
    shutil.copyfile(FIXTURE, cli.home / FIXTURE.name)
    args = ("diagnose", "--file", FIXTURE.name, "--json")
    report = json.loads(cli.run(*args))
    findings = sorted((f["id"], f["line"]) for f in report["findings"])
    if report["command"] != "diagnose" or findings != [("HELM001", 4), ("POD002", 2)]:
        raise AssertionError(f"Unexpected rollout diagnostics: {report}")
    if json.loads(cli.run(*args, "--fail-on-finding", exit_code=1)) != report:
        raise AssertionError("Gating changed the diagnostic report")

    preview = json.loads(cli.run(
        "change", "scale", "--context", "lab", "--namespace", "staging", "--name", "checkout",
        "--from", "2", "--to", "3", "--dry-run", "--json",
    ))
    expected = {
        "command": "change", "operation": "scale-deployment", "status": "preview",
        "from": 2, "to": 3,
    }
    target = {"context": "lab", "namespace": "staging", "name": "checkout"}
    if not expected.items() <= preview.items() or not target.items() <= preview["target"].items():
        raise AssertionError(f"Unexpected scale dry run: {preview}")


def check_upgrade(cli, previous, candidate, version):
    cli.install(previous, BASE_VERSION)
    cli.settings.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    preferences = {"aws_profile": "test-team", "gcp_project": "install-test"}
    event = {
        "time": "2026-01-01T00:00:00Z", "plan_id": "a" * 64, "operation": "scale-deployment",
        "stage": "declined", "from": 2, "to": 3,
    }
    saved = {
        cli.settings: (json.dumps(preferences) + "\n").encode(),
        cli.audit: (json.dumps(event) + "\n").encode(),
    }
    for path, data in saved.items():
        path.write_bytes(data)
        path.chmod(0o600)
    cli.check_status("test-team", "install-test")
    cli.install(candidate, version)
    cli.check_status("test-team", "install-test")
    check_commands(cli)
    for path, data in saved.items():
        if path.read_bytes() != data:
            raise AssertionError(f"Upgrade or offline commands changed {path.name}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dist", type=Path, required=True)
    parser.add_argument("--target", choices=BASE_HASHES, required=True)
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    native = native_target()
    if native != args.target:
        parser.error(f"Expected {args.target}, running on {native}")
    if args.version == BASE_VERSION:
        parser.error("Candidate and previous release must differ")

    name = f"opendevops-{native}" + (".exe" if os.name == "nt" else "")
    candidate = candidate_binary(args.dist, name)
    with tempfile.TemporaryDirectory(prefix="opendevops-install-") as directory:
        root = Path(directory).resolve()
        clean = Installation(root / "clean")
        clean.install(candidate, args.version)
        clean.check_status()
        if clean.settings.exists() or clean.audit.exists():
            raise AssertionError("Clean install unexpectedly created settings or audit data")
        previous = previous_binary(native, name)
        check_upgrade(Installation(root / "upgrade"), previous, candidate, args.version)

    evidence = (
        f"PASS {native}: clean v{args.version} and v{BASE_VERSION} -> v{args.version} "
        "upgrade (both SHA-256 verified); preferences and audit preserved; "
        "rollout POD002 + HELM001 (exit 0, gated 1); scale dry run 2 -> 3 (preview)."
    )
    print(evidence)
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a", encoding="utf-8") as output:
            print(f"- {evidence}", file=output)


if __name__ == "__main__":
    main()
