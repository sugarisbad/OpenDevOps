#!/usr/bin/env python3
"""Exercise change scale only in the disposable Linux scale-integration job."""

import json
import os
from pathlib import Path
import re
import select
import shutil
import signal
import subprocess
import sys
import tempfile
import time


CONTEXT = "kind-opendevops-test"
COMMAND = [
    "./opendevops", "change", "scale", "--context", CONTEXT,
    "--namespace", "staging", "--name", "checkout", "--from", "2", "--to", "3", "--json",
]
PROMPT = re.compile(rb"(?:^|\n)Type approve ([0-9a-f]{64}) to continue: *\Z")
TOOLS = {"terraform": "terraform", "ansible": "ansible-playbook"}


def test_environment():
    root = Path(os.environ["SCALE_TEST_DIR"]).resolve(strict=True)
    config = root / "kubeconfig"
    if (
        root.parent != Path(os.environ["RUNNER_TEMP"]).resolve()
        or not root.name.startswith("opendevops-scale.")
        or os.environ.get("KUBECONFIG") != str(config)
        or not config.is_file() or config.is_symlink()
    ):
        raise RuntimeError("Expected the workflow's private test kubeconfig")
    os.chdir(root)
    env = {
        "PATH": os.environ["PATH"], "KUBECONFIG": str(config),
        "HOME": str(root), "TMPDIR": str(root), "XDG_CONFIG_HOME": str(root / "config"),
    }
    # Inspect the file locally before making any API call. Never merge contexts.
    data = json.loads(subprocess.check_output(
        ["kubectl", "--kubeconfig", str(config), "config", "view", "-o", "json"],
        env=env, timeout=10,
    ))
    if (
        data["current-context"] != CONTEXT
        or [c["name"] for c in data["contexts"]] != [CONTEXT]
        or data["contexts"][0]["context"]["cluster"] != CONTEXT
        or [c["name"] for c in data["clusters"]] != [CONTEXT]
        or not re.fullmatch(r"https://127\.0\.0\.1:\d+", data["clusters"][0]["cluster"]["server"])
    ):
        raise RuntimeError(f"Refusing any cluster other than local {CONTEXT}")
    return env


def kubectl(env, *args):
    return subprocess.check_output(
        ["kubectl", "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT,
         "--namespace", "staging", *args], env=env, timeout=20,
    )


def deployment(env, expected):
    obj = json.loads(kubectl(env, "get", "deployment", "checkout", "-o", "json"))
    if obj["spec"]["replicas"] != expected:
        raise AssertionError(f"Expected {expected} desired replicas, got {obj['spec']['replicas']}")
    return obj["metadata"]["resourceVersion"]


def read_plan(stderr):
    # The prompt has no terminating newline and can arrive in multiple reads.
    deadline = time.monotonic() + 40
    output = b""
    while True:
        remaining = deadline - time.monotonic()
        if remaining <= 0 or not select.select([stderr], [], [], remaining)[0]:
            raise TimeoutError(f"Missing approval prompt: {output!r}")
        chunk = os.read(stderr.fileno(), 4096)
        if not chunk:
            raise AssertionError(f"CLI exited before approval: {output!r}")
        output += chunk
        match = PROMPT.search(output)
        if match:
            return match.group(1), output


def audit_position(env):
    log = Path(env["XDG_CONFIG_HOME"]) / "opendevops" / "changes.jsonl"
    return log, log.stat().st_size if log.exists() else 0


def check_audit(log, offset, plan, engine, status):
    with log.open("rb") as stream:
        stream.seek(offset)
        data = stream.read().decode()
    events = [json.loads(line) for line in data.splitlines()]
    allowed = {"time", "plan_id", "stage", "operation", "from", "to", "engine"}
    if any(label in data for label in (CONTEXT, "staging", "checkout", str(Path.cwd()), "injected-engine-failure")):
        raise AssertionError("Audit contains a target identifier, private path or raw tool output")
    for event in events:
        if (event.keys() - allowed or event["plan_id"] != plan or event.get("engine", "") != engine
                or event["operation"] != "scale-deployment" or (event["from"], event["to"]) != (2, 3)):
            raise AssertionError("Unexpected audit fields or plan identity")
    stages = ["prepared"]
    if status not in ("declined", "cancelled"):
        stages.append("approved")
        if engine:
            stages.append("engine_started")
    if status in ("verified", "rolled_back"):
        stages.extend(["write_started", "applied"])
    if status == "rolled_back":
        stages.extend(["verify_failed", "rollback_started"])
    stages.append(status)
    if [event["stage"] for event in events] != stages:
        raise AssertionError(f"Expected audit stages {stages}")


def command(engine):
    return [*COMMAND, "--engine", engine] if engine else COMMAND


def change(env, engine, status, before_approval=None):
    exit_code = 0 if status == "verified" else 2
    log, offset = audit_position(env)
    with subprocess.Popen(
        [*command(engine), "--run"], env=env, start_new_session=True,
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    ) as proc:
        try:
            plan, prompt = read_plan(proc.stderr)
            if engine:
                workspaces = list(Path(env["TMPDIR"]).glob("opendevops-scale-*"))
                if len(workspaces) != 1 or workspaces[0].stat().st_mode & 0o077:
                    raise AssertionError("Expected one private engine workspace at review")
            if before_approval:
                before_approval()
            if status == "cancelled":
                proc.send_signal(signal.SIGINT)
            answer = b"no\n" if status == "declined" else b"approve " + plan + b"\n"
            if status == "cancelled":
                proc.wait(timeout=15)
                answer = None
            out, err = proc.communicate(answer, timeout=60)
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait(timeout=5)
    if proc.returncode != exit_code:
        raise AssertionError(f"Expected {status}, got exit {proc.returncode}: {out!r} {err!r}")
    if b"injected-engine-failure" in out + err:
        raise AssertionError("CLI exposed raw engine diagnostics")
    report = json.loads(out)
    if report["status"] != status or report["plan_id"] != plan.decode() or report.get("engine", "") != engine:
        raise AssertionError(f"Expected {status} for reviewed plan: {report}")
    if engine:
        version = os.environ["TERRAFORM_VERSION" if engine == "terraform" else "ANSIBLE_CORE_VERSION"]
        digest = report["input_sha256"]
        if (report["tool_version"] != version or not re.fullmatch(r"[0-9a-f]{64}", digest)
                or version.encode() not in prompt or digest.encode() not in prompt):
            raise AssertionError(f"Expected reviewed {engine} {version} and input digest")
        if workspaces[0].exists():
            raise AssertionError("Engine workspace was not removed")
    check_audit(log, offset, plan.decode(), engine, status)
    print(f"{status} (exit {exit_code})")


def engine_wrapper():
    """Run the pinned tool, tracking apply/play separately from preparation."""
    wrapper = Path(__file__)
    real = wrapper.with_suffix(".real").resolve(strict=True)
    args = sys.argv[1:]
    if wrapper.name == "terraform":
        execute = args[0] == "apply"
    else:
        execute = "--check" not in args and "--version" not in args
    if execute:
        wrapper.with_suffix(".executed").touch()
        if wrapper.with_suffix(".fail").exists():
            args.append("--injected-engine-failure")
    os.execv(real, [str(real), *args])


def engine_checks(env, engine):
    name = TOOLS[engine]
    original = deployment(env, 2)
    with tempfile.TemporaryDirectory(dir=env["TMPDIR"]) as directory:
        wrapper = Path(directory) / name
        wrapper.with_suffix(".real").symlink_to(shutil.which(name, path=env["PATH"]))
        shutil.copyfile(__file__, wrapper)
        wrapper.chmod(0o700)
        wrapped = {**env, "PATH": f"{directory}:{env['PATH']}"}
        executed = wrapper.with_suffix(".executed")

        def drift():
            # Only the executable digest changes, not its path or version.
            with wrapper.open("a") as script:
                script.write("\n# changed after review\n")

        def alter_workspace():
            workspace, = Path(env["TMPDIR"]).glob("opendevops-scale-*")
            name = "scale.tfplan" if engine == "terraform" else "scale-vars.json"
            with (workspace / name).open("ab") as stream:
                stream.write(b"\n")

        change(wrapped, engine, "declined")
        change(wrapped, engine, "cancelled")
        change(wrapped, engine, "stale", alter_workspace)
        change(wrapped, engine, "stale", drift)
        if executed.exists() or deployment(env, 2) != original:
            raise AssertionError("Decline or executable drift allowed execution or a write")

        # A separate marker keeps the executable stable for the failure case.
        wrapper.with_suffix(".fail").touch()
        change(wrapped, engine, "engine_failed")
        if not executed.exists() or deployment(env, 2) != original:
            raise AssertionError("Expected real engine execution to fail before any write")


def kubectl_wrapper():
    """Forward real scale calls, failing just the first GET after a successful PATCH."""
    args = sys.argv[1:]
    if args == ["version", "--client", "-o", "json"]:
        real = os.environ["REAL_KUBECTL"]
        os.execv(real, [real, *args])
    if f"--context={CONTEXT}" not in args or "--subresource=scale" not in args:
        sys.exit("Expected an explicit test context and scale subresource")
    trace = Path(__file__).with_suffix(".json")
    calls = json.loads(trace.read_text()) if trace.exists() else []
    verbs = [call["verb"] for call in calls]
    if args[0] == "get" and "patch" in verbs and "failed-get" not in verbs:
        calls.append({"verb": "failed-get"})
        trace.write_text(json.dumps(calls))
        sys.exit("Injected verification read failure")

    # Test the documented minimal Role for both forward and reverse patches.
    result = subprocess.run([os.environ["REAL_KUBECTL"], *args, "--as=scale-tester"], capture_output=True, timeout=20)
    if result.returncode:
        # Keep test-cluster diagnostics available outside the CLI's intentionally
        # redacted errors. Only this disposable cluster uses the wrapper.
        trace.with_suffix(".error").write_bytes(result.stderr[:1500])
        sys.exit(result.returncode)
    scale = json.loads(result.stdout)
    calls.append({
        "verb": args[0], "version": scale["metadata"]["resourceVersion"], "uid": scale["metadata"]["uid"],
        "replicas": scale["spec"]["replicas"],
        "patch": json.loads(args[args.index("-p") + 1]) if args[0] == "patch" else None,
    })
    trace.write_text(json.dumps(calls))
    sys.stdout.buffer.write(result.stdout)


def check_patch(before, after, replicas):
    expected = [
        {"op": "test", "path": "/metadata/uid", "value": before["uid"]},
        {"op": "test", "path": "/metadata/resourceVersion", "value": before["version"]},
        {"op": "test", "path": "/spec/replicas", "value": before["replicas"]},
        {"op": "replace", "path": "/spec/replicas", "value": replicas},
    ]
    if after["patch"] != expected or after["replicas"] != replicas or after["uid"] != before["uid"]:
        raise AssertionError("Expected an exact conditional scale patch")


def rollback(env, engine):
    wrapper = Path.cwd() / f"shim-{engine or 'native'}" / "kubectl"
    wrapper.parent.mkdir()
    shutil.copyfile(__file__, wrapper)
    wrapper.chmod(0o700)
    try:
        change({
            **env, "REAL_KUBECTL": shutil.which("kubectl"),
            "PATH": f"{wrapper.parent}:{env['PATH']}",
        }, engine, "rolled_back")
    except Exception:
        for suffix in (".error", ".json"):
            path = wrapper.with_suffix(suffix)
            if path.exists():
                print("Test cluster diagnostics:", path.read_text())
        raise
    calls = json.loads(wrapper.with_suffix(".json").read_text())
    if [c["verb"] for c in calls] != ["get", "get", "patch", "failed-get", "patch", "get"]:
        raise AssertionError(f"Unexpected rollback sequence: {calls}")
    reviewed, current, applied, _, restored, verified = calls
    check_patch(reviewed, applied, 3)
    check_patch(applied, restored, 2)
    if reviewed != current or reviewed["replicas"] != 2 or verified["replicas"] != 2:
        raise AssertionError(f"Expected rollback guarded by the post-write version: {calls}")
    deployment(env, 2)


def exercise(env, engine):
    print(f"Testing {engine or 'native'} scale")
    original = deployment(env, 2)
    audit = audit_position(env)
    preview = json.loads(subprocess.check_output(
        command(engine), env={**env, "PATH": ""}, stdin=subprocess.DEVNULL, timeout=10,
    ))
    if (preview["status"] != "preview" or preview.get("engine", "") != engine
            or deployment(env, 2) != original or audit_position(env) != audit):
        raise AssertionError("Expected an offline preview without a Deployment change or audit event")
    print("preview (exit 0)")

    annotated = None

    def invalidate():
        nonlocal annotated
        kubectl(env, "annotate", "deployment", "checkout", f"integration={engine or 'native'}", "--overwrite")
        annotated = deployment(env, 2)

    change(env, engine, "stale", invalidate)
    if annotated == original or deployment(env, 2) != annotated:
        raise AssertionError("Expected only the intervening annotation to change the version")
    if engine:
        engine_checks(env, engine)
    rollback(env, engine)
    change(env, engine, "verified")
    deployment(env, 3)


def main():
    env = test_environment()
    kubectl(env, "create", "namespace", "staging")
    kubectl(env, "create", "deployment", "checkout", "--replicas=2", "--image=registry.k8s.io/pause:3.10")
    kubectl(env, "create", "role", "checkout-scaler", "--verb=get,patch",
            "--resource=deployments.apps/scale", "--resource-name=checkout")
    kubectl(env, "create", "rolebinding", "checkout-scaler", "--role=checkout-scaler", "--user=scale-tester")
    exercise(env, "")
    for engine in TOOLS:
        kubectl(env, "scale", "deployment", "checkout", "--current-replicas=3", "--replicas=2")
        exercise(env, engine)
    print("Verified redacted audit trail and named deployments/scale permissions")


if __name__ == "__main__":
    if Path(sys.argv[0]).name == "kubectl":
        kubectl_wrapper()
    elif Path(sys.argv[0]).name in TOOLS.values():
        engine_wrapper()
    else:
        main()
