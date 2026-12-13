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
import time


CONTEXT = "kind-opendevops-test"
COMMAND = [
    "./opendevops", "change", "scale", "--context", CONTEXT,
    "--namespace", "staging", "--name", "checkout", "--from", "2", "--to", "3", "--json",
]
PROMPT = re.compile(rb"(?:^|\n)Type approve ([0-9a-f]{64}) to continue: *\Z")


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
            return match.group(1)


def change(env, status, exit_code, before_approval=None):
    with subprocess.Popen(
        [*COMMAND, "--run"], env=env, start_new_session=True,
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    ) as proc:
        try:
            plan = read_plan(proc.stderr)
            if before_approval:
                before_approval()
            out, err = proc.communicate(b"approve " + plan + b"\n", timeout=60)
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait(timeout=5)
    if proc.returncode != exit_code:
        raise AssertionError(f"Expected {status}, got exit {proc.returncode}: {out!r} {err!r}")
    report = json.loads(out)
    if report["status"] != status or report["plan_id"] != plan.decode():
        raise AssertionError(f"Expected {status} for approved plan: {report}")
    print(f"{status} (exit {exit_code})")


def kubectl_wrapper():
    """Forward real scale calls, failing just the first GET after a successful PATCH."""
    args = sys.argv[1:]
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
        "verb": args[0], "version": scale["metadata"]["resourceVersion"],
        "replicas": scale["spec"]["replicas"],
        "patch": json.loads(args[args.index("-p") + 1]) if args[0] == "patch" else None,
    })
    trace.write_text(json.dumps(calls))
    sys.stdout.buffer.write(result.stdout)


def rollback(env):
    wrapper = Path.cwd() / "shim" / "kubectl"
    wrapper.parent.mkdir()
    shutil.copyfile(__file__, wrapper)
    wrapper.chmod(0o700)
    try:
        change({
            **env, "REAL_KUBECTL": shutil.which("kubectl"),
            "PATH": f"{wrapper.parent}:{env['PATH']}",
        }, "rolled_back", 2)
    except Exception:
        for suffix in (".error", ".json"):
            path = wrapper.with_suffix(suffix)
            if path.exists():
                print("Test cluster diagnostics:", path.read_text())
        raise
    calls = json.loads(wrapper.with_suffix(".json").read_text())
    if [c["verb"] for c in calls[-4:]] != ["patch", "failed-get", "patch", "get"]:
        raise AssertionError(f"Unexpected rollback sequence: {calls}")
    applied, _, restored, verified = calls[-4:]
    guard = {"op": "test", "path": "/metadata/resourceVersion", "value": applied["version"]}
    counts = [call["replicas"] for call in (applied, restored, verified)]
    if guard not in restored["patch"] or counts != [3, 2, 2]:
        raise AssertionError(f"Expected rollback guarded by the post-write version: {calls}")
    deployment(env, 2)


def main():
    env = test_environment()
    kubectl(env, "create", "namespace", "staging")
    kubectl(env, "create", "deployment", "checkout", "--replicas=2", "--image=registry.k8s.io/pause:3.10")
    kubectl(env, "create", "role", "checkout-scaler", "--verb=get,patch",
            "--resource=deployments.apps/scale", "--resource-name=checkout")
    kubectl(env, "create", "rolebinding", "checkout-scaler", "--role=checkout-scaler", "--user=scale-tester")
    original = deployment(env, 2)
    preview = subprocess.check_output(COMMAND, env={**env, "PATH": ""}, stdin=subprocess.DEVNULL, timeout=10)
    if json.loads(preview)["status"] != "preview" or deployment(env, 2) != original:
        raise AssertionError("Expected an offline preview without any Deployment change")
    print("preview (exit 0)")

    annotated = None

    def invalidate():
        nonlocal annotated
        kubectl(env, "annotate", "deployment", "checkout", "integration=stale")
        annotated = deployment(env, 2)

    change(env, "stale", 2, invalidate)
    if annotated == original or deployment(env, 2) != annotated:
        raise AssertionError("Expected only the intervening annotation to change the version")
    rollback(env)
    change(env, "verified", 0)
    deployment(env, 3)
    log = (Path(env["XDG_CONFIG_HOME"]) / "opendevops" / "changes.jsonl").read_text()
    events = [json.loads(line) for line in log.splitlines()]
    if any(label in log for label in (CONTEXT, "staging", "checkout")):
        raise AssertionError("Audit contains a target identifier")
    final = {event["plan_id"]: event["stage"] for event in events}
    if list(final.values()) != ["stale", "rolled_back", "verified"]:
        raise AssertionError("Missing or incorrect terminal audit events")
    print("Verified redacted audit trail and named deployments/scale permissions")


if __name__ == "__main__":
    if Path(sys.argv[0]).name == "kubectl":
        kubectl_wrapper()
    else:
        main()
