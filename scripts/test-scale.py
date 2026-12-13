#!/usr/bin/env python3
"""Exercise scale changes, chat and incidents only in the disposable Linux kind job."""

from contextlib import contextmanager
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
CHAT = [
    "./opendevops", "chat", "--provider", "offline", "--context", CONTEXT,
    "--namespace", "staging", "Scale the deployment to three replicas",
]
INCIDENT = [
    "./opendevops", "incident", "--context", CONTEXT, "--namespace", "staging",
    "--deployment", "checkout", "--from", "2", "--to", "3", "--allow", "pods,events", "--run",
]
COLLECT = re.compile(rb"Type yes to continue: \Z")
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


def read_prompt(stderr, pattern):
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
        match = pattern.search(output)
        if match:
            return match, output


def audit_position(env):
    log = Path(env["XDG_CONFIG_HOME"]) / "opendevops" / "changes.jsonl"
    return log, log.stat().st_size if log.exists() else 0


def check_redaction(data):
    if any(label in data for label in (CONTEXT, "staging", "checkout", str(Path.cwd()), "injected-engine-failure")):
        raise AssertionError("Unexpected target identifier, private path or raw tool output")


def check_audit(log, offset, plan, engine, status, *, before_review=False):
    with log.open("rb") as stream:
        stream.seek(offset)
        data = stream.read().decode()
    events = [json.loads(line) for line in data.splitlines()]
    allowed = {"time", "plan_id", "stage", "operation", "from", "to", "engine"}
    check_redaction(data)
    for event in events:
        if (event.keys() - allowed or event["plan_id"] != plan or event.get("engine", "") != engine
                or event["operation"] != "scale-deployment" or (event["from"], event["to"]) != (2, 3)):
            raise AssertionError("Unexpected audit fields or plan identity")
    stages = [] if before_review else ["prepared"]
    if not before_review and status not in ("declined", "cancelled"):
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


@contextmanager
def cli(env, args):
    with subprocess.Popen(
        args, env=env, start_new_session=True,
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    ) as proc:
        try:
            yield proc
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait(timeout=5)


def change(env, engine, status, before_approval=None):
    exit_code = 0 if status == "verified" else 2
    log, offset = audit_position(env)
    with cli(env, [*command(engine), "--run"]) as proc:
        match, prompt = read_prompt(proc.stderr, PROMPT)
        plan = match.group(1)
        if engine:
            workspaces = list(Path(env["TMPDIR"]).glob("opendevops-scale-*"))
            if len(workspaces) != 1 or workspaces[0].stat().st_mode & 0o077:
                raise AssertionError("Expected one private engine workspace at review")
        if before_approval:
            before_approval()
        answer = b"no\n" if status == "declined" else b"approve " + plan + b"\n"
        if status == "cancelled":
            proc.send_signal(signal.SIGINT)
            proc.wait(timeout=15)
            answer = None
        out, err = proc.communicate(answer, timeout=60)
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


def trace_calls(trace):
    return [json.loads(line) for line in trace.read_bytes().splitlines()]


def record_call(trace, **call):
    # Pod and event reads can run concurrently. Append each record in one write.
    with trace.open("ab", buffering=0) as stream:
        stream.write(json.dumps(call).encode() + b"\n")


def kubectl_wrapper():
    """Forward real calls, injecting faults only at the selected Scale boundary."""
    args = sys.argv[1:]
    real = os.environ["REAL_KUBECTL"]
    if args == ["version", "--client", "-o", "json"]:
        os.execv(real, [real, *args])
    if f"--context={CONTEXT}" not in args or "--namespace=staging" not in args:
        sys.exit("Expected an explicit test context and namespace")
    trace = Path(__file__).with_suffix(".jsonl")
    incident = os.environ.get("INCIDENT_CASE")
    if incident and args[:2] in (["get", "pods"], ["get", "events"]):
        # Use the existing kind fixture identity for collection, never extend the scaler Role.
        record_call(trace, verb=args[1])
        os.execv(real, [real, *args])
    if (args[0] not in ("get", "patch") or args[1:3] != ["deployments.apps", "checkout"]
            or "--subresource=scale" not in args):
        sys.exit("Expected the test Deployment scale subresource")
    if args[0] == "get":
        verbs = [call["verb"] for call in trace_calls(trace)]
        if os.environ.get("FAIL_VERIFICATION") and "patch" in verbs and "failed-get" not in verbs:
            record_call(trace, verb="failed-get")
            sys.exit("Injected verification read failure")
        # Change only the version, either between diagnosis and review or after durable approval.
        annotate = incident == "observation-drift" and "pods" in verbs and "events" in verbs
        if incident == "stale":
            log, size = audit_position(os.environ)
            annotate = size and json.loads(log.read_bytes().splitlines()[-1])["stage"] == "approved"
        if annotate and "annotate" not in verbs:
            annotated = json.loads(subprocess.check_output(
                [real, "--context", CONTEXT, "--namespace", "staging", "annotate", "deployment",
                 "checkout", f"integration={incident}", "--overwrite", "-o", "json"], timeout=20,
            ))
            record_call(trace, verb="annotate", version=annotated["metadata"]["resourceVersion"])

    # Test the documented minimal Role for both forward and reverse patches.
    result = subprocess.run([real, *args, "--as=scale-tester"], capture_output=True, timeout=20)
    if result.returncode:
        # Keep test-cluster diagnostics available outside the CLI's intentionally
        # redacted errors. Only this disposable cluster uses the wrapper.
        trace.with_suffix(".error").write_bytes(result.stderr[:1500])
        sys.exit(result.returncode)
    scale = json.loads(result.stdout)
    record_call(trace, verb=args[0], version=scale["metadata"]["resourceVersion"], uid=scale["metadata"]["uid"],
                replicas=scale["spec"]["replicas"],
                patch=json.loads(args[args.index("-p") + 1]) if args[0] == "patch" else None)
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


@contextmanager
def traced_kubectl(env, name, *, fail_verification=False):
    wrapper = Path.cwd() / f"shim-{name}" / "kubectl"
    wrapper.parent.mkdir()
    shutil.copyfile(__file__, wrapper)
    wrapper.chmod(0o700)
    trace = wrapper.with_suffix(".jsonl")
    trace.touch()
    wrapped = {**env, "REAL_KUBECTL": shutil.which("kubectl", path=env["PATH"])}
    override = name.startswith("chat-")
    if override:
        # Leave the real kubectl first on PATH. Only the saved override can
        # produce the expected trace of reviewed reads and conditional writes.
        subprocess.run(["./opendevops", "setup", "--tool", "kubectl", "--path", wrapper],
                       env=env, check=True, timeout=10)
    else:
        wrapped["PATH"] = f"{wrapper.parent}:{env['PATH']}"
    if fail_verification:
        wrapped["FAIL_VERIFICATION"] = "1"
    try:
        yield wrapped, trace
    except Exception:
        for path in (wrapper.with_suffix(".error"), trace):
            if path.exists():
                print("Test cluster diagnostics:", path.read_text())
        raise
    finally:
        if override:
            subprocess.run(["./opendevops", "setup", "--tool", "kubectl", "--reset"],
                           env=env, check=True, timeout=10)


def check_rollback(calls):
    if [c["verb"] for c in calls] != ["get", "get", "patch", "failed-get", "patch", "get"]:
        raise AssertionError(f"Unexpected rollback sequence: {calls}")
    reviewed, current, applied, _, restored, verified = calls
    check_patch(reviewed, applied, 3)
    check_patch(applied, restored, 2)
    if reviewed != current or reviewed["replicas"] != 2 or verified["replicas"] != 2:
        raise AssertionError(f"Expected rollback guarded by the post-write version: {calls}")


def rollback(env, engine):
    with traced_kubectl(env, engine or "native", fail_verification=True) as (wrapped, trace):
        change(wrapped, engine, "rolled_back")
        check_rollback(trace_calls(trace))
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


def check_verified(calls, version):
    if [c["verb"] for c in calls] != ["get", "get", "patch", "get"]:
        raise AssertionError(f"Unexpected scale sequence: {calls}")
    review, current, applied, verified = calls
    if (review != current or current["replicas"] != 2 or applied["version"] != version
            or verified["version"] != version or verified["replicas"] != 3 or verified["uid"] != review["uid"]):
        raise AssertionError("Expected a recheck, conditional write and live verification")
    check_patch(current, applied, 3)


def chat_scale(env, status):
    original = deployment(env, 2)
    log, offset = audit_position(env)
    with traced_kubectl(env, f"chat-{status}") as (wrapped, trace):
        with cli(wrapped, CHAT) as proc:
            proc.stdin.write(b"checkout\n2\n3\n\n")
            proc.stdin.flush()
            _, preview = read_prompt(proc.stderr, COLLECT)
            if not all(text in preview for text in (b"Offline preview", CONTEXT.encode(), b"staging/checkout", b"2 -> 3")):
                raise AssertionError("Expected the target and replica counts before chat consent")
            if trace_calls(trace) or audit_position(env) != (log, offset):
                raise AssertionError("Chat accessed the cluster or audited a change before consent")
            answer = b"no\n"
            if status != "cancelled":
                proc.stdin.write(b"yes\n")
                proc.stdin.flush()
                match, review = read_prompt(proc.stderr, PROMPT)
                plan = match.group(1)
                reviewed = trace_calls(trace)
                if (len(reviewed) != 1 or reviewed[0]["verb"] != "get"
                        or reviewed[0]["version"] != original or reviewed[0]["replicas"] != 2):
                    raise AssertionError("Expected one live Scale read before chat approval")
                if reviewed[0]["uid"].encode() not in review or f'resourceVersion "{original}"'.encode() not in review:
                    raise AssertionError("Chat approval must identify the live Scale and its version")
                if status == "verified":
                    answer = b"approve " + plan + b"\n"
            out, err = proc.communicate(answer, timeout=60)
        calls = trace_calls(trace)

    exit_code = 0 if status == "verified" else 2
    if proc.returncode != exit_code or b"Type approve " in err:
        raise AssertionError(f"Unexpected chat exit or prompt for {status}: {proc.returncode}, {err!r}")
    final = 3 if status == "verified" else 2
    version = deployment(env, final)
    if status == "cancelled":
        if calls or version != original or audit_position(env) != (log, offset):
            raise AssertionError("Refusing chat live access must leave the cluster and audit untouched")
    else:
        if status.encode() not in out or b"Plan ID: " + plan not in out:
            raise AssertionError("Expected a chat result for the exact reviewed plan")
        check_audit(log, offset, plan.decode(), "", status)
        if status == "verified":
            check_verified(calls, version)
        elif calls != reviewed or version != original:
            raise AssertionError("Declining chat approval allowed additional reads or a write")
    print(f"chat scale {status} (exit {exit_code}, desired replicas {final})")


def check_diagnostics(section, calls):
    results = section["results"]
    if (section["status"] != "complete" or len(results) != 1 or results[0]["role"] != "rollout"
            or results[0]["checks"] != ["pods", "events"] or results[0].get("failed")
            or not isinstance(results[0]["rules"], dict)
            or sorted(c["verb"] for c in calls) != ["events", "pods"]):
        raise AssertionError("Expected successful rollout diagnostics backed by both live reads")


def incident(env, case):
    original = deployment(env, 2)
    log, offset = audit_position(env)
    before_review = case == "observation-drift"
    status = "stale" if before_review else case
    remediate = status != "diagnosed"
    args = [*INCIDENT, "--remediate"] if remediate else INCIDENT
    with traced_kubectl(env, f"incident-{case}", fail_verification=case == "rolled_back") as (wrapped, trace):
        with cli({**wrapped, "INCIDENT_CASE": case}, [*args, "--json", "Check Kubernetes"]) as proc:
            read_prompt(proc.stderr, COLLECT)
            if trace_calls(trace):
                raise AssertionError("Incident collected before consent")
            answer = b"yes\n"
            if remediate and not before_review:
                proc.stdin.write(answer)
                proc.stdin.flush()
                match, _ = read_prompt(proc.stderr, PROMPT)
                plan = match.group(1).decode()
                reviewed = trace_calls(trace)
                if len(reviewed) != 4 or reviewed[0] != reviewed[-1]:
                    raise AssertionError("Expected the diagnosed Scale to be reread before review")
                # A well-formed approval for a different plan must still be rejected.
                token = plan
                if status == "declined":
                    token = ("1" if plan[0] == "0" else "0") + plan[1:]
                answer = f"approve {token}\n".encode()
            out, err = proc.communicate(answer, timeout=60)
        calls = trace_calls(trace)

    exit_code = 0 if status in ("diagnosed", "verified") else 2
    if proc.returncode != exit_code or b"Type approve " in err:
        raise AssertionError(f"Unexpected incident exit or prompt for {status}: {proc.returncode}, {err!r}")
    check_redaction(out.decode())
    report = json.loads(out)
    if (report["command"] != "incident" or report["status"] != status or report["observed"] != 2
            or report["to"] != 3 or report["desired_delta"] != 1):
        raise AssertionError(f"Expected incident {status} with observed drift from 3 to 2")
    initial = calls[0]
    if (initial["verb"] != "get" or initial["version"] != original or initial["replicas"] != 2
            or initial["uid"].encode() in out):
        raise AssertionError("Expected a redacted incident based on the original Scale")
    check_diagnostics(report["before"], calls[1:3])
    if remediate:
        if before_review:
            plan = report["change"]["plan_id"]
            if not re.fullmatch(r"[0-9a-f]{64}", plan):
                raise AssertionError("Expected a valid plan ID for stale diagnosis")
        if report["change"]["status"] != status or report["change"]["plan_id"] != plan:
            raise AssertionError("Expected a result for the exact reviewed change")
        check_audit(log, offset, plan, "", status, before_review=before_review)
    elif "change" in report or audit_position(env) != (log, offset):
        raise AssertionError("Diagnosis alone must not prepare or audit a change")

    repeated = status in ("verified", "rolled_back")
    if repeated:
        check_diagnostics(report["after"], calls[-2:])
        calls = calls[:-2]
    elif "after" in report:
        raise AssertionError("Unexpected second diagnostic report without a confirmed write")

    final = 3 if status == "verified" else 2
    version = deployment(env, final)
    if status == "rolled_back":
        check_rollback(calls[3:])
    elif status == "verified":
        check_verified(calls[3:], version)
    elif status == "stale":
        annotation, recheck = calls[3:] if before_review else calls[4:]
        if (annotation["verb"] != "annotate" or recheck["verb"] != "get" or version == original
                or annotation["version"] != version or recheck["version"] != version):
            raise AssertionError("Expected only the intervening annotation to change the version")
    elif version != original or len(calls) != (4 if remediate else 3):
        raise AssertionError("Diagnosis or rejected approval allowed additional reads or a write")
    phase = ""
    if status == "stale":
        phase = " before review" if before_review else " after approval"
    print(f"incident {status}{phase} (exit {exit_code}, desired replicas {final})")
    return f"| `{status}`{phase} | {exit_code} | {2 if repeated else 1} | {final} |"


def incident_suite(env):
    rows = [
        "### Incident evaluation · disposable kind",
        "",
        "| Checked outcome | Exit | Pods + events passes | Final desired replicas |",
        "| --- | ---: | ---: | ---: |",
    ]
    for case in ("diagnosed", "declined", "observation-drift", "stale", "rolled_back", "verified"):
        rows.append(incident(env, case))
    rows.extend([
        "",
        "Checked redaction, audit stages, rejection of a wrong plan ID, post-approval annotation "
        "drift and conditional rollback on the first failed verification read.",
        "",
        "Deployment controller disabled to isolate version checks. This tests desired replicas "
        "and diagnostic collection only; it does not establish pod readiness or rollout recovery.",
    ])
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a", encoding="utf-8") as output:
            print("\n".join(rows), file=output)


def main():
    env = test_environment()
    kubectl(env, "create", "namespace", "staging")
    # Use only the validated private kubeconfig, via saved settings rather than the environment.
    saved = Path(env["XDG_CONFIG_HOME"]) / "saved"
    prefs = saved / "opendevops" / "config.json"
    prefs.parent.mkdir(parents=True)
    prefs.write_text(json.dumps({"connections": {
        "kubeconfig": env["KUBECONFIG"], "context": CONTEXT, "namespace": "staging",
    }}))
    isolated = {**env, "XDG_CONFIG_HOME": str(saved)}
    del isolated["KUBECONFIG"]
    result = subprocess.run(["./opendevops", "plan", "--saved", "--run", "Check Kubernetes"],
                            input=b"yes\n", env=isolated, check=True, capture_output=True, timeout=75)
    if not all(token in result.stderr for token in (CONTEXT.encode(), b"staging", b"Type yes")):
        raise AssertionError("Saved cluster or namespace missing in preview")
    print("Verified saved kubeconfig, context and namespace with live pods and events")
    kubectl(env, "create", "deployment", "checkout", "--replicas=2", "--image=registry.k8s.io/pause:3.10")
    kubectl(env, "create", "role", "checkout-scaler", "--verb=get,patch",
            "--resource=deployments.apps/scale", "--resource-name=checkout")
    kubectl(env, "create", "rolebinding", "checkout-scaler", "--role=checkout-scaler", "--user=scale-tester")
    exercise(env, "")
    for engine in TOOLS:
        kubectl(env, "scale", "deployment", "checkout", "--current-replicas=3", "--replicas=2")
        exercise(env, engine)
    kubectl(env, "scale", "deployment", "checkout", "--current-replicas=3", "--replicas=2")
    for status in ("cancelled", "declined", "verified"):
        chat_scale(env, status)
    kubectl(env, "scale", "deployment", "checkout", "--current-replicas=3", "--replicas=2")
    incident_suite(env)
    print("Verified redacted audit trail and named deployments/scale permissions")


if __name__ == "__main__":
    if Path(sys.argv[0]).name == "kubectl":
        kubectl_wrapper()
    elif Path(sys.argv[0]).name in TOOLS.values():
        engine_wrapper()
    else:
        main()
