#!/usr/bin/env python3
"""Exercise platform writes only in the GitHub Actions job's disposable kind cluster."""

from collections import Counter
import json
import os
from pathlib import Path
import re
import secrets
import select
import signal
import subprocess
import time


CONTEXT = "kind-opendevops-platform"
NAMESPACE = "platform-test"
APP = "httpbin"
DB = APP + "-db"
DB_SECRET = "db-credentials"
# Connect from a separate pod using the same Secret key as the application.
CLIENTS = {
    "postgres": ("PGPASSWORD", ["psql", "-w", "-h", DB, "-U", "app", "-d", "app", "-c", "SELECT 1"]),
    "mysql": ("MYSQL_PWD", ["mysql", "-h", DB, "-u", "app", "-D", "app", "-e", "SELECT 1"]),
    "redis": ("REDISCLI_AUTH", ["redis-cli", "-e", "-h", DB, "ping"]),
}
# go-httpbin 2.26.0, linux/amd64 (numeric nonroot user, TCP 8080).
IMAGE = "docker.io/mccutchen/go-httpbin@sha256:7a433ce3142cab584c4d8fbff7714e31add90648455dacee7a9fd115649bcc6f"
APPROVAL = re.compile(rb"Type approve ([0-9a-f]{64}) to continue: \Z")


def test_environment():
    if os.getenv("GITHUB_ACTIONS") != "true" or os.getenv("RUNNER_OS") != "Linux":
        raise RuntimeError("Run only in the platform integration workflow")
    root = Path(os.environ["PLATFORM_TEST_DIR"]).resolve(strict=True)
    config = root / "kubeconfig"
    if (root.parent != Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
            or not re.fullmatch(r"opendevops-platform\.[a-zA-Z0-9]{8}", root.name)
            or os.environ.get("KUBECONFIG") != str(config)
            or not config.is_file() or config.is_symlink()):
        raise RuntimeError("Expected the workflow's private test kubeconfig")
    os.chdir(root)
    env = {
        "PATH": os.environ["PATH"], "KUBECONFIG": str(config),
        "HOME": str(root), "TMPDIR": str(root), "XDG_CONFIG_HOME": str(root / "config"),
    }
    # Inspect the single file locally before contacting an API server.
    data = json.loads(subprocess.check_output(
        ["kubectl", "--kubeconfig", str(config), "config", "view", "-o", "json"],
        env=env, timeout=10, stderr=subprocess.DEVNULL,
    ))
    context, = data["contexts"]
    cluster, = data["clusters"]
    user, = data["users"]
    if (data["current-context"] != CONTEXT or context["name"] != CONTEXT
            or context["context"]["cluster"] != CONTEXT or cluster["name"] != CONTEXT
            or context["context"]["user"] != CONTEXT or user["name"] != CONTEXT
            or "exec" in user["user"] or "auth-provider" in user["user"]
            or "proxy-url" in cluster["cluster"] or cluster["cluster"].get("insecure-skip-tls-verify")
            or not re.fullmatch(r"https://127\.0\.0\.1:\d+", cluster["cluster"]["server"])):
        raise RuntimeError(f"Refusing any cluster other than local {CONTEXT}")
    return env


def kubectl(env, *args, body=None, timeout=30):
    return subprocess.check_output(
        ["kubectl", "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT,
         "--namespace", NAMESPACE, *args], env=env, timeout=timeout, stderr=subprocess.DEVNULL,
        input=json.dumps(body).encode() if body is not None else None,
    )


def reason_summary(env):
    # Never surface arbitrary event messages, probe output, resource names or logs.
    allowed = {
        "Pending", "Running", "Failed", "Succeeded", "Unknown", "Bound", "Lost",
        "ContainerCreating", "CrashLoopBackOff", "CreateContainerConfigError", "CreateContainerError",
        "ErrImagePull", "ImagePullBackOff", "InvalidImageName", "OOMKilled", "Error", "Completed",
        "FailedMount", "FailedAttachVolume", "FailedScheduling", "FailedCreate", "FailedCreatePodSandBox",
        "FailedBinding", "ProvisioningFailed", "Unhealthy", "BackOff", "Killing", "Evicted",
    }
    queries = {
        "Pod/PVC phases": ("pods,pvc", "-o", "jsonpath={.items[*].status.phase}"),
        "Container reasons": ("pods", "-o", "jsonpath={.items[*].status.containerStatuses[*].state.*.reason}"),
        "Warnings": ("events", "--field-selector=type=Warning", "-o", "jsonpath={.items[*].reason}"),
    }
    for label, args in queries.items():
        try:
            values = kubectl(env, "get", *args, timeout=8).decode(errors="replace").split()
        except (OSError, subprocess.SubprocessError):
            print(f"{label}: unavailable")
            continue
        counts = Counter(value if value in allowed else "Other" for value in values)
        summary = ", ".join(f"{key}={count}" for key, count in sorted(counts.items()))
        print(f"{label}: {summary or 'none'}")


def create_credentials(env, database):
    # Keep generated values out of the command line, job environment and files.
    values = {"password": secrets.token_hex(24)}
    if database in ("postgres", "mysql"):
        values["root-password"] = secrets.token_hex(24)
    kubectl(env, "create", "-f", "-", "-o", "name", body={
        "apiVersion": "v1", "kind": "Secret", "type": "Opaque",
        "metadata": {"name": DB_SECRET, "namespace": NAMESPACE}, "stringData": values,
    })


def read_prompt(stderr, pattern):
    # Neither prompt ends in a newline. A preflight refusal or an already
    # verified retry may close stderr without requesting write approval.
    deadline = time.monotonic() + 60
    output = b""
    while True:
        remaining = deadline - time.monotonic()
        if remaining <= 0 or not select.select([stderr], [], [], remaining)[0]:
            raise TimeoutError("Missing platform prompt")
        chunk = os.read(stderr.fileno(), 4096)
        if not chunk:
            return None, output
        output += chunk
        if match := pattern.search(output):
            return match, output


def planned_objects(name, database):
    app = [("Service", name), ("Deployment", name)]
    if database:
        return [("PersistentVolumeClaim", DB), ("Service", DB), ("StatefulSet", DB), *app]
    return app


def platform(env, case, database=None, name=APP):
    args = [
        "./opendevops", "platform", "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT,
        "--namespace", NAMESPACE, "--name", name, "--image", IMAGE,
        "--port", "8080", "--replicas", "1", "--json",
    ]
    if database:
        args.extend(["--database", database, "--db-secret", DB_SECRET, "--storage-gib", "1"])
    approval = None
    if case == "preview":
        preview = subprocess.run(args, env={**env, "PATH": ""}, stdin=subprocess.DEVNULL,
                                 capture_output=True, timeout=10)
        code, out, err = preview.returncode, preview.stdout, preview.stderr
    else:
        with subprocess.Popen(
            [*args, "--run"], env=env, start_new_session=True,
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        ) as proc:
            try:
                consent, prompt = read_prompt(proc.stderr, re.compile(rb"Type yes to continue: \Z"))
                if not consent or not all(value.encode() in prompt for value in (CONTEXT, NAMESPACE, name, IMAGE)):
                    raise AssertionError("Expected preflight confirmation for the test application")
                proc.stdin.write(b"yes\n")
                proc.stdin.flush()
                approval, review = read_prompt(proc.stderr, APPROVAL)
                answer = None
                if approval:
                    if case == "collision":
                        raise AssertionError("Offered write approval for an unmanaged Service")
                    answer = b"no\n" if case == "decline" else b"approve " + approval[1] + b"\n"
                out, err = proc.communicate(answer, timeout=300 if database and case == "approve" else 150)
                code, err = proc.returncode, review + err
            finally:
                if proc.poll() is None:
                    os.killpg(proc.pid, signal.SIGKILL)
                    proc.wait(timeout=5)

    expected_code = 2 if case in ("decline", "collision") else 0
    if code != expected_code or (case in ("decline", "approve") and not approval):
        raise AssertionError(f"Unexpected {case} exit or approval (exit {code})")
    report = json.loads(out)
    status = report["status"]
    if report["command"] != "platform" or (approval and report["plan_id"] != approval[1].decode()):
        raise AssertionError("Expected a report for the reviewed platform plan")
    expected = {"preview": "preview", "decline": "declined", "collision": "read_failed"}.get(case, "verified")
    planned = planned_objects(name, database)
    if status != expected or report["completed"] != (len(planned) if expected == "verified" else 0):
        raise AssertionError(f"Unexpected {case} status or completed count")
    if case == "collision" and not re.search(rb"ownership|name collision", err):
        raise AssertionError("Expected an ownership refusal")
    if case == "preview":
        actual = [(o["kind"], o["metadata"]["namespace"], o["metadata"]["name"]) for o in report["objects"]]
        if actual != [(kind, NAMESPACE, target) for kind, target in planned]:
            raise AssertionError("Unexpected offline plan")
    print(f"{case}: {status} (exit {code})")


def resources(env):
    items = json.loads(kubectl(env, "get", "deployments,services,statefulsets,pvc", "-o", "json"))["items"]
    return {(item["kind"], item["metadata"]["name"]): item for item in items}


def check_database(env, database, objects, stage):
    claim = objects["PersistentVolumeClaim", DB]
    storage = json.loads(kubectl(env, "get", "storageclass", "standard", "-o", "json"))
    if (storage["provisioner"] != "rancher.io/local-path"
            or storage["metadata"]["annotations"].get("storageclass.kubernetes.io/is-default-class") != "true"
            or claim["spec"].get("storageClassName") != "standard" or not claim["spec"].get("volumeName")
            or claim["status"].get("phase") != "Bound"):
        raise AssertionError("Expected a bound claim on kind's default local-path StorageClass")

    stateful = objects["StatefulSet", DB]
    pod = stateful["spec"]["template"]["spec"]
    container, = pod["containers"]
    variable, command = CLIENTS[database]
    probe = container.get("readinessProbe", {}).get("exec", {}).get("command", [])
    if (container["name"] != database or command[0] not in " ".join(probe)
            or not re.fullmatch(rf"docker\.io/library/{database}@sha256:[0-9a-f]{{64}}", container["image"])
            or not any(v.get("persistentVolumeClaim", {}).get("claimName") == DB for v in pod["volumes"])
            or stateful["status"].get("readyReplicas") != 1
            or stateful["status"].get("availableReplicas") != 1):
        raise AssertionError("Expected a ready, available database with a claim and exec readiness probe")

    # Test DNS, Service routing and app credentials independently of the
    # localhost readiness probe. Reuse the pinned server image's client binary.
    client = f"db-check-{stage}"
    kubectl(env, "create", "-f", "-", "-o", "name", body={
        "apiVersion": "v1", "kind": "Pod", "metadata": {"name": client, "namespace": NAMESPACE},
        "spec": {
            "restartPolicy": "Never", "activeDeadlineSeconds": 60, "automountServiceAccountToken": False,
            "securityContext": {"runAsNonRoot": True, "runAsUser": 999, "runAsGroup": 999,
                                "seccompProfile": {"type": "RuntimeDefault"}},
            "containers": [{
                "name": "client", "image": container["image"], "command": command,
                "securityContext": {"allowPrivilegeEscalation": False, "capabilities": {"drop": ["ALL"]}},
                "env": [{"name": variable, "valueFrom": {
                    "secretKeyRef": {"name": DB_SECRET, "key": "password"},
                }}],
            }],
        },
    })
    kubectl(env, "wait", "--for=jsonpath={.status.phase}=Succeeded", f"pod/{client}", "--timeout=70s", timeout=80)
    print(f"{database}: PVC bound, StatefulSet available, authenticated Service query succeeded")


def healthy(env, database, stage):
    objects = resources(env)
    if objects.keys() != set(planned_objects(APP, database)):
        raise AssertionError("Unexpected platform inventory")
    deployment = objects["Deployment", APP]
    container, = deployment["spec"]["template"]["spec"]["containers"]
    if (deployment["spec"]["replicas"] != 1 or container["image"] != IMAGE
            or deployment["status"].get("readyReplicas") != 1
            or deployment["status"].get("availableReplicas") != 1):
        raise AssertionError("Expected one ready, available replica of the pinned image")
    service = objects["Service", APP]["spec"]
    port, = service["ports"]
    if (service["type"] != "ClusterIP" or service["clusterIP"] in ("", "None")
            or (port["port"], port["targetPort"], port["protocol"]) != (8080, 8080, "TCP")):
        raise AssertionError("Expected a ClusterIP Service on TCP 8080")

    # Endpoint publication can trail Deployment readiness. Exercise an actual
    # HTTP request through the API server's Service proxy without port forwarding.
    path = f"/api/v1/namespaces/{NAMESPACE}/services/{APP}:8080/proxy/uuid"
    deadline = time.monotonic() + 20
    while True:
        try:
            response = json.loads(kubectl(env, "get", "--raw", path))
            break
        except subprocess.CalledProcessError:
            if time.monotonic() >= deadline:
                raise
            time.sleep(1)
    if not response.get("uuid"):
        raise AssertionError("Expected a go-httpbin response through the Service")
    if database:
        check_database(env, database, objects, stage)
    return {key: obj["metadata"]["uid"] for key, obj in objects.items()}


def exercise(env, database):
    kubectl(env, "create", "namespace", NAMESPACE)
    kubectl(env, "label", "namespace", NAMESPACE, "pod-security.kubernetes.io/enforce=restricted")
    if database:
        create_credentials(env, database)
    for case in ("preview", "decline"):
        platform(env, case, database)
        if resources(env):
            raise AssertionError(f"{case} created resources")
    platform(env, "approve", database)
    original = healthy(env, database, "initial")
    platform(env, "retry", database)
    if healthy(env, database, "retry") != original:
        raise AssertionError("Retry replaced a verified resource")
    log = Path(env["XDG_CONFIG_HOME"]) / "opendevops" / "changes.jsonl"
    events = [json.loads(line) for line in log.read_bytes().splitlines()]
    writes = [event["plan_id"] for event in events if event["stage"] == "write_started"]
    if len(writes) != len(original) or len(set(writes)) != 1:
        raise AssertionError("Expected one create per resource under one approval, none on retry")
    print("Verified rollout and HTTP response with stable resource UIDs")

    kubectl(env, "create", "service", "clusterip", "occupied", "--tcp=9090:9090")
    before = resources(env)
    platform(env, "collision", name="occupied")
    after = resources(env)
    if before.keys() != after.keys() or before["Service", "occupied"] != after["Service", "occupied"]:
        raise AssertionError("Collision modified the unmanaged Service or changed the inventory")


def main():
    scenario = os.environ.get("PLATFORM_SCENARIO")
    if scenario != "app" and scenario not in CLIENTS:
        raise RuntimeError("Expected a platform integration matrix scenario")
    env = test_environment()
    try:
        exercise(env, None if scenario == "app" else scenario)
    except Exception as exc:
        reason_summary(env)
        # Only assertion messages authored here are suitable for CI output.
        detail = str(exc) if isinstance(exc, AssertionError) else type(exc).__name__
        raise SystemExit(f"Platform {scenario} failed: {detail}") from None


if __name__ == "__main__":
    main()
