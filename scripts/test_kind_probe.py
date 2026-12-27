"""CI-only kind harness. Refuse existing namespaces and every other context."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import subprocess
import time
from datetime import datetime
from urllib.parse import urlsplit

root = Path(os.environ["OBSERVE_TEST_DIR"]).resolve()
binary = root / "opendevops"
if (os.environ.get("GITHUB_ACTIONS") != "true" or os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted"
        or os.environ.get("OD_TEST_PROBE") != "disposable-only"
        or Path(os.environ["KUBECONFIG"]).resolve() != root / "kubeconfig" or not __debug__):
    raise SystemExit("disposable runner only")


def run(*args, data=None, timeout=10):
    return subprocess.run(args, input=data, check=True, capture_output=True, timeout=timeout).stdout


node = "opendevops-observe-control-plane"
context = "kind-opendevops-observe"
assert run("kubectl","config","current-context").strip().decode()==context
assert run("docker","inspect","-f",'{{index .Config.Labels "io.x-k8s.kind.cluster"}}',node).strip()==b"opendevops-observe"
config = json.loads(run("kubectl","config","view","--minify","-o","json"))
endpoint = urlsplit(config["clusters"][0]["cluster"]["server"])
assert endpoint.scheme=="https" and endpoint.hostname=="127.0.0.1"
assert int(run("docker","port",node,"6443/tcp").strip().split(b":")[-1])==endpoint.port
ns="od-probe"
k=["kubectl","--context",context,"-n",ns]
uid=json.loads(run(*k,"create","namespace",ns,"-o","json"))["metadata"]["uid"]
digest=hashlib.sha256((root/"release-check/artifact").read_bytes()).hexdigest()
pod=dict(automountServiceAccountToken=False,containers=[dict(name="app",image="registry.test/demo@sha256:"+digest,
    imagePullPolicy="Never",readinessProbe=dict(httpGet=dict(path="/healthz",port=8081),periodSeconds=2))])
labels={"app":"api"}
deployment=dict(apiVersion="apps/v1",kind="Deployment",metadata=dict(name="api",labels={"lab-namespace":uid}),
    spec=dict(replicas=1,strategy=dict(type="Recreate"),selector=dict(matchLabels=labels),template=dict(metadata=dict(labels=labels),spec=pod)))
target=json.loads(run(*k,"create","-f","-","-o","json",data=json.dumps(deployment).encode()))["metadata"]["uid"]
ip=json.loads(run(*k,"expose","deployment/api","--port=80","--target-port=8080","-o","json"))["spec"]["clusterIP"]
keys={r:secrets.token_hex(32) for r in ("operator","approver","runner")}
accounts="".join(f"demo {r} {hashlib.sha256(v.encode()).hexdigest()} user-{r}\n" for r,v in keys.items())
env=dict(OPENDEVOPS_MEMORY_DIR=str(root),OPENDEVOPS_MEMORY_KEY=secrets.token_hex(32),
    OPENDEVOPS_MEMORY_TENANT="ci",OPENDEVOPS_MEMORY_ENV="kind",OPENDEVOPS_MEMORY_PROJECT="demo",OPENDEVOPS_MEMORY_ACTOR="user-operator")
broker=subprocess.Popen([binary,"tasks","serve","--listen","127.0.0.1:0","--journal",root/"probe-journal","--init-journal"],
    stdin=subprocess.PIPE,stdout=subprocess.PIPE,env=env)
broker.stdin.write(accounts.encode())
broker.stdin.close()
url=urlsplit(broker.stdout.readline().decode().strip())
assert url.hostname=="127.0.0.1"
conn=http.client.HTTPConnection(url.hostname,url.port,timeout=5)
conn.request("GET","/epoch")
epoch=conn.getresponse().read().decode()


def post(role,op,args,expected=200):
    conn.request("POST","/v1/demo/"+op,json.dumps(args),{"Content-Type":"application/json","Authorization":"Bearer "+keys[role],
        "X-Request-ID":f"{epoch}.{int(time.time())}.{secrets.token_hex(16)}"})
    response=conn.getresponse()
    data=response.read()
    assert response.status==expected,(op,response.status)
    return json.loads(data) if data else None


def wait(fn):
    for _ in range(45):
        value=fn()
        if value:
            return value
        time.sleep(1)
    raise AssertionError(fn.__name__)


def current():
    return run(*k,"get","deployment/api","-o","json")


def failed_probe():
    events=json.loads(run(*k,"get","events","-o","json"))["items"]
    return next((e["message"] for e in events if e["reason"]=="Unhealthy" and "Readiness probe failed" in e["message"]),None)


def report(after, direction):
    import tempfile
    with tempfile.TemporaryDirectory() as temp:
        d = Path(temp) / "demo"
        d.mkdir()
        pod, = json.loads(run(*k,"get","pods","-o","json"))["items"]
        ready = next(c["status"]=="True" for c in pod["status"]["conditions"] if c["type"]=="Ready")
        assert ready == (direction == "repair")
        scope = dict(environment="test" if os.environ.get("OD_FRAME_DIR") else "lab", workload="api", pod=pod["metadata"]["name"], incident="release", revision=json.loads(after)["metadata"]["generation"])
        (d/"sre.json").write_text(json.dumps(dict(scope,namespace="od-probe",severity="critical",rounds=1,intervalSeconds=10,cooldownSeconds=60)))
        # Disposable gateway maps a failed Service connection to HTTP 502.
        from http.server import BaseHTTPRequestHandler, HTTPServer
        from threading import Thread
        class Gateway(BaseHTTPRequestHandler):
            def do_GET(self):
                result = subprocess.run(["docker","exec",node,"curl","-fsS","--max-time","2","-o","/dev/null",
                                         "-w","%{http_code}",f"http://{ip}/healthz"],capture_output=True,timeout=6)
                status = 200 if result.returncode == 0 and result.stdout == b"200" else 502
                self.send_response(status)
                self.end_headers()
        with HTTPServer(("127.0.0.1",0),Gateway) as gateway:
            gateway.timeout = 8
            worker = Thread(target=gateway.handle_request,daemon=True)
            worker.start()
            conn = http.client.HTTPConnection("127.0.0.1",gateway.server_port,timeout=8)
            try:
                conn.request("GET","/healthz")
                observed = conn.getresponse().status
                assert observed == (200 if ready else 502)
            finally:
                conn.close()
                worker.join(9)
        print("PASS loopback gateway observed",observed)
        frame = dict(namespace="od-probe",at=datetime.now().astimezone().isoformat(),alerts=[])
        (d/"sre-frame.json").write_text(json.dumps(dict(scope,ready=ready,http=observed,frame=frame)))
        if os.environ.get("OD_FRAME_DIR"):
            import shutil
            for name in ("sre.json","sre-frame.json"):
                shutil.copyfile(d/name,Path(os.environ["OD_FRAME_DIR"])/name)
        outcome=json.loads(run(binary,"alerts","loop","--project","demo","--build-root",temp,"--run"))
        assert outcome["state"]==("unknown" if ready else "degraded")
        print("PASS SRE kind readiness and refusal to infer health without metrics",direction)


def change(direction,incident):
    raw=current()
    proof=json.loads(run(binary,"agent","lab-plan",direction,incident,data=raw))
    assert proof["uid"]==target and proof["namespace_uid"]==uid
    args=[proof[x] for x in ("operation","namespace_uid","uid","resource_version","snapshot","incident")]
    path=proof["path"]
    assert path=="/spec/template/spec/containers/0/readinessProbe/httpGet/port"
    patch=[dict(op="test",path=p,value=v) for p,v in [("/metadata/uid",target),("/metadata/resourceVersion",proof["resource_version"]),(path,proof["before"])]]
    patch.append(dict(op="replace",path=path,value=proof["after"]))
    command=[*k,"patch","deployment/api","--type=json","-p",json.dumps(patch),"-o","json","--request-timeout=4s"]
    dry=json.loads(run(*command,"--dry-run=server"))
    projected=json.loads(raw)["spec"]
    projected["template"]["spec"]["containers"][0]["readinessProbe"]["httpGet"]["port"]=proof["after"]
    assert dry["spec"]==projected
    job=post("operator","lab-propose",args)
    assert job["lab"]==proof
    approval=[job["id"],job["action"],job["input"],job["actor"]]
    post("operator","approve",approval,403)
    post("approver","approve",approval)
    import platform_pipe
    platform_pipe.gate(args)
    assert current()==raw
    wrong=hashlib.sha256(raw+b" ").hexdigest()
    post("runner","lab-take",[job["id"],job["input"],wrong],409)
    assert json.loads(run(*k,"get","namespace",ns,"-o","json"))["metadata"]["uid"]==uid
    take=[job["id"],job["input"],proof["snapshot"]]
    ticket=post("runner","lab-take",take)
    assert ticket["change"]==proof
    try:
        assert datetime.fromisoformat(ticket["deadline"]).timestamp()-time.time()>6
        applied=json.loads(run(*command,timeout=5))
        assert applied["spec"]==projected and applied["metadata"]["uid"]==target
        post("runner","lab-take",take,409)
        generation=applied["metadata"]["generation"]
        def settled():
            data=current()
            d=json.loads(data)
            s=d["status"]
            if s.get("observedGeneration")!=generation or s.get("updatedReplicas")!=1 or s.get("replicas")!=1:
                return
            if s.get("readyReplicas",0)!=int(direction=="repair"):
                return
            assert d["metadata"]["uid"]==target and d["spec"]==projected
            return data
        after=wait(settled)
        if direction=="repair":
            def http_ok():
                try:
                    return run("docker","exec",node,"curl","-fsS","--max-time","2","-o","/dev/null","-w","%{http_code}",f"http://{ip}/healthz")==b"200"
                except subprocess.CalledProcessError:
                    return False
            wait(http_ok)
            metrics=run("docker","exec",node,"curl","-fsS",f"http://{ip}/metrics")
            assert int(metrics.split()[1])>0 and metrics.startswith(b"probe_health_requests_total ")
            print("PASS ready HTTP 200",metrics.strip().decode())
        else:
            def reverted():
                pods=json.loads(run(*k,"get","pods","-l","app=api","-o","json"))["items"]
                if len(pods)!=1 or pods[0]["status"].get("phase")!="Running":
                    return False
                pod_id=pods[0]["metadata"]["uid"]
                slices=json.loads(run(*k,"get","endpointslices","-l","kubernetes.io/service-name=api","-o","json"))["items"]
                endpoints=[ep for item in slices for ep in (item.get("endpoints") or [])]
                if len(endpoints)!=1 or endpoints[0].get("targetRef",{}).get("uid")!=pod_id:
                    return False
                events=json.loads(run(*k,"get","events","-o","json"))["items"]
                return endpoints[0].get("conditions",{}).get("ready") is False and any(
                    e.get("involvedObject",{}).get("uid")==pod_id and "Readiness probe failed" in e.get("message","") for e in events)
            wait(reverted)
            print("PASS reverted pod probe failed and endpoint explicitly unready")
        report(after, direction)
        assert current()==after
    except Exception:
        post("runner","lab-finish",[job["id"],ticket["lease"],"uncertain",""])
        raise
    post("runner","lab-finish",[job["id"],ticket["lease"],"verified" if direction=="repair" else "reverted",hashlib.sha256(after).hexdigest()])
    platform_pipe.report(hashlib.sha256(after).hexdigest())
    print("PASS independent test roles, conditional patch and single consumption",direction)


try:
    event=wait(failed_probe)
    if os.environ.get("OD_FRAME_DIR"): report(current(),"initial")
    report(current(), "before")
    diagnosis=json.loads(subprocess.run([binary,"agent","investigate","--remember"],input=event.encode(),env=env,check=True,capture_output=True).stdout)
    assert diagnosis["priority"]=="CTR002"
    incident=diagnosis["memory_id"]
    change("repair",incident)
    # A conflicting resourceVersion must fail at the API even with the expected UID.
    stale=[dict(op="test",path="/metadata/resourceVersion",value="0"),
           dict(op="replace",path="/spec/template/spec/containers/0/readinessProbe/httpGet/port",value=8081)]
    rejected=subprocess.run([*k,"patch","deployment/api","--type=json","-p",json.dumps(stale),"--dry-run=server"],capture_output=True,timeout=10)
    assert rejected.returncode!=0
    change("rollback",incident)
    assert post("operator","incidents",[])["records"][0]["id"]==incident
    history=post("operator","history",[])
    assert [t["state"] for t in history["tasks"]]==["verified","reverted"]
    assert sum(e["state"]=="approved" for e in history["audit"])==2
    from test_probe_adapters import exercise
    exercise(root,binary,run,post,wait,env,node,digest)
finally:
    broker.terminate()
    broker.wait(timeout=5)