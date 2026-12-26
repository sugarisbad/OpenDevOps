"""Only run inside the existing disposable observe job. Never use a default context."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tarfile

root = Path(os.environ["OBSERVE_TEST_DIR"]).resolve()
binary = root / "opendevops"
work = root / "release-check"
work.mkdir()
if os.environ.get("GITHUB_ACTIONS") != "true" or Path(os.environ["KUBECONFIG"]).resolve() != root / "kubeconfig":
    raise SystemExit("disposable kind required")


def run(*args, data=None):
    return subprocess.run(args, input=data, stdout=subprocess.PIPE, check=True, timeout=90).stdout


if run("kubectl", "config", "current-context").strip() != b"kind-opendevops-observe":
    raise SystemExit("unexpected context")
image = "opendevops-check:fixture"
ctx = work / "context"
ctx.mkdir()
(ctx / "app").write_bytes(binary.read_bytes())
(ctx / "app").chmod(0o755)
(ctx / "Dockerfile").write_text('FROM scratch\nCOPY app /app\nENTRYPOINT ["/app"]\n')
run("docker", "build", "--network=none", "-t", image, ctx)
run("docker", "save", "-o", work / "image.tar", image)
with tarfile.open(work / "image.tar") as archive:
    manifests = []
    for item in archive:
        if not item.isfile() or item.size > 1024*1024 or not item.name.startswith("blobs/sha256/"):
            continue
        data = archive.extractfile(item).read()
        if data.startswith(b"{"):
            blob = json.loads(data)
            if blob.get("schemaVersion") == 2 and blob.get("layers") and blob.get("config"):
                assert item.name.endswith(hashlib.sha256(data).hexdigest())
                manifests.append(data)
assert len(manifests) == 1
artifact = manifests[0]
digest = "sha256:" + hashlib.sha256(artifact).hexdigest()
(work / "artifact").write_bytes(artifact)
job = dict(provider="github", issuer="kind-test", project=os.environ["GITHUB_REPOSITORY"],
           workflow="observe-integration.yml", run=os.environ["GITHUB_RUN_ID"], sha=os.environ["GITHUB_SHA"])
(work / "job").write_text(json.dumps(job))
(work / "expected.json").write_text(json.dumps(dict(job, digest=digest)))
(work / "used").mkdir()
key = run("openssl", "genpkey", "-algorithm", "ED25519")
(work / "trusted.pem").write_bytes(run("openssl", "pkey", "-pubout", data=key))
(work / "signed.json").write_bytes(run(binary, "ru", "sign-build", work / "job", work / "artifact", data=key))
del key
chart = work / "chart"
(chart / "templates").mkdir(parents=True)
(chart / "Chart.yaml").write_text("apiVersion: v2\nname: fixture\nversion: 0.1.0\n")
(chart / "templates" / "deploy.yaml").write_text("{{ .Values.deployment | toJson }}\n")
labels = {"app": "proof-demo"}
deploy = dict(apiVersion="apps/v1", kind="Deployment", metadata=dict(namespace="default", name="proof-demo"),
              spec=dict(replicas=0, selector=dict(matchLabels=labels), template=dict(metadata=dict(labels=labels),
                        spec=dict(containers=[dict(name="app", image="registry.test/demo@" + digest)]))))
spec = deploy["spec"]["template"]["spec"]
sidecar = "registry.test/helper@" + digest
spec["containers"][0]["volumeMounts"] = [dict(name="scratch", mountPath="/cache")]
spec["containers"].append(dict(name="helper", image=sidecar,
                               volumeMounts=[dict(name="scratch", mountPath="/work")]))
spec["volumes"] = [dict(name="scratch", emptyDir={})]
(work / "values.json").write_text(json.dumps(dict(deployment=deploy)))
render = run("helm", "template", "fixture", chart, "-f", work / "values.json")
(work / "plan.json").write_bytes(next(line for line in render.splitlines() if line.startswith(b"{")))
deploy["spec"]["template"]["spec"]["containers"][0]["image"] = "registry.test/demo@sha256:" + "a"*64
spec["containers"][0]["env"] = [dict(name="FIXTURE", value="CANARY")]
run("kubectl", "create", "-f", "-", data=json.dumps(deploy).encode())
run("kubectl", "rollout", "status", "deployment/proof-demo", "--timeout=45s")
proxy = subprocess.Popen(["kubectl", "proxy", "--address=127.0.0.1", "--port=0",
                          "--accept-paths=^/apis/apps/v1/namespaces/default/deployments/proof-demo$"],
                         stdout=subprocess.PIPE)
try:
    port = int(proxy.stdout.readline().strip().split(b":")[-1])
    (work / "workload.json").write_text(json.dumps(dict(namespace="default", name="proof-demo",
        container="app", repository="registry.test/demo", port=port, sidecars={"helper": sidecar},
        scratch={"scratch":{"app":"/cache","helper":"/work"}})))
    args = ["--project", work.name, "--build-root", root]
    collect = [binary, "ru", "release", "collect", *args, "--target", "lab", "--repo", Path.cwd()]
    summary = json.loads(run(*collect))
    assert b"CANARY" not in (work / "state").read_bytes()
    assert summary["state_sha256"] == hashlib.sha256((work / "state").read_bytes()).hexdigest()
    assert summary["fingerprint"] == run(binary, "tasks", "preflight", *args).decode().strip()
    assert subprocess.run(collect, capture_output=True, timeout=15).returncode == 1
    os.environ["OPENDEVOPS_KIND_REVIEW"] = str(work)
    subprocess.run(["go", "test", "./internal/taskapi", "-run", "^TestKindImage$", "-count=1", "-v"], check=True, timeout=120)
finally:
    proxy.terminate()
    proxy.wait(timeout=10)
