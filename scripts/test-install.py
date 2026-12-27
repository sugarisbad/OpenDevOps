#!/usr/bin/env python3
"""Test a native standalone release and an in-place upgrade from v2.9.0."""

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
import time
import urllib.request

from fix_fixture import fix_fixture


BASE_VERSION = "2.9.0"
BASE_URL = f"https://github.com/sugarisbad/OpenDevOps/releases/download/v{BASE_VERSION}"
# Pinned from v2.9.0/SHA256SUMS, independent of the candidate.
BASE_HASHES = {
    "linux-amd64": "fba279a439a4dce8e8e375b52d7d67b7a413420e4cd8c6176f39f0018194d87e",
    "linux-arm64": "4449cf6087d212aac518a916966c10ba9ec55cc72266d83047672adeb1c027f9",
    "darwin-amd64": "b303ddeb9273698458552d0c6caba8c8858016c889d4fff2509324c3c19d9ce3",
    "darwin-arm64": "c38f736c776aa4f173cd6a1530217ca9595efad00af4e4cfab089af77bbd5d6d",
    "windows-amd64": "282473cf3e72647c6ec599cd770d243c235bb9f7de5a9a533207b6ba1aa3d13d",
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
        self.sessions = self.settings.with_name("sessions")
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

    def run(self, *args, exit_code=0, input_text="", expected_prompt=None):
        result = subprocess.run(
            [self.exe, *args], cwd=self.home, env=self.env, input=input_text,
            capture_output=True, encoding="utf-8", timeout=15,
        )
        if result.returncode != exit_code:
            raise AssertionError(
                f"{' '.join(args)}: expected exit {exit_code}, got {result.returncode}: {result.stderr}"
            )
        if expected_prompt and expected_prompt not in result.stderr:
            raise AssertionError(f"{' '.join(args)}: missing prompt {expected_prompt!r}")
        return result.stdout.strip()

    def install(self, data, version):
        # Stage a fresh file even for upgrades (avoid overwriting a cached executable).
        staged = self.exe.with_suffix(".new")
        staged.write_bytes(data)
        staged.chmod(0o700)
        # Windows can briefly retain the previous executable's image mapping.
        for attempt in range(6):
            try:
                staged.replace(self.exe)
                break
            except PermissionError:
                if os.name != "nt" or attempt == 5:
                    raise
                time.sleep(0.1 * (attempt + 1))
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


def check_history_upgrade(cli, candidate, version):
    chat = ("chat", "--provider", "offline")
    target = ("--snapshots", str(FIXTURE.parent / "rollout"), "--namespace", "staging")
    request = "Check the rollout"
    output = cli.run(
        *chat, *target, input_text=f"{request}\nyes\n/exit\n", expected_prompt="Type yes",
    )
    if "revision 12 (failed)" not in output:
        raise AssertionError("Chat did not complete the confirmed investigation")
    if cli.sessions.exists():
        raise AssertionError("Default chat unexpectedly created a sessions directory")

    output = cli.run(*chat, "--save", *target, request, input_text="yes\n", expected_prompt="Type yes")
    ids = re.findall(r"Saved session ([0-9a-f]{16})\b", output)
    if len(ids) != 1:
        raise AssertionError("Expected one saved session ID on stdout")
    session_id = ids[0]
    path = cli.sessions / f"{session_id}.json"
    saved = json.dumps(json.loads(path.read_text(encoding="utf-8")))
    forbidden = (
        request.lower(), "request", "checkout", "staging", "pod-123", "resource",
        "path", "/", "\\\\", "pods.json", "events.json", "releases.json",
        "approv", "confirm", "yes",
    )
    if "POD003" not in saved or any(token in saved.lower() for token in forbidden):
        raise AssertionError("Saved session missing POD003 or contains private investigation details")

    cli.install(candidate, version)
    if session_id not in cli.run("sessions", "list"):
        raise AssertionError("Saved session missing from list")
    shown = cli.run("sessions", "show", session_id)
    if session_id not in shown or "POD003" not in shown:
        raise AssertionError("Session details missing ID or POD003")
    resume = (*chat, "--resume", session_id)
    history = cli.run(*resume, "/history")
    if "POD003" not in history or any(token in history.lower() for token in ("checkout", "staging", "[ok]")):
        raise AssertionError("Expected saved findings without target names or executed steps")
    rerun = cli.run(*resume, *target, "/rerun", exit_code=2, expected_prompt="Type yes")
    if "[ok]" in rerun.lower():
        raise AssertionError("Resumed chat ran checks without fresh approval")

    cli.run("sessions", "delete", session_id)
    if path.exists():
        raise AssertionError("Deleted session file still exists")
    cli.run("sessions", "show", session_id, exit_code=2)


def check_provision_previews(cli):
    args = (
        "provision", "--mode", "managed", "--profile", "lab", "--folder", "b1g0123456789abcdef0",
        "--name", "demo", "--zone", "ru-central1-a", "--workers", "2",
        "--admin-cidr", "203.0.113.8/32", "--version", "1.34", "--json",
    )
    create = json.loads(cli.run(*args))
    destroy = json.loads(cli.run(*args, "--destroy"))
    for report, deleting in ((create, False), (destroy, True)):
        if (report["command"] != "provision" or report["status"] != "preview"
                or report["destroy"] is not deleting or report["completed"] != 0
                or "plan_id" in report or "kubeconfig" in report):
            raise AssertionError(f"Unexpected offline provision preview (destroy={deleting})")
    if not create["steps"] or destroy["steps"] != create["steps"][::-1]:
        raise AssertionError("Destroy preview did not reverse the provisioning steps")
    if cli.settings.with_name("stacks").exists():
        raise AssertionError("Offline provision preview created stack state")
    platform = json.loads(cli.run(
        "platform", "--kubeconfig", cli.env["KUBECONFIG"], "--context", "lab",
        "--namespace", "staging", "--name", "demo", "--port", "8080", "--replicas", "1",
        "--image", "example.org/demo@sha256:" + "a" * 64, "--database", "redis",
        "--storage-gib", "5", "--db-secret", "db-login", "--snapshot-class", "csi", "--json",
    ))
    if (platform["status"] != "preview" or platform["completed"] != 0
            or [obj["kind"] for obj in platform["objects"]] != [
                "PersistentVolumeClaim", "Service", "StatefulSet", "Service", "Deployment", "VolumeSnapshot"]
            or cli.settings.with_name("platforms").exists()):
        raise AssertionError("Unexpected offline application or backup preview")
    destination = cli.settings.with_name("bundle")
    image = "example.org/demo@sha256:"
    delivery = json.loads(cli.run(
        "delivery", "--repo", ".", "--output", str(destination), "--base", "main",
        "--remote", "https://github.com/example/shop.git", "--name", "shop", "--namespace", "lab",
        "--ci", "github", "--format", "helm", "--gitops", "flux", "--port", "8080",
        "--replicas", "1", "--image", image + "a" * 64, "--json",
    ))
    rollout = json.loads(cli.run(
        "rollout", "--kubeconfig", cli.env["KUBECONFIG"], "--context", "lab", "--namespace", "lab",
        "--name", "shop", "--container", "shop", "--from", image + "a" * 64, "--to", image + "b" * 64, "--json",
    ))
    if destination.exists() or any(r["status"] != "preview" or "plan_id" in r for r in (delivery, rollout)):
        raise AssertionError("Expected offline delivery and rollout previews")
    scope = ("--kubeconfig", cli.env["KUBECONFIG"], "--context", "lab", "--json")
    observe = json.loads(cli.run("observe", *scope, "--namespace", "lab", "--name", "demo",
                                 "--admin-secret", "grafana-auth"))
    ops = json.loads(cli.run("ops", *scope, "--node-hourly-cents", "10"))
    if (observe["status"] != "preview" or len(observe["objects"]) != 9 or "report" in ops
            or ops["status"] != "preview" or cli.settings.with_name("observability").exists()):
        raise AssertionError("Expected offline monitoring and maintenance previews")
    infra = json.loads(cli.run(
        "infra", "--cloud", "aws", "--account", "123456789012", "--region", "us-east-1",
        "--mode", "managed", "--workers", "2", "--name", "lab", "--version", "1.34",
        "--admin-cidr", "203.0.113.8/32", "--node-hourly-cents", "10", "--output", str(destination), "--json",
    ))
    if destination.exists() or infra["status"] != "preview" or "aws_eks_cluster" not in infra["files"]["main.tf"]:
        raise AssertionError("Expected an offline EKS project preview")
    for request in ("Удали кластер в Selectel", "Destroy an EKS cluster"):
        guidance = cli.run("chat", "--provider", "offline", request)
        if "terraform plan -destroy" not in guidance or "terraform apply" in guidance:
            raise AssertionError("Expected local Terraform teardown guidance")


def check_commands(cli):
    chat = ("chat", "--provider", "offline", "--snapshots", str(FIXTURE.parent / "rollout"),
            "--namespace", "staging")
    dialogue = ("Разбери инцидент\ncheckout\n2\n3\npods,events,releases\nyes\n"
                "Run a team investigation\npods,events\nyes\nShow CLI version\n/exit\n")
    result = cli.run(*chat, input_text=dialogue, expected_prompt="Collect this evidence?")
    if "Incident | diagnosed" not in result or result.count("Team | complete") != 2 or cli.run("version") not in result:
        raise AssertionError("Bilingual workflows lost input or did not complete")
    cli.run(*chat, "Увеличь число реплик до трёх", input_text="yes\n", exit_code=2,
            expected_prompt="changes are disabled")
    incident = ("incident", "--snapshots", str(FIXTURE.parent / "rollout"), "--namespace", "staging",
                "--deployment", "checkout", "--from", "2", "--to", "3", "--until", "2026-01-15T12:15:00Z",
                "--allow", "pods,events,releases,prometheus,loki", "--json")
    request = "Проверь деплой, Prometheus и Loki"
    if json.loads(cli.run(*incident, request))["status"] != "preview":
        raise AssertionError("Incident preview collected data")
    if cli.run(*incident, "--run", "--remediate", request, input_text="yes\n", exit_code=2):
        raise AssertionError("Unexpected remediation with snapshots")
    report = json.loads(cli.run(*incident, "--run", request, input_text="yes\n", expected_prompt="Type yes"))
    if (report["status"] != "diagnosed" or report["observed"] != 2 or report["desired_delta"] != 1
            or report["before"]["coordination"]["correlated_pods"] != 1 or "change" in report
            or any(token in json.dumps(report) for token in ("checkout", "staging", "synthetic-private"))):
        raise AssertionError("Unexpected incident replay result")
    team = ("team", "--allow", "pods,events,releases,prometheus,loki,disk", "--budget", "6",
            "--snapshots", str(FIXTURE.parent / "rollout"), "--namespace", "staging",
            "--until", "2026-01-15T12:15:00Z", "--linux-snapshots", str(FIXTURE.parent / "linux" / "incident"),
            "--run", "--json", "--fail-on-finding", "Check rollout, Prometheus, Loki and disk")
    if cli.run(*team, input_text="no\n", expected_prompt="Type yes", exit_code=2):
        raise AssertionError("Unexpected report on refusal")
    batch = json.loads(cli.run(*team, input_text="yes\n", expected_prompt="Type yes", exit_code=1))
    if [r["role"] for r in batch["results"]] != ["rollout", "telemetry", "linux"]:
        raise AssertionError("Unexpected specialist assignments")
    if batch["coordination"]["correlated_pods"] != 1 or batch["results"][2]["rules"] != {"LNX002": 1}:
        raise AssertionError("Missing team evidence")
    if any(secret in json.dumps(batch) for secret in ("checkout", "staging", "synthetic-private")):
        raise AssertionError("Private snapshot data in aggregate team report")
    host = json.loads(cli.run(
        "plan", "--linux-snapshots", str(FIXTURE.parent / "linux" / "incident"), "--run", "--json",
        "--fail-on-finding", "Check Linux service, disk and pressure",
        input_text="yes\n", expected_prompt="Type yes", exit_code=1,
    ))
    if [r["kind"] for r in host["linux"]] != ["service", "disk", "pressure"] or "synthetic-private" in json.dumps(host):
        raise AssertionError("Unexpected Linux summary or raw device information")
    if [f["id"] for f in host["findings"]] != ["LNX001", "LNX002", "LNX003"]:
        raise AssertionError("Unexpected Linux findings")
    cloud = json.loads(cli.run(
        "plan", "--cloud-snapshots", str(FIXTURE.parent / "cloud"), "--run", "--json",
        "--fail-on-finding", "Check AWS, Google Cloud, Azure, Yandex Cloud, Selectel and VK Cloud",
        input_text="yes\n", expected_prompt="Type yes", exit_code=1,
    ))
    counts = [(r["provider"], r["total"], r["failed"], r["unknown"]) for r in cloud["inventory"]]
    if counts != [("aws", 2, 1, 0), ("gcp", 3, 0, 0), ("azure", 2, 1, 0),
                  ("yandex", 3, 1, 0), ("selectel", 3, 1, 0), ("vk", 3, 0, 1)]:
        raise AssertionError("Unexpected six-provider VM inventory")
    if "synthetic-private" in json.dumps(cloud) or [f["id"] for f in cloud["findings"]] != ["CLOUD001"] * 4 + ["CLOUD002"]:
        raise AssertionError("Raw inventory in report or unexpected cloud findings")
    observed = json.loads(cli.run(
        "plan", "--snapshots", str(FIXTURE.parent / "rollout"), "--namespace", "staging",
        "--until", "2026-01-15T12:15:00Z", "--run", "--json", "Check rollout, Prometheus, Loki and Grafana",
        input_text="yes\n", expected_prompt="Type yes",
    ))
    row, = observed["evidence"]
    if (row["down_targets"], row["error_lines"], row["annotations"]) != (1, 2, 1):
        raise AssertionError("Unexpected deployment and telemetry correlation")
    if "synthetic-private" in json.dumps(observed) or observed["findings"][-1]["id"] != "OBS003":
        raise AssertionError("Raw telemetry in report or missing correlated finding")
    shutil.copyfile(FIXTURE, cli.home / FIXTURE.name)
    args = ("diagnose", "--file", FIXTURE.name, "--json")
    report = json.loads(cli.run(*args))
    findings = sorted((f["id"], f["line"]) for f in report["findings"])
    if report["command"] != "diagnose" or findings != [("HELM001", 4), ("POD002", 2)]:
        raise AssertionError(f"Unexpected rollout diagnostics: {report}")
    if json.loads(cli.run(*args, "--fail-on-finding", exit_code=1)) != report:
        raise AssertionError("Gating changed the diagnostic report")

    scale = (
        "change", "scale", "--context", "lab", "--namespace", "staging", "--name", "checkout",
        "--from", "2", "--to", "3", "--dry-run", "--json",
    )
    preview = json.loads(cli.run(*scale))
    expected = {
        "command": "change", "operation": "scale-deployment", "status": "preview",
        "from": 2, "to": 3,
    }
    target = {"context": "lab", "namespace": "staging", "name": "checkout"}
    if not expected.items() <= preview.items() or not target.items() <= preview["target"].items():
        raise AssertionError(f"Unexpected scale dry run: {preview}")
    for engine in ("terraform", "ansible"):
        if json.loads(cli.run(*scale, "--engine", engine)) != {**preview, "engine": engine}:
            raise AssertionError(f"Unexpected {engine} scale preview")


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
    check_history_upgrade(cli, candidate, version)
    cli.check_status("test-team", "install-test")
    check_provision_previews(cli)
    check_commands(cli)
    cli.install(previous, BASE_VERSION)
    cli.check_status("test-team", "install-test")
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
        check_provision_previews(clean)
        fix_args, verify_fix = fix_fixture(clean.home)
        tool_settings = clean.settings.with_name("tools.json")
        status = clean.run("setup", "--tools")
        if not all(name in status for name in ("kubectl", "helm", "git", "ssh")) or tool_settings.exists():
            raise AssertionError("Expected read-only tool discovery")
        clean.run("setup", "--tool", "git", "--path", "relative/git", exit_code=2)
        git = str(Path(shutil.which("git")).absolute())
        clean.run("setup", "--tool", "git", "--path", git)
        if json.loads(tool_settings.read_text(encoding="utf-8")) != {"git": git}:
            raise AssertionError("Expected only the explicit Git override")
        fix = json.loads(clean.run(*fix_args, "--json"))
        verify_fix(fix)
        if clean.run(*fix_args, "--patch") != fix["diff"].strip():
            raise AssertionError("Patch and JSON reports disagree")
        dialog = "\n".join(fix_args[2::2]) + "\n\nyes\n"
        result = clean.run("chat", "--provider", "offline", "Исправь Dockerfile", input_text=dialog)
        if "OpenDevOps fix | tested" not in result or fix["diff"].strip() not in result:
            raise AssertionError("Chat did not test the same change against the committed Dockerfile")
        verify_fix(fix)
        clean.run("setup", "--tool", "git", "--reset")
        if json.loads(tool_settings.read_text(encoding="utf-8")) != {}:
            raise AssertionError("Git override was not reset")
        if clean.settings.exists() or clean.audit.exists():
            raise AssertionError("Clean install unexpectedly created settings or audit data")
        previous = previous_binary(native, name)
        check_upgrade(Installation(root / "upgrade"), previous, candidate, args.version)

    evidence = (
        f"PASS {native}: clean v{args.version} and v{BASE_VERSION} -> v{args.version} "
        "upgrade and rollback (both SHA-256 verified); preferences and audit preserved; "
        "opt-in chat history saved, resumed with fresh approval required, and deleted; "
        "Prometheus, Loki and Grafana replay correlated with pod evidence; "
        "six cloud inventories replayed with redaction and finding gate; "
        "Linux service, root disk and pressure replay verified; "
        "rollout POD002 + HELM001 (exit 0, gated 1); direct, Terraform and Ansible scale previews; "
        "offline cluster, teardown, application, Redis snapshot, delivery, rollout, monitoring, maintenance and EKS previews plus bilingual Terraform teardown guidance on both installs; "
        "verified tool discovery, explicit Git path and reset; tested a Dockerfile pin without editing the index or working tree; "
        "verified team refusal, three specialist assignments, cross-role correlation, "
        "bilingual incident and team dialogs, a chat Dockerfile fix and snapshot remediation denial."
    )
    print(evidence)
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a", encoding="utf-8") as output:
            print(f"- {evidence}", file=output)


if __name__ == "__main__":
    main()
