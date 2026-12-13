#!/usr/bin/env python3
"""Exercise delivery and rollout only in the GitHub Actions job's disposable kind cluster."""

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


CONTEXT = "kind-opendevops-delivery"
NAMESPACE = "delivery-test"
APP = "shop"
REMOTE = "https://github.com/example/shop.git"
# go-httpbin 2.26.0 (platform fixture) and 2.25.0, linux/amd64, both serving TCP 8080.
IMAGE = "docker.io/mccutchen/go-httpbin@sha256:7a433ce3142cab584c4d8fbff7714e31add90648455dacee7a9fd115649bcc6f"
REPLACEMENT = "docker.io/mccutchen/go-httpbin@sha256:7aa3e3b544ca09a0c14328642fdc273e55744b7bf484baab2a03f27e325c07e3"
UNAVAILABLE = "registry.invalid/shop@sha256:" + "0" * 64
CONSENT = re.compile(rb"Type yes to continue: \Z")
APPROVAL = re.compile(rb"Type approve ([0-9a-f]{64}) to continue: \Z")


def run(env, *args, body=None, timeout=30):
    return subprocess.check_output(args, env=env, input=body, timeout=timeout, stderr=subprocess.DEVNULL)


def test_environment():
    if os.getenv("GITHUB_ACTIONS") != "true" or os.getenv("RUNNER_OS") != "Linux":
        raise RuntimeError("Run only in the delivery integration workflow")
    root = Path(os.environ["DELIVERY_TEST_DIR"]).resolve(strict=True)
    config = root / "kubeconfig"
    if (root.parent != Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
            or not re.fullmatch(r"opendevops-delivery\.[a-zA-Z0-9]{8}", root.name)
            or os.environ.get("KUBECONFIG") != str(config)
            or not config.is_file() or config.is_symlink()):
        raise RuntimeError("Expected the workflow's private test kubeconfig")
    os.chdir(root)
    env = {
        "PATH": os.environ["PATH"], "KUBECONFIG": str(config),
        "HOME": str(root), "TMPDIR": str(root), "XDG_CONFIG_HOME": str(root / "config"),
    }
    # Inspect the single file locally before contacting an API server.
    data = json.loads(run(env, "kubectl", "--kubeconfig", config, "config", "view", "-o", "json", timeout=10))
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
    return run(env, "kubectl", "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT,
               "--namespace", NAMESPACE, *args, body=body, timeout=timeout)


def read_prompt(stderr, pattern):
    # Prompts have no trailing newline and the file review can span many reads.
    deadline = time.monotonic() + 60
    output = b""
    while True:
        remaining = deadline - time.monotonic()
        if remaining <= 0 or not select.select([stderr], [], [], remaining)[0]:
            raise TimeoutError("Missing confirmation prompt")
        chunk = os.read(stderr.fileno(), 4096)
        if not chunk:
            raise AssertionError("CLI exited before requesting confirmation")
        output += chunk
        if match := pattern.search(output):
            return match, output


def approve(env, command, args, expected, review_fields):
    with subprocess.Popen(
        ["./opendevops", command, *args, "--run", "--json"], env=env, start_new_session=True,
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    ) as proc:
        try:
            _, preview = read_prompt(proc.stderr, CONSENT)
            if not all(str(value).encode() in preview for value in args[1::2]):
                raise AssertionError(f"Missing {command} target in read confirmation")
            proc.stdin.write(b"yes\n")
            proc.stdin.flush()
            approval, review = read_prompt(proc.stderr, APPROVAL)
            if not all(value.encode() in review for value in review_fields):
                raise AssertionError(f"Missing {command} evidence before approval")
            # A failed image can consume the full readiness window before recovery.
            out, _ = proc.communicate(b"approve " + approval[1] + b"\n", timeout=300)
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait(timeout=5)

    report = json.loads(out)
    if (proc.returncode != (2 if expected == "rolled_back" else 0)
            or report["command"] != command or report["status"] != expected
            or report["plan_id"] != approval[1].decode()):
        raise AssertionError(f"Expected {command} {expected} for the approved plan (exit {proc.returncode})")
    print(f"{command}: {expected} (exit {proc.returncode})")
    return report


def fixture(env, repo):
    run(env, "git", "init", "--initial-branch=main", "--object-format=sha1", repo)
    (repo / "go.mod").write_text("module example.org/shop\n\ngo 1.26.0\n")
    (repo / "main.go").write_text("""package main

import "net/http"

func main() {
    http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        w.Write([]byte("shop"))
    })
    panic(http.ListenAndServe(":8080", nil))
}
""")
    run(env, "git", "-C", repo, "add", "go.mod", "main.go")
    run(env, "git", "-C", repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
        "commit", "-m", "Synthetic Go service")
    return run(env, "git", "-C", repo, "rev-parse", "main").decode().strip()


def check_gitops(bundle, controller):
    docs = [json.loads(path.read_bytes()) for path in (bundle / "gitops").iterdir()]
    if controller == "argocd":
        app, = docs
        spec = app["spec"]
        source = spec["source"]
        if (app["kind"] != "Application" or "automated" in spec.get("syncPolicy", {})
                or source["repoURL"] != REMOTE or source["targetRevision"] != "main"
                or source["path"] != "deploy" or spec["destination"]["namespace"] != NAMESPACE):
            raise AssertionError("Expected a manual Argo CD Application for deploy/")
    else:
        specs = {doc["kind"]: doc["spec"] for doc in docs}
        repo, release = specs["GitRepository"], specs["HelmRelease"]
        chart = release["chart"]["spec"]
        if (len(docs) != 2 or repo["url"] != REMOTE or repo["ref"]["branch"] != "main"
                or repo["suspend"] is not True or release["suspend"] is not True
                or release["targetNamespace"] != NAMESPACE or chart["chart"] != "./deploy"
                or chart["sourceRef"] != {"kind": "GitRepository", "name": APP}):
            raise AssertionError("Expected a suspended Flux source and release for deploy/")


def export(env, ci, fmt, controller):
    repo, bundle = Path.cwd() / "repo", Path.cwd() / "bundle"
    commit = fixture(env, repo)
    report = approve(env, "delivery", [
        "--repo", repo, "--output", bundle, "--base", "main", "--remote", REMOTE,
        "--name", APP, "--namespace", NAMESPACE, "--image", IMAGE, "--port", "8080",
        "--replicas", "1", "--ci", ci, "--format", fmt, "--gitops", controller,
    ], "exported", [commit, "Dockerfile", IMAGE, str(bundle)])
    if (report["commit"] != commit or report["runtime"] != "go"
            or run(env, "git", "-C", repo, "status", "--porcelain")
            or run(env, "git", "-C", repo, "rev-parse", "HEAD").decode().strip() != commit):
        raise AssertionError("Expected export from the original, clean Go checkout")

    files = {}
    for path in bundle.rglob("*"):
        if path.is_symlink():
            raise AssertionError("Unexpected symlink in the review bundle")
        if path.is_file():
            files[path.relative_to(bundle).as_posix()] = path.read_bytes().decode()
    if ci == "github":
        workflow, trigger = ".github/workflows/delivery.yml", "workflow_dispatch:"
    else:
        workflow, trigger = ".gitlab-ci.yml", "when: manual"
    if files != report["files"] or trigger not in files[workflow]:
        raise AssertionError("Exported files differ from the report or lack manual CI")
    check_gitops(bundle, controller)

    # Only the synthetic sources and reviewed build inputs enter the Docker context.
    for name in ("Dockerfile", ".dockerignore"):
        shutil.copyfile(bundle / name, repo / name)
    run(env, "docker", "build", "--network=none", "--quiet", repo, timeout=240)
    print(f"{ci}: checked bundle, dormant {controller} resources and Docker build")
    return bundle / "deploy"


def deploy(env, fmt, directory):
    print(f"Rendering {fmt} and deploying to kind")
    if fmt == "helm":
        run(env, "./helm", "lint", directory)
        rendered = run(env, "./helm", "template", APP, directory, "--namespace", NAMESPACE)
    else:
        rendered = kubectl(env, "kustomize", directory)
    # Never submit the separate GitOps resources or install a controller.
    kubectl(env, "create", "namespace", NAMESPACE)
    kubectl(env, "label", "namespace", NAMESPACE, "pod-security.kubernetes.io/enforce=restricted")
    names = kubectl(env, "create", "--dry-run=client", "-f", "-", "-o", "name", body=rendered)
    if sorted(names.decode().splitlines()) != [f"deployment.apps/{APP}", f"service/{APP}"]:
        raise AssertionError("Expected only the rendered Deployment and Service")
    kubectl(env, "create", "-f", "-", body=rendered)
    kubectl(env, "rollout", "status", f"deployment/{APP}", "--timeout=120s", timeout=135)


def healthy(env, image):
    obj = json.loads(kubectl(env, "get", "deployment", APP, "-o", "json"))
    metadata, spec, status = obj["metadata"], obj["spec"], obj["status"]
    container, = spec["template"]["spec"]["containers"]
    counts = ("replicas", "updatedReplicas", "readyReplicas", "availableReplicas")
    if (spec["replicas"] != 1 or container["name"] != APP or container["image"] != image
            or status["observedGeneration"] != metadata["generation"] or any(status.get(k) != 1 for k in counts)):
        raise AssertionError("Expected one ready, updated replica at the selected digest")

    # Endpoint publication can lag readiness. Require the Service to route to the
    # intended pod revision, then exercise HTTP via the API server's Service proxy.
    path = f"/api/v1/namespaces/{NAMESPACE}/services/{APP}:8080/proxy/uuid"
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        slices = json.loads(kubectl(env, "get", "endpointslices", "-l", f"kubernetes.io/service-name={APP}",
                                    "-o", "json"))["items"]
        ready = {ep["targetRef"]["uid"] for item in slices for ep in (item.get("endpoints") or [])
                 if ep["conditions"].get("ready")}
        pods = json.loads(kubectl(env, "get", "pods", "-o", "json"))["items"]
        current = {pod["metadata"]["uid"] for pod in pods if "deletionTimestamp" not in pod["metadata"]
                   and pod["spec"]["containers"][0]["image"] == image}
        if len(ready) == 1 and ready == current:
            try:
                if json.loads(kubectl(env, "get", "--raw", path, timeout=10)).get("uuid"):
                    print("Verified live Deployment, ready endpoint and HTTP response")
                    return metadata
            except subprocess.CalledProcessError:
                pass
        time.sleep(1)
    raise AssertionError("Expected a ready endpoint at the selected digest and a go-httpbin response")


def trace_kubectl():
    # Only capture JSON patches. Config reads can contain credentials.
    wrapper = Path(__file__)
    args = sys.argv[1:]
    if "patch" in args:
        start = args.index("patch") + 1
        if "--type=json" not in args or args[start:start + 2] != ["deployments.apps", APP]:
            sys.exit("Unexpected rollout patch")
        patch = json.loads(args[args.index("-p") + 1])
        with wrapper.with_suffix(".jsonl").open("a") as stream:
            print(json.dumps(patch), file=stream)
    real = wrapper.with_suffix(".real")
    os.execv(real, [str(real), *args])


def check_patch(patch, uid, old, new):
    version = patch[1]["value"]
    path = "/spec/template/spec/containers/0"
    if not version or patch != [
        {"op": "test", "path": "/metadata/uid", "value": uid},
        {"op": "test", "path": "/metadata/resourceVersion", "value": version},
        {"op": "test", "path": path + "/name", "value": APP},
        {"op": "test", "path": path + "/image", "value": old},
        {"op": "replace", "path": path + "/image", "value": new},
    ]:
        raise AssertionError("Expected a version- and identity-guarded image replacement")
    return version


def rollout(env, before, old, new, expected):
    print(f"Testing rollout: {expected}")
    wrapper = Path.cwd() / expected / "kubectl"
    wrapper.parent.mkdir()
    shutil.copyfile(__file__, wrapper)
    wrapper.chmod(0o700)
    wrapper.with_suffix(".real").symlink_to(shutil.which("kubectl", path=env["PATH"]))
    traced = {**env, "PATH": f"{wrapper.parent}:{env['PATH']}"}
    approve(traced, "rollout", [
        "--kubeconfig", env["KUBECONFIG"], "--context", CONTEXT, "--namespace", NAMESPACE,
        "--name", APP, "--container", APP, "--from", old, "--to", new,
    ], expected, [before["uid"], "resourceVersion"])
    patches = [json.loads(line) for line in wrapper.with_suffix(".jsonl").read_bytes().splitlines()]
    rollback = expected == "rolled_back"
    if len(patches) != (2 if rollback else 1):
        raise AssertionError("Unexpected number of image patches")
    version = check_patch(patches[0], before["uid"], old, new)
    if rollback and check_patch(patches[1], before["uid"], new, old) == version:
        raise AssertionError("Recovery reused the pre-rollout resourceVersion")
    after = healthy(env, old if rollback else new)
    if after["uid"] != before["uid"] or after["generation"] != before["generation"] + len(patches):
        raise AssertionError("Expected one generation per patch on the same Deployment")
    return after


def main():
    env = test_environment()
    case = (os.getenv("DELIVERY_CI"), os.getenv("DELIVERY_FORMAT"), os.getenv("DELIVERY_GITOPS"))
    if case not in (("github", "manifests", "argocd"), ("gitlab", "helm", "flux")):
        raise RuntimeError("Expected a delivery integration matrix scenario")
    try:
        directory = export(env, *case)
        deploy(env, case[1], directory)
        initial = healthy(env, IMAGE)
        verified = rollout(env, initial, IMAGE, REPLACEMENT, "verified")
        rollout(env, verified, REPLACEMENT, UNAVAILABLE, "rolled_back")
    except Exception as exc:
        # Keep raw tool output, kubeconfig data and arbitrary command lines out of CI logs.
        detail = str(exc) if isinstance(exc, AssertionError) else type(exc).__name__
        if isinstance(exc, subprocess.CalledProcessError):
            detail = f"{Path(exc.cmd[0]).name} exited with {exc.returncode}"
        raise SystemExit(f"Delivery integration failed: {detail}") from None


if __name__ == "__main__":
    if Path(sys.argv[0]).name == "kubectl":
        trace_kubectl()
    else:
        main()
