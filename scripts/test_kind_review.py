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
if os.environ.get("GITHUB_ACTIONS") != "true" or Path(os.environ["KUBECONFIG"]).resolve() != root / "kubeconfig":
    raise SystemExit("disposable kind required")


for slug, profile in (("release-check","istio"),("ingress","ingress-nginx")):
    subprocess.run([binary,"ru","release","init","--project",slug,"--build-root",root,"--profile",profile],cwd=root,check=True,timeout=15)


def run(*args, data=None):
    return subprocess.run(args, input=data, stdout=subprocess.PIPE, check=True, timeout=90).stdout


if run("kubectl", "config", "current-context").strip() != b"kind-opendevops-observe":
    raise SystemExit("unexpected context")
image = "opendevops-check:fixture"
ctx = work / "context"
ctx.mkdir()
(work / "probe.go").write_text("""package main
import ("net/http";"time";"sync/atomic";"fmt";"os";"io")
func main(){
 if len(os.Args)>1{
   if len(os.Args)!=3{os.Exit(2)}
   path:="/healthz"
   if os.Args[1]=="metrics"{path="/metrics"}else if os.Args[1]!="probe"{os.Exit(2)}
   port:=os.Args[2]
   if port!="8080"&&port!="8081"{os.Exit(2)}
   client:=http.Client{Timeout:time.Second}
   resp,err:=client.Get("http://127.0.0.1:"+port+path)
   if err!=nil||resp.StatusCode!=200{os.Exit(1)}
   defer resp.Body.Close()
   fmt.Println("HTTP 200")
   io.Copy(os.Stdout,io.LimitReader(resp.Body,128))
   return
 }
 http.HandleFunc("/failure",func(w http.ResponseWriter,r *http.Request){w.WriteHeader(503)})
 var requests atomic.Int64
 http.HandleFunc("/metrics",func(w http.ResponseWriter,r *http.Request){fmt.Fprintln(w,"probe_health_requests_total",requests.Load())})
 http.HandleFunc("/healthz",func(w http.ResponseWriter,r *http.Request){requests.Add(1);w.WriteHeader(200)})
 if http.ListenAndServe(":8080",nil)!=nil{for{time.Sleep(time.Hour)}}
}
""")
subprocess.run(["go","build","-o",ctx / "app",work / "probe.go"],env=dict(os.environ,CGO_ENABLED="0"),check=True)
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
chart = work / "chart"
(chart / "templates").mkdir(parents=True)
(chart / "Chart.yaml").write_text("apiVersion: v2\nname: fixture\nversion: 0.1.0\n")
(chart / "templates" / "deploy.yaml").write_text("{{ .Values.deployment | toJson }}\n")
labels = {"app": "proof-demo"}
deploy = dict(apiVersion="apps/v1", kind="Deployment", metadata=dict(namespace="default", name="proof-demo"),
              spec=dict(replicas=1, selector=dict(matchLabels=labels), template=dict(metadata=dict(labels=labels),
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
deploy["spec"]["replicas"]=0
deploy["spec"]["template"]["spec"]["containers"][0]["image"] = "registry.test/demo@sha256:" + "a"*64
spec["containers"][0]["env"] = [dict(name="FIXTURE", value="CANARY")]
run("kubectl", "create", "-f", "-", data=json.dumps(deploy).encode())
run("kubectl", "rollout", "status", "deployment/proof-demo", "--timeout=45s")
proxy = subprocess.Popen(["kubectl", "proxy", "--address=127.0.0.1", "--port=0",
                          "--accept-paths=^/api/v1/nodes/opendevops-observe-control-plane$,^/apis/apps/v1/namespaces/default/(deployments/proof-demo|replicasets)$,^/api/v1/namespaces/default/(pods|services/proof-demo(:80/proxy/healthz)?)$,^/apis/discovery.k8s.io/v1/namespaces/default/endpointslices$"],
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
    # A separately signed fixture index binds the actual OCI build to the real kind node.
    arch = run("go","env","GOARCH").decode().strip()
    assert arch in ("amd64","arm64")
    assert run("kubectl","get","nodes","-o","jsonpath={.items[0].status.nodeInfo.architecture}").decode()==arch
    index = dict(schemaVersion=2,mediaType="application/vnd.oci.image.index.v1+json",manifests=[
        dict(mediaType="application/vnd.oci.image.manifest.v1+json",size=len(artifact),digest=digest,
             platform=dict(os="linux",architecture=arch)),
        dict(mediaType="application/vnd.oci.image.manifest.v1+json",size=1,digest="sha256:"+"e"*64,
             platform=dict(os="linux",architecture="amd64" if arch=="arm64" else "arm64"))])
    idx = work / "index-test"
    idx.mkdir()
    (idx / "used").mkdir()
    data = json.dumps(index).encode()
    (idx / "artifact").write_bytes(data)
    (idx / "expected.json").write_text(json.dumps(dict(job,digest="sha256:"+hashlib.sha256(data).hexdigest())))
    (idx / "trusted.pem").write_bytes((work / "trusted.pem").read_bytes())
    (idx / "signed.json").write_bytes(run(binary,"ru","sign-build",work/"job",idx/"artifact",data=key))
    del key
    os.environ["OPENDEVOPS_KIND_REVIEW"] = str(work)
    subprocess.run(["go", "test", "./internal/taskapi", "-run", "^TestKindImage$", "-count=1", "-v"], check=True, timeout=120)
    # The job owns this disposable kind cluster. Only the fixture harness mutates it.
    node = "opendevops-observe-control-plane"
    ctr = ["docker", "exec", node, "ctr", "-n", "k8s.io", "images"]
    with (work / "image.tar").open("rb") as archive:
        subprocess.run(["docker", "exec", "-i", node, *ctr[3:], "import", "--digests", "-"],
                       stdin=archive, timeout=60, check=True)
    refs = [row.split()[0] for row in run(*ctr, "ls").decode().splitlines() if digest in row.split()]
    assert refs, "exact manifest missing in kind"
    for repo in ("registry.test/demo", "registry.test/helper"):
        run(*ctr, "tag", refs[0], repo + "@" + digest)
    run("kubectl", "expose", "deployment", "proof-demo", "--port=80", "--target-port=8080")
    import time

    def status():
        return json.loads(run("kubectl", "get", "deployment/proof-demo", "-o", "json"))

    def report(expected=None):
        command = [binary, "ru", "release", "report", *args, "--json"]
        result = subprocess.run(command, capture_output=True, timeout=12)
        assert result.returncode in (0, 1)
        data = json.loads(result.stdout)
        print("post:", data["state"], data["reason"], data["http"] if "http" in data else "-", flush=True)
        assert b"CANARY" not in result.stdout + result.stderr
        if expected:
            assert data["state"] == expected
        return data

    def policy(rev):
        (work / "post.json").write_text(json.dumps(dict(service="proof-demo",port=80,revision=int(rev),maxRestarts=0)))

    def change(image_ref, broken=False):
        obj = json.loads((work / "plan.json").read_bytes())
        obj["spec"]["replicas"] = 1
        containers = obj["spec"]["template"]["spec"]["containers"]
        containers[0]["image"] = image_ref
        # The sidecar must retain the reviewed Kubernetes default. Only
        # suppress pulls for the intentionally nonexistent primary digest.
        if image_ref != "registry.test/demo@" + digest:
            containers[0]["imagePullPolicy"] = "Never"
        if broken:
            containers[0]["readinessProbe"] = dict(httpGet=dict(path="/bad",port=8080),periodSeconds=1)
        old = status()["metadata"]["annotations"]["deployment.kubernetes.io/revision"]
        run("kubectl","patch","deployment/proof-demo","--type=merge","-p",json.dumps({"spec":obj["spec"]}))
        for _ in range(30):
            curr = status()["metadata"]["annotations"]["deployment.kubernetes.io/revision"]
            if curr != old:
                policy(curr)
                return curr
            time.sleep(1)
        raise RuntimeError("missing new revision")

    def healthy():
        run("kubectl","rollout","status","deployment/proof-demo","--timeout=60s")
        for _ in range(8):
            data = report()
            if data["state"] == "ok":
                assert len(data["observed"]) == 2 and data["endpoints"] == 1
                return
            time.sleep(1)
        print("runtime refs",run("kubectl","get","pods","-l","app=proof-demo","-o","jsonpath={.items[*].status.containerStatuses[*].imageID}").decode())
        raise RuntimeError("healthy release not established")

    good = "registry.test/demo@" + digest
    first = change(good)
    healthy()
    policy(int(first)+10)
    assert report("failed")["reason"] == "stale_revision"
    change(good,True)
    assert report("failed")["reason"] == "rollout_incomplete"
    change("registry.test/demo@sha256:" + "b"*64)
    assert report("failed")["reason"] == "deployment_drift"
    change(good)
    healthy()
    # Local recording rules exercise real Prometheus timestamps and queries.
    rules = work / "rules.yml"
    rules.write_text("""groups:
- name: synthetic
  interval: 1s
  rules:
  - record: fixture_error_ratio
    expr: vector(0.01)
    labels: {namespace: default, deployment: proof-demo}
  - record: fixture_latency_seconds
    expr: vector(0.15)
    labels: {namespace: default, deployment: proof-demo}
  - record: fixture_restarts_total
    expr: vector(0)
    labels: {namespace: default, deployment: proof-demo}
""")
    image = "docker.io/prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c"
    for folder in (work,root/"ingress"):
        example = folder/"prometheus.rules.yml.example"
        example.chmod(0o644)
        run("docker","run","--rm","--network","none","-v",f"{example}:/tmp/check.yml:ro","--entrypoint=/bin/promtool",image,"check","rules","/tmp/check.yml")
    rules.write_text(rules.read_text().replace("fixture_", "od_istio_").replace("deployment: proof-demo}", "deployment: proof-demo, profile: istio}"))
    config = work / "prom.yml"
    config.write_text("global:\n  evaluation_interval: 1s\nrule_files: [/etc/prometheus/rules.yml]\n")
    for path in (config, rules):
        path.chmod(0o644)
    prom = run("docker","run","-d","-p","127.0.0.1::9090","-v",f"{config}:/etc/prometheus/prometheus.yml:ro",
               "-v",f"{rules}:/etc/prometheus/rules.yml:ro",
               "docker.io/prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c").decode().strip()
    try:
        from datetime import datetime, timezone
        metrics_port = int(run("docker","port",prom,"9090/tcp").decode().strip().split(":")[-1])
        time.sleep(21)
        source = dict(profile="istio",port=metrics_port,rollout=datetime.fromtimestamp(int(time.time())-7,timezone.utc).isoformat(),
                      windowSeconds=6,maxGapSeconds=3,errorRatio="od_istio_error_ratio",
                      latencySeconds="od_istio_latency_seconds",restartCounter="od_istio_restarts_total")
        cfg = json.loads((work/"post.json").read_bytes())
        (work/"post.json").write_text(json.dumps(dict(cfg,prometheus=source)))
        sample = report("ok")["trend"]
        assert sample["restart_counter"]["delta"] == 0 and abs(sample["error_ratio"]["after"]-.01)<1e-6
        print("PASS real Prometheus, synthetic recording rules",flush=True)
        source["rollout"]="2020-01-01T00:00:00Z"
        (work/"post.json").write_text(json.dumps(dict(cfg,prometheus=source)))
        assert report("unknown")["reason"]=="stale_window"
        (work/"post.json").write_text(json.dumps(cfg))
    finally:
        run("docker","rm","-f",prom)
    proxy.terminate()
    proxy.wait(timeout=10)
    assert report("unknown")["reason"] == "deployment_unavailable"
finally:
    proxy.terminate()
    proxy.wait(timeout=10)
