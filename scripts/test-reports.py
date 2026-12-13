#!/usr/bin/env python3
"""Validate real CLI output against the published Draft 2020-12 schema."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

from jsonschema import Draft202012Validator
from fix_fixture import fix_fixture


ROOT = Path(__file__).resolve().parents[1]
RULES = set("""
    ANS001 ANS002 CI001 CI002 CI003 CI004 CTR001 CTR002 GITOPS001 HELM001 HELM002
    IAC001 IMG001 K8S001 K8S002 POD001 POD002 POD003 POD004 OBS001 OBS002 OBS003 CLOUD001 CLOUD002
    LNX001 LNX002 LNX003
""".split())


def fixture(case):
    adapter = case.get("adapter")
    if not adapter:
        return ["review" if case.get("patch") else "diagnose", "--file", "-"]
    path = "examples/" + case["file"] if "file" in case else "-"
    if adapter == "compare":
        return ["terraform", "--file", path, "--compare", "examples/" + case["compare"]]
    if adapter == "cloud":
        return ["plan", "--cloud-snapshots", path, "--run", "Check " + case["provider"]]
    if adapter == "linux":
        return ["plan", "--linux-snapshots", path, "--run", "Check Linux"]
    if adapter == "telemetry":
        request = "Check Prometheus, Loki and Grafana"
        if case.get("rollout"):
            request += " for the rollout"
        return ["plan", "--snapshots", path, "--namespace", case["namespace"],
                "--until", "2026-01-15T12:15:00Z", "--run", request]
    if adapter in {"argocd", "flux", "helmrelease"}:
        return ["gitops", "--kind", adapter, "--namespace", "staging", "--name", "checkout", "--file", path]
    if adapter in {"ansible", "ci"}:
        return [adapter, "--file", path]
    raise ValueError(f"Unmapped fixture adapter: {adapter}")


def check(executable, sandbox):
    schema = json.loads((ROOT / "docs/schema/report-v1.json").read_text(encoding="utf-8"))
    Draft202012Validator.check_schema(schema)
    validator = Draft202012Validator(schema)
    env = {**os.environ, "HOME": sandbox, "XDG_CONFIG_HOME": sandbox, "APPDATA": sandbox, "CI": "true"}
    env.pop("OPENAI_API_KEY", None)
    commands = set()

    def report(args, code=0, stdin=""):
        # Flags precede the request text in plan; change has a subcommand.
        index = 2 if args[0] == "change" else 1
        result = subprocess.run(
            [executable, *args[:index], "--json", *args[index:]],
            cwd=ROOT, capture_output=True, input=stdin, text=True, timeout=15, env=env,
        )
        if result.returncode != code:
            raise RuntimeError(f"{args}: expected exit {code}, got {result.returncode}: {result.stderr}")
        data = json.loads(result.stdout)
        validator.validate(data)
        if data["command"] != args[0]:
            raise ValueError(f"Wrong command in {args} report")
        commands.add(data["command"])
        return data

    cases = json.loads((ROOT / "evaluations/cases.json").read_text(encoding="utf-8"))
    seen = set()
    for case in cases:
        args = fixture(case)
        args.insert(1, "--fail-on-finding")
        stdin = "yes\n" if args[0] == "plan" else case.get("input", "")
        data = report(args, int(bool(case["want"])), stdin)
        if case.get("adapter") == "linux":
            if [r["kind"] for r in data["linux"]] != ["service", "disk", "pressure"] or "synthetic-private" in json.dumps(data):
                raise ValueError("Missing or unredacted Linux checks")
        if case.get("adapter") == "cloud":
            row, = data["inventory"]
            if row["provider"] != case["provider"] or "synthetic-private" in json.dumps(data):
                raise ValueError("Wrong cloud scope or unredacted inventory")
            if sum(row[k] for k in ("running", "stopped", "transitional", "failed", "unknown")) != row["total"]:
                raise ValueError("Cloud instance counts do not add up")
        if case.get("adapter") == "telemetry":
            if len(data["telemetry"]) != 3 or "synthetic-private" in json.dumps(data):
                raise ValueError("Missing summary or raw telemetry in report")
        actual = [f["id"] for f in data["findings"]]
        if actual != case["want"]:
            raise ValueError(f"{case['name']}: got {actual}, expected {case['want']}")
        seen.update(actual)
    if RULES - seen:
        raise ValueError(f"Missing v1 rule coverage: {sorted(RULES - seen)}")

    args, verify_fix = fix_fixture(sandbox)
    verify_fix(report(args))
    image = "example.org/demo@sha256:"
    delivery = report(["delivery", "--repo", ".", "--base", "main", "--output", str(Path(sandbox) / "bundle"),
                       "--remote", "https://github.com/example/shop.git", "--name", "shop", "--namespace", "staging",
                       "--image", image + "a" * 64, "--port", "8080", "--replicas", "2",
                       "--ci", "github", "--format", "helm", "--gitops", "flux"])
    rollout = report(["rollout", "--kubeconfig", str(Path(sandbox) / "missing-config"),
                      "--context", "lab", "--namespace", "staging", "--name", "shop", "--container", "shop",
                      "--from", image + "a" * 64, "--to", image + "b" * 64])
    observe = report(["observe", "--kubeconfig", str(Path(sandbox) / "missing-config"),
                      "--context", "lab", "--namespace", "staging", "--name", "demo", "--admin-secret", "admin-auth",
                      "--slack-secret", "slack-hook", "--telegram-secret", "bot-auth", "--telegram-chat-id", "-1234"])
    ops = report(["ops", "--kubeconfig", str(Path(sandbox) / "missing-config"),
                  "--context", "lab", "--node", "node-1", "--target-version", "1.34", "--node-hourly-cents", "10",
                  "--expect-workers", "2", "--expect-version", "1.33"])
    if "report" in ops or any(o["kind"] == "Secret" for o in observe["objects"]):
        raise ValueError("Unexpected live data or credential object")
    infra = report(["infra", "--cloud", "gcp", "--account", "example-project", "--region", "us-central1-a",
                    "--name", "lab", "--mode", "k3s", "--workers", "2", "--version", "v1.34.3+k3s1",
                    "--admin-cidr", "203.0.113.8/32", "--node-hourly-cents", "12", "--output", str(Path(sandbox) / "cloud")])
    if "bootstrap.yml" not in infra["files"] or (Path(sandbox) / "cloud").exists():
        raise ValueError("Unexpected K3s project preview")
    for data in (delivery, rollout, observe, ops, infra):
        if data["status"] != "preview" or "plan_id" in data or {"kubeconfig", "repo", "output"} & data["spec"].keys():
            raise ValueError("Unexpected delivery approval or private path")
    platform = report(["platform", "--kubeconfig", str(Path(sandbox) / "private-config"),
                       "--context", "lab", "--namespace", "staging", "--name", "demo",
                       "--image", "example.org/demo@sha256:" + "a" * 64, "--port", "8080", "--replicas", "1",
                       "--database", "postgres", "--db-secret", "db-login", "--storage-gib", "10",
                       "--snapshot-class", "csi", "--host", "demo.example.org", "--ingress-class", "nginx",
                       "--tls-secret", "demo-tls", "--external-dns", "--max-replicas", "3"])
    kinds = [o["kind"] for o in platform["objects"]]
    if (platform["status"] != "preview" or "private-config" in json.dumps(platform)
            or kinds.count("Service") != 2 or kinds[-1] != "VolumeSnapshot" or len(kinds) != 8):
        raise ValueError("Invalid platform preview")
    cluster = ["provision", "--mode", "k3s", "--profile", "lab", "--folder", "b1g0123456789abcdef0",
               "--name", "demo", "--zone", "ru-central1-a", "--workers", "3", "--ha",
               "--admin-cidr", "203.0.113.8/32", "--version", "v1.34.3+k3s1",
               "--public-key", str(Path(sandbox) / "id.pub"), "--identity", str(Path(sandbox) / "id"),
               "--known-hosts", str(Path(sandbox) / "known_hosts")]
    create = report(cluster)
    destroy = report([*cluster, "--destroy"])
    if (create["status"] != "preview" or destroy["status"] != "preview" or not destroy["destroy"]
            or create["steps"][::-1] != destroy["steps"] or len(create["zones"]) != 3
            or any(key in create["spec"] for key in ("public_key", "identity", "known_hosts"))):
        raise ValueError("Invalid HA create or teardown preview")
    report(["terraform", "--file", "examples/terraform.json"])
    report(["opentofu", "--file", "examples/iac/opentofu.json"])
    scale = ["change", "scale", "--context", "lab", "--namespace", "staging",
             "--name", "checkout", "--from", "2", "--to", "3"]
    preview = report(scale)
    for engine in ("terraform", "ansible"):
        if report([*scale, "--engine", engine]) != {**preview, "engine": engine}:
            raise ValueError("Unexpected engine preview")
    report(["checklist", "--version", "v1.2.3", "--file", "examples/deployment.diff"])
    report(["plan", "--context", "dev", "Check Kubernetes"])
    team = ["team", "--allow", "pods,events,releases,disk", "--snapshots", "examples/rollout",
            "--namespace", "staging", "--linux-snapshots", "examples/linux/incident"]
    request = "Check rollout and disk"
    preview = report([*team, request])
    complete = report([*team, "--run", request], stdin="yes\n")
    if preview["assignments"] != complete["assignments"] or complete["status"] != "complete":
        raise ValueError("Team changed scope after confirmation")
    report([*team, "--linux-snapshots", str(Path(sandbox) / "missing"),
            "--run", request], code=2, stdin="yes\n")
    incident = ["incident", "--namespace", "staging", "--deployment", "checkout", "--from", "2",
                "--to", "3", "--allow", "pods,events"]
    report([*incident, "--context", "lab", "Check Kubernetes"])
    replay = report([*incident, "--snapshots", "examples/rollout", "--run", "Check Kubernetes"], stdin="yes\n")
    if replay["status"] != "diagnosed" or replay["desired_delta"] != 1 or "change" in replay:
        raise ValueError("Unexpected incident replay")
    report([*incident, "--snapshots", sandbox, "--run", "Check Kubernetes"], code=2, stdin="yes\n")
    report(["plan", "--snapshots", "examples/rollout", "--namespace", "staging",
            "--run", "Investigate the rollout"], stdin="yes\n")
    report(["plan", "--terraform", "examples/terraform.json", "--ansible", str(Path(sandbox) / "missing"),
            "--run", "Check Terraform and Ansible"], code=2, stdin="yes\n")

    # A permissive or broken command discriminator must not pass acceptance.
    sample = report(["diagnose", "--file", "-"], stdin="OOMKilled\n")
    for invalid in (
        {}, {**sample, "command": "unknown"}, {**sample, "findings": {}},
        {**create, "status": "verified"}, {**destroy, "status": "destroyed"},
        {**replay, "remediate": True}, {**replay, "status": "verified"}, {**replay, "before": {}},
        {**sample, "findings": [{**sample["findings"][0], "line": "1"}]},
    ):
        if validator.is_valid(invalid):
            raise ValueError("Invalid report accepted by the v1 schema")
    print(f"Validated {len(commands)} commands, {len(cases)} fixtures and {len(seen)} rule IDs.")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("Usage: python scripts/test-reports.py PATH_TO_OPENDEVOPS")
    with tempfile.TemporaryDirectory() as directory:
        check(Path(sys.argv[1]).resolve(strict=True), directory)
