#!/usr/bin/env python3
"""Exercise observe and ops only against the integration job's disposable kind cluster."""

import base64
from collections import Counter
from contextlib import contextmanager
from http.client import HTTPConnection, HTTPException
import json
import os
from pathlib import Path
import re
import secrets
import select
import signal
import subprocess
import time
from urllib.parse import urlencode


CONTEXT = "kind-opendevops-observe"
NAMESPACE = "observe-test"
ADMIN_SECRET = "grafana-auth"
PORTS = {"demo-prometheus": 9090, "demo-alertmanager": 9093, "demo-loki": 3100, "demo-grafana": 3000}
DASHBOARD = "opendevops-overview"


class CheckFailed(Exception):
    """Only locally authored diagnostics safe for CI output."""


def test_environment():
    if os.getenv("GITHUB_ACTIONS") != "true" or os.getenv("RUNNER_OS") != "Linux":
        raise CheckFailed("Run only in the observe integration workflow")
    root = Path(os.environ["OBSERVE_TEST_DIR"]).resolve(strict=True)
    config = root / "kubeconfig"
    if (root.parent != Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
            or not re.fullmatch(r"opendevops-observe\.[a-zA-Z0-9]{8}", root.name)
            or os.environ.get("KUBECONFIG") != str(config)
            or not config.is_file() or config.is_symlink()):
        raise CheckFailed("Expected the workflow's private test kubeconfig")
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
        raise CheckFailed(f"Refusing any cluster other than local {CONTEXT}")
    return env


def kube_command(env, *args):
    return ["kubectl", "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT,
            "--namespace", NAMESPACE, *args]


def prepare_images(env):
    """Keep registry downloads out of the readiness and recovery deadlines."""
    preview = json.loads(subprocess.check_output(
        ["./opendevops", "observe", "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT,
         "--namespace", NAMESPACE, "--name", "demo", "--admin-secret", ADMIN_SECRET, "--json"],
        env=env, timeout=15, stderr=subprocess.DEVNULL,
    ))
    images = [container["image"] for obj in preview["objects"] if obj["kind"] == "Deployment"
              for container in obj["spec"]["template"]["spec"]["containers"]]
    allowed = {"docker.io/prom/prometheus", "docker.io/prom/alertmanager",
               "docker.io/grafana/loki", "docker.io/grafana/grafana"}
    if (preview["status"] != "preview" or len(images) != 4
            or {image.partition("@")[0] for image in images} != allowed
            or not all(re.fullmatch(r"[^@]+@sha256:[0-9a-f]{64}", image) for image in images)):
        raise CheckFailed("Expected the four pinned monitoring images")
    for image in images:
        name = image.split("@")[0]
        for attempt in range(1, 4):
            try:
                result = subprocess.run(
                    ["docker", "exec", "opendevops-observe-control-plane",
                     "crictl", "--timeout=90s", "pull", image],
                    env=env, capture_output=True, timeout=100,
                )
                if result.returncode == 0:
                    print(f"Prepared {name}")
                    break
                reason = "pull failed"
                for marker in (b"429", b"toomanyrequests", b"unauthorized", b"not found",
                               b"timeout", b"no such host", b"connection reset", b"503"):
                    if marker in result.stderr.lower():
                        reason = marker.decode()
                        break
            except subprocess.TimeoutExpired:
                reason = "timeout"
            print(f"{name}: {reason} (attempt {attempt}/3)")
            if attempt == 3:
                raise CheckFailed(f"Cannot prepare {name} in the disposable cluster")
            time.sleep(5 * attempt)


def kubectl(env, *args, body=None, timeout=30):
    return subprocess.check_output(
        kube_command(env, *args), env=env, timeout=timeout, stderr=subprocess.DEVNULL,
        input=json.dumps(body).encode() if body is not None else None,
    )


def reason_summary(env):
    # Only count known phases and reasons. Never print messages, logs or API bodies.
    allowed = {
        "Pending", "Running", "Failed", "Succeeded", "Unknown", "ContainerCreating",
        "CrashLoopBackOff", "CreateContainerConfigError", "CreateContainerError",
        "ErrImagePull", "ImagePullBackOff", "InvalidImageName", "OOMKilled", "Error", "Completed",
        "FailedMount", "FailedScheduling", "FailedCreate", "FailedCreatePodSandBox",
        "Unhealthy", "BackOff", "Killing", "Evicted",
    }
    queries = {
        "Pod phases": ("pods", "-o", "jsonpath={.items[*].status.phase}"),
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


@contextmanager
def running(env, args):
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


def read_until(stream, pattern, label, timeout=60):
    # CLI prompts have no trailing newline and can arrive in multiple reads.
    deadline = time.monotonic() + timeout
    data = b""
    while True:
        remaining = deadline - time.monotonic()
        if remaining <= 0 or not select.select([stream], [], [], remaining)[0]:
            raise CheckFailed(f"Timed out waiting for {label}")
        chunk = os.read(stream.fileno(), 4096)
        if not chunk:
            raise CheckFailed(f"Process exited before {label}")
        data += chunk
        if match := re.search(pattern, data):
            return match, data


def run_cli(env, command):
    args = ["./opendevops", command, "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT]
    if command == "observe":
        args.extend(["--namespace", NAMESPACE, "--name", "demo", "--admin-secret", ADMIN_SECRET])
    else:
        args.extend(["--node-hourly-cents", "10"])
    print(f"Running {command}")
    with running(env, [*args, "--run", "--json"]) as proc:
        _, prompt = read_until(proc.stderr, rb"Type yes to continue: \Z", "read consent")
        tokens = [CONTEXT.encode()]
        if command == "observe":
            tokens.extend([NAMESPACE.encode(), ADMIN_SECRET.encode(), b"External notifications are disabled."])
        else:
            tokens.append(b"read-only")
        if not all(token in prompt for token in tokens):
            raise CheckFailed(f"Unexpected {command} target or permissions before consent")
        answer = b"yes\n"
        if command == "observe":
            proc.stdin.write(answer)
            proc.stdin.flush()
            approval, _ = read_until(proc.stderr, rb"Type approve ([0-9a-f]{64}) to continue: \Z", "write approval")
            answer = b"approve " + approval[1] + b"\n"
        out, err = proc.communicate(answer, timeout=420 if command == "observe" else 90)
    if b"Type approve " in err:
        raise CheckFailed(f"Unexpected additional {command} approval")
    if proc.returncode:
        # Report only fixed stages and bounded counts, even when stderr contains raw diagnostics.
        if out:
            failure = json.loads(out)
            status = failure.get("status")
            if status in ("read_failed", "declined", "stale", "state_failed", "write_uncertain", "verify_failed"):
                print(f"{command}: {status}")
            completed = failure.get("completed")
            if type(completed) is int and 0 <= completed <= 9:
                print(f"Completed: {completed}/9")
        raise CheckFailed(f"Unexpected {command} exit {proc.returncode}")
    report = json.loads(out)
    expected = "verified" if command == "observe" else "inspected"
    if report["command"] != command or report["status"] != expected:
        raise CheckFailed(f"Expected {command} status {expected}")
    if command == "observe" and (report["completed"] != 9 or report["plan_id"] != approval[1].decode()):
        raise CheckFailed("Expected nine verified objects for the approved plan")
    if command == "ops" and (report["report"]["nodes"] != 1 or report["report"]["monthly_cost_cents"] != 7300):
        raise CheckFailed("Expected a single-node cost estimate at 10 cents per hour for 730 hours")
    print(f"{command}: {expected}")


def inventory(env):
    items = json.loads(kubectl(env, "get", "deployments,services,configmaps", "-o", "json"))["items"]
    objects = {(item["kind"], item["metadata"]["name"]): item for item in items}
    objects.pop(("ConfigMap", "kube-root-ca.crt"), None)
    expected = {(kind, name) for name in PORTS for kind in ("Service", "Deployment")}
    if objects.keys() != expected | {("ConfigMap", "demo-config")}:
        raise CheckFailed("Expected four Services, four Deployments and demo-config")
    for name, number in PORTS.items():
        service = objects["Service", name]["spec"]
        port, = service["ports"]
        if (service["type"] != "ClusterIP" or service["clusterIP"] in ("", "None")
                or (port["port"], port["targetPort"], port["protocol"]) != (number, number, "TCP")):
            raise CheckFailed(f"Expected {name} ClusterIP on TCP {number}")
        deployment = objects["Deployment", name]
        container, = deployment["spec"]["template"]["spec"]["containers"]
        if (deployment["spec"]["replicas"] != 1 or deployment["status"].get("readyReplicas") != 1
                or deployment["status"].get("availableReplicas") != 1
                or not re.fullmatch(r".+@sha256:[0-9a-f]{64}", container["image"])):
            raise CheckFailed(f"Expected one ready, available digest-pinned replica for {name}")
    return {key: obj["metadata"]["uid"] for key, obj in objects.items()}


@contextmanager
def forward(env, name):
    # Let kubectl allocate a free loopback port. Bound even an orphaned forward.
    args = kube_command(env, "port-forward", "--address=127.0.0.1", "--pod-running-timeout=20s",
                        f"service/{name}", f":{PORTS[name]}")
    print(f"Checking {name} API")
    with running(env, ["timeout", "--kill-after=5s", "120s", *args]) as proc:
        match, _ = read_until(proc.stdout, rb"Forwarding from 127\.0\.0\.1:(\d+) -> \d+\n",
                              f"{name} port-forward", timeout=30)
        yield int(match[1])


def request(port, path, *, auth=None, body=None, expected=200):
    # Direct connection only: do not inherit proxies or follow redirects with credentials.
    conn = HTTPConnection("127.0.0.1", port, timeout=5)
    headers = {"Authorization": auth} if auth else {}
    if body is not None:
        headers["Content-Type"] = "application/json"
        body = json.dumps(body).encode()
    try:
        conn.request("GET" if body is None else "POST", path, body=body, headers=headers)
        response = conn.getresponse()
        data = response.read()
        if response.status != expected:
            raise CheckFailed(f"Expected HTTP {expected}, received HTTP {response.status}")
        if expected == 200:
            return json.loads(data)
    finally:
        conn.close()


def eventually(check, timeout=60):
    deadline = time.monotonic() + timeout
    while True:
        try:
            check()
            return
        except (CheckFailed, HTTPException, OSError):
            if time.monotonic() >= deadline:
                raise
            time.sleep(2)


def check_prometheus(port):
    result = request(port, "/api/v1/query?query=up")
    if result["status"] != "success":
        raise CheckFailed("Prometheus up query failed")
    up = {sample["metric"]["instance"] for sample in result["data"]["result"] if sample["value"][1] == "1"}
    for name, number in PORTS.items():
        if f"{name}:{number}" not in up:
            raise CheckFailed(f"Prometheus did not successfully scrape {name}")


def check_loki(port):
    timestamp = time.time_ns()
    marker = f"observe-test-{timestamp}"
    request(port, "/loki/api/v1/push", expected=204, body={
        "streams": [{"stream": {"job": "observe-test"}, "values": [[str(timestamp), marker]]}],
    })
    query = urlencode({"query": '{job="observe-test"}', "start": timestamp - 1_000_000_000})

    def find_marker():
        result = request(port, "/loki/api/v1/query_range?" + query)
        if result["status"] != "success" or not any(
            line == marker for stream in result["data"]["result"] for _, line in stream["values"]
        ):
            raise CheckFailed("Loki query did not return the newly pushed line")

    eventually(find_marker)


def check_grafana(port, password):
    path = "/api/dashboards/uid/" + DASHBOARD
    request(port, path, expected=401)
    auth = "Basic " + base64.b64encode(f"admin:{password}".encode()).decode()
    dashboard = request(port, path, auth=auth)["dashboard"]
    if dashboard["uid"] != DASHBOARD or not dashboard["panels"]:
        raise CheckFailed("Expected a provisioned Grafana overview dashboard with panels")
    for uid in ("prometheus", "loki"):
        source = request(port, "/api/datasources/uid/" + uid, auth=auth)
        service = "demo-" + uid
        url = f"http://{service}:{PORTS[service]}"
        if source["uid"] != uid or source["type"] != uid or source["url"].rstrip("/") != url:
            raise CheckFailed(f"Expected the provisioned Grafana {uid} datasource")


def service_checks(env, password):
    with forward(env, "demo-prometheus") as port:
        eventually(lambda: check_prometheus(port), timeout=80)
    with forward(env, "demo-alertmanager") as port:
        if not request(port, "/api/v2/status")["versionInfo"]["version"]:
            raise CheckFailed("Expected Alertmanager status")
        # The disposable stack has no notification destinations.
        conn = HTTPConnection("127.0.0.1", port, timeout=5)
        try:
            conn.request("POST", "/api/v2/alerts", json.dumps([{
                "labels": {"namespace": NAMESPACE, "service": "test", "alertname": "Synthetic", "pod": "api-0",
                           "incident": "release", "environment": "lab", "severity": "critical"},
                "annotations": {"summary": "PRIVATE_CANARY"}
            }]), {"Content-Type": "application/json"})
            if conn.getresponse().status != 200:
                raise CheckFailed("Could not seed isolated Alertmanager")
        finally:
            conn.close()

        def read_alerts():
            result = subprocess.run(
                ["./opendevops", "alerts", "--run", "--namespace", NAMESPACE,
                 "--alertmanager", f"http://127.0.0.1:{port}"],
                env=env, input=b"yes\n", capture_output=True, timeout=15)
            if result.returncode or b"PRIVATE_CANARY" in result.stdout + result.stderr:
                raise CheckFailed("Live alert read failed or exposed annotations")
            if not json.loads(result.stdout)["incidents"]:
                raise CheckFailed("No synthetic incident")

        eventually(read_alerts, timeout=30)
    with forward(env, "demo-loki") as port:
        check_loki(port)
    with forward(env, "demo-grafana") as port:
        eventually(lambda: check_grafana(port, password))


def replace_pods(env):
    print("Replacing the four stack pods")

    def stack_pods():
        return json.loads(kubectl(env, "get", "pods", "-l", "app.kubernetes.io/part-of=demo", "-o", "json"))["items"]

    original = stack_pods()
    uids = {pod["metadata"]["uid"] for pod in original}
    if len(uids) != len(PORTS):
        raise CheckFailed("Expected four stack pods before replacement")
    names = [pod["metadata"]["name"] for pod in original]
    kubectl(env, "delete", "pod", *names, "--timeout=90s", timeout=100)

    def recovered():
        ready = {pod["metadata"]["uid"] for pod in stack_pods() if any(
            c["type"] == "Ready" and c["status"] == "True" for c in pod["status"].get("conditions", [])
        )}
        if len(ready) != len(PORTS) or ready & uids:
            raise CheckFailed("Expected four new Ready pods")

    eventually(recovered, timeout=150)


def correlate(env, password):
    # Run after inventory assertions. An additional pinned Prometheus scrapes
    # only its own closed loopback port, producing a real up=0 sample.
    from datetime import datetime, timezone
    config = Path.cwd() / "down.yml"
    config.write_text("""global:
  scrape_interval: 1s
scrape_configs:
  - job_name: synthetic
    static_configs:
      - targets: ['127.0.0.1:1']
        labels: {namespace: observe-test, pod: api-0}
""")
    config.chmod(0o644)
    image = "docker.io/prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c"
    cid = subprocess.check_output([
        "docker", "run", "-d", "-p", "127.0.0.1::9090", "-v",
        f"{config}:/etc/prometheus/prometheus.yml:ro", image
    ], env=env, timeout=120).decode().strip()
    try:
        port = int(subprocess.check_output(["docker", "port", cid, "9090/tcp"],
                                           env=env, timeout=10).decode().strip().split(":")[-1])
        canary = "PRIVATE_CANARY"
        with forward(env, "demo-loki") as loki, forward(env, "demo-grafana") as graf, forward(env, "demo-alertmanager") as am:
            request(loki, "/loki/api/v1/push", expected=204, body={"streams": [{
                "stream": {"namespace": NAMESPACE, "pod": "api-0"},
                "values": [[str(time.time_ns()), "error " + canary]]
            }]})
            auth = "Basic " + base64.b64encode(f"admin:{password}".encode()).decode()
            request(graf, "/api/annotations", auth=auth, body={
                "tags": ["namespace:" + NAMESPACE, "pod:api-0"], "text": canary,
                "time": int(time.time() * 1000)
            })

            def verify():
                end = int(time.time())
                frame = {
                    "namespace": NAMESPACE,
                    "at": datetime.fromtimestamp(end, timezone.utc).isoformat(),
                    "alerts": request(am, "/api/v2/alerts?" + urlencode({"filter": 'alertname="Synthetic"'})),
                    "prometheus": request(port, "/api/v1/query_range?" + urlencode({
                        "query": 'up{namespace="observe-test",pod="api-0"}', "start": end-60, "end": end, "step": 10})),
                    "loki": request(loki, "/loki/api/v1/query_range?" + urlencode({
                        "query": '{namespace="observe-test",pod="api-0"} |= "error"',
                        "start": (end-60)*10**9, "end": end*10**9, "limit": 10})),
                    "grafana": request(graf, "/api/annotations?" + urlencode({
                        "tags": "namespace:" + NAMESPACE, "from": (end-60)*1000, "to": end*1000, "limit": 10}), auth=auth),
                }
                result = subprocess.run(["./opendevops", "alerts"], env=env, timeout=10, capture_output=True,
                                        input=json.dumps([frame]).encode())
                if result.returncode or canary.encode() in result.stdout + result.stderr:
                    raise CheckFailed("Correlation failed or exposed raw data")
                incidents = json.loads(result.stdout)[0]["incidents"]
                if len(incidents) != 1 or incidents[0]["next_check"] != "align_pod_timeline" or incidents[0]["annotations"] != 1 or incidents[0]["correlated_pods"] != 1:
                    raise CheckFailed("Expected one correlated incident with annotation")

                import tempfile
                with tempfile.TemporaryDirectory() as temp:
                    d = Path(temp) / "demo"
                    d.mkdir()
                    scope = dict(environment="lab", workload="test", pod="api-0", incident="release", revision=1)
                    policy = dict(scope, namespace=NAMESPACE, severity="critical", rounds=1, intervalSeconds=10, cooldownSeconds=60)
                    (d/"sre.json").write_text(json.dumps(policy))
                    # Inject the release outcome only. The four API responses above are real.
                    (d/"sre-frame.json").write_text(json.dumps(dict(scope, ready=False, http=502, frame=frame)))
                    cmd = ["./opendevops","alerts","loop","--build-root",temp,"--project","demo"]
                    def check(*extra):
                        output = subprocess.check_output(cmd+list(extra),env=env,timeout=10)
                        if canary.encode() in output:
                            raise CheckFailed("unsafe output")
                        return json.loads(output)
                    observed = check("--run")
                    if observed["state"]!="degraded" or observed["correlated"]!=1 or "proposal" not in observed:
                        raise CheckFailed("wrong SRE correlation")
                    if check("--run")["state"]!="stale" or len(check()["history"])!=2:
                        raise CheckFailed("lost history or replay accepted")

            eventually(verify, timeout=50)
            print("PASS SRE persisted real stack evidence with injected HTTP 502 and refused stale replay")
            print("PASS one incident across four real APIs")
    finally:
        subprocess.run(["docker", "rm", "-f", cid], env=env, check=True, timeout=20)


def fault_checks(env):
    """Real volume exhaustion and loss of a service backend, in the disposable namespace."""
    name = "fault-lab"
    image = "python:3.13-slim-trixie"
    subprocess.run(["docker", "pull", image], env=env, check=True, timeout=120)
    subprocess.run(["./kind", "load", "docker-image", image, "--name", "opendevops-observe"],
                   env=env, check=True, timeout=120)
    labels = {"fixture": name}
    spec = {
        "automountServiceAccountToken": False,
        "securityContext": {"runAsNonRoot": True, "runAsUser": 65532, "fsGroup": 65532,
                            "seccompProfile": {"type": "RuntimeDefault"}},
        "volumes": [{"name": "scratch", "emptyDir": {"medium": "Memory", "sizeLimit": "1Mi"}}],
        "containers": [{
            "name": "web", "image": image, "imagePullPolicy": "Never",
            "securityContext": {"allowPrivilegeEscalation": False, "readOnlyRootFilesystem": True,
                                "capabilities": {"drop": ["ALL"]}},
            "resources": {"limits": {"memory": "128Mi", "cpu": "500m"}},
            "volumeMounts": [{"mountPath": "/scratch", "name": "scratch"}],
            "command": ["python", "-B", "-m", "http.server", "8080", "--directory", "/scratch"],
            "readinessProbe": {"exec": {"command": ["python", "-B", "-c",
                               "from pathlib import Path; Path('/scratch/probe').write_bytes(b'p'*4096)"]},
                               "periodSeconds": 2,
                               "failureThreshold": 1}
        }]
    }
    kubectl(env, "create", "-f", "-", body={"apiVersion": "v1", "kind": "Service", "metadata": {"name": name},
                                            "spec": {"selector": labels, "ports": [{"port": 8080}]}})
    kubectl(env, "create", "-f", "-", body={"apiVersion": "v1", "kind": "Pod",
            "metadata": {"name": name, "labels": labels}, "spec": spec})
    kubectl(env, "wait", "--for=jsonpath={.status.phase}=Running", "pod/" + name, "--timeout=80s", timeout=90)

    ip = json.loads(kubectl(env, "get", "service", name, "-o", "json"))["spec"]["clusterIP"]
    client = "fault-client"
    spec.pop("volumes")
    box = spec["containers"][0]
    box.pop("volumeMounts")
    box.pop("readinessProbe")
    box["command"] = ["python", "-B", "-c", "import time; time.sleep(600)"]
    kubectl(env, "create", "-f", "-", body={"apiVersion": "v1", "kind": "Pod",
            "metadata": {"name": client}, "spec": spec})
    kubectl(env, "wait", "--for=condition=Ready", "pod/" + client, "--timeout=80s", timeout=90)

    def execute(code, target=name):
        return kubectl(env, "exec", target, "--", "python", "-B", "-c", code).strip()

    def confirm(ready, reachable):
        raw = subprocess.run(["./opendevops", "service-check", "--run", "--kubeconfig", env["KUBECONFIG"],
                              "--context", CONTEXT, "--namespace", NAMESPACE, "--service", name,
                              "--pod", name, "--container", "web"], env=env, capture_output=True, timeout=95)
        if raw.returncode:
            raise CheckFailed("Service CLI refused the disposable target")
        after = json.loads(raw.stdout)["after"]
        if after["pod_ready"] != ready or after["endpoint"] != ("ready" if reachable else "no_ready_match"):
            raise CheckFailed("Unexpected pod or EndpointSlice readiness")
        if not reachable and after["observation"] != "target_not_ready":
            raise CheckFailed("Lost target reported ready")
        status = execute(f"""import http.client
try:
    c = http.client.HTTPConnection('{ip}', 8080, timeout=2)
    c.request('GET', '/ok')
    r = c.getresponse()
    print('ok' if r.status == 200 and r.read() == b'ok' else 'bad-response')
except OSError:
    print('offline')""", client)
        if status != (b"ok" if reachable else b"offline"):
            raise CheckFailed(f"HTTP mismatch for pod_ready={ready}, reachable={reachable}")
        print(f"PASS service pod_ready={ready} reachable={reachable}")

    restore = "from pathlib import Path; Path('/scratch/ok').write_text('ok')"
    execute(restore)
    eventually(lambda: confirm(True, True))
    full = execute("""import errno
from pathlib import Path
Path('/scratch/probe').unlink(missing_ok=True)
try:
    Path('/scratch/limited').write_bytes(b'x' * 2097152)
except OSError as e:
    if e.errno == errno.ENOSPC:
        print('ENOSPC')""")
    if full != b"ENOSPC":
        raise CheckFailed("Expected bounded tmpfs exhaustion")
    eventually(lambda: confirm(False, False))
    execute("from pathlib import Path; Path('/scratch/limited').unlink()")
    eventually(lambda: confirm(True, True))
    for selector, reachable in (("absent", False), (name, True)):
        kubectl(env, "patch", "service", name, "--type=merge", "-p",
                json.dumps({"spec": {"selector": {"fixture": selector}}}))
        eventually(lambda: confirm(True, reachable))
    print("PASS bounded ENOSPC, service selector failure and two HTTP recoveries")


def exercise(env):
    kubectl(env, "create", "namespace", NAMESPACE)
    kubectl(env, "label", "namespace", NAMESPACE, "pod-security.kubernetes.io/enforce=restricted")
    # The generated credential only travels over stdin and the loopback Grafana connection.
    password = secrets.token_hex(24)
    kubectl(env, "create", "-f", "-", "-o", "name", body={
        "apiVersion": "v1", "kind": "Secret", "type": "Opaque",
        "metadata": {"name": ADMIN_SECRET, "namespace": NAMESPACE}, "stringData": {"password": password},
    })
    run_cli(env, "observe")
    original = inventory(env)
    service_checks(env, password)
    replace_pods(env)
    run_cli(env, "observe")
    if inventory(env) != original:
        raise CheckFailed("Observe retry replaced a verified resource")
    service_checks(env, password)
    print("Verified service recovery with nine stable resource UIDs")
    correlate(env,password)
    run_cli(env, "ops")
    fault_checks(env)
    log = Path(env["XDG_CONFIG_HOME"]) / "opendevops" / "changes.jsonl"
    events = [json.loads(line) for line in log.read_bytes().splitlines()]
    writes = [event["plan_id"] for event in events if event["stage"] == "write_started"]
    if len(writes) != len(original) or len(set(writes)) != 1:
        raise CheckFailed("Expected only the nine original writes across both observe runs and ops")


def main():
    env = None
    try:
        env = test_environment()
        prepare_images(env)
        exercise(env)
    except Exception as exc:
        if env:
            reason_summary(env)
        # Do not expose subprocess diagnostics, response bodies or secret input.
        detail = str(exc) if isinstance(exc, CheckFailed) else type(exc).__name__
        raise SystemExit(f"Observe integration failed: {detail}") from None


if __name__ == "__main__":
    main()
