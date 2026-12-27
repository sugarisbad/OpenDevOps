"""Disposable adapters invoked only by test_kind_probe after its guarded kind run."""
from datetime import datetime
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time
import uuid


def encode(value):
    return json.dumps(value,sort_keys=True,separators=(",",":")).encode()


def sha(data):
    return hashlib.sha256(data).hexdigest()


def exact(actual,expected):
    if actual!=expected:
        raise ValueError("unexpected fixture content")


def exercise(root,binary,run,post,wait,env,node,digest):
    if not __debug__ or os.environ.get("OD_TEST_PROBE")!="disposable-only" or os.environ.get("RUNNER_ENVIRONMENT")!="github-hosted":
        raise RuntimeError("CI only")

    def remember(observation):
        result=subprocess.run([binary,"agent","investigate","--remember"],env=env,input=observation,timeout=8,check=True,capture_output=True)
        entry=json.loads(result.stdout)
        assert entry["priority"]=="CTR002"
        return entry["memory_id"]

    def cycle(adapter,scope,identity,incident,read,prepare,apply,verify):
        for operation,port in (("repair",8080),("rollback",8081)):
            previous=8081 if port==8080 else 8080
            source,render=prepare(port)
            revision,rv,state=read(previous)
            args=[operation,scope,identity,rv,state,incident,adapter,revision,sha(source),sha(render)]
            view=json.loads(run(binary,"agent","lab-adapter",data=encode(args)))
            assert view["before"]==previous and view["after"]==port
            job=post("operator","lab-propose",args)
            exact(job["lab"],view)
            approval=[job["id"],job["action"],job["input"],job["actor"]]
            post("operator","approve",approval,403)
            post("approver","approve",[job["id"],job["action"],sha(b"altered render"),job["actor"]],409)
            post("approver","approve",approval)
            import platform_pipe
            platform_pipe.gate(args)
            take=[job["id"],job["input"],state]
            post("runner","lab-take",take[:2]+[sha(b"drift")],409)
            exact(prepare(port),(source,render))
            exact(read(previous),(revision,rv,state))
            ticket=post("runner","lab-take",take)
            try:
                exact(ticket["change"],view)
                exact(read(previous),(revision,rv,state))
                assert datetime.fromisoformat(ticket["deadline"]).timestamp()-time.time()>30
                apply(port,source)
                verify(port)
                newrev,_,after=read(port)
                assert int(newrev)==int(revision)+1 and state!=after
            except Exception:
                post("runner","lab-finish",[job["id"],ticket["lease"],"uncertain",""])
                raise
            post("runner","lab-finish",[job["id"],ticket["lease"],"verified" if port==8080 else "reverted",after])
            post("runner","lab-take",take,409)
            platform_pipe.report(after)
            print("PASS",adapter,operation,"revision",newrev,"one-use approval and post-state")
        assert any(r["id"]==incident for r in post("operator","incidents",[])["records"])

    # Keep Helm history in ConfigMaps. No Secret objects in the lab.
    os.environ["HELM_DRIVER"]="configmap"
    os.environ["HELM_NO_PLUGINS"]="1"
    namespace="od-helm"
    k=["kubectl","--context","kind-opendevops-observe","-n",namespace]
    scope=json.loads(run(*k,"create","namespace",namespace,"-o","json"))["metadata"]["uid"]
    chart=root/"fixed-chart"
    (chart/"templates").mkdir(parents=True)
    meta=b"apiVersion: v2\nname: api\nversion: 0.1.0\n"
    (chart/"Chart.yaml").write_bytes(meta)
    helm=["helm"]
    flags=["api",chart,"--namespace",namespace,"--no-hooks"]
    labels={"app":"api"}
    def manifest(port):
        container=dict(name="app",image="registry.test/demo@sha256:"+digest,imagePullPolicy="Never",
            readinessProbe=dict(httpGet=dict(path="/healthz",port=port),periodSeconds=2),
            securityContext=dict(allowPrivilegeEscalation=False,runAsNonRoot=True,runAsUser=65532,capabilities=dict(drop=["ALL"])))
        return dict(apiVersion="apps/v1",kind="Deployment",metadata=dict(name="api",namespace=namespace),
            spec=dict(replicas=1,strategy=dict(type="Recreate"),selector=dict(matchLabels=labels),
                template=dict(metadata=dict(labels=labels),spec=dict(automountServiceAccountToken=False,containers=[container]))))
    template=encode(manifest(8081)).replace(b'"port":8081',b'"port":{{ .Values.port }}')+b"\n"
    (chart/"templates/api.yaml").write_bytes(template)

    def chart_guard():
        files=sorted(str(p.relative_to(chart)) for p in chart.rglob("*"))
        exact(files,["Chart.yaml","templates","templates/api.yaml"])
        assert not chart.is_symlink() and not any(p.is_symlink() for p in chart.rglob("*"))
        exact((chart/"Chart.yaml").read_bytes(),meta)
        exact((chart/"templates/api.yaml").read_bytes(),template)

    def source(port):
        assert port in (8080,8081)
        return meta+template+str(port).encode()

    def rendered(raw,port):
        lines=[line for line in raw.splitlines() if line and not line.startswith((b"#",b"---"))]
        exact(lines,[encode(manifest(port))])
        return lines[0]

    def helm_prepare(port):
        chart_guard()
        raw=run(*helm,"template",*flags,"--set","port="+str(port))
        render=rendered(raw,port)
        run(*k,"apply","--dry-run=server","-f","-",data=render)
        return source(port),render

    def helm_apply(port,expected):
        chart_guard()
        exact(source(port),expected)
        run(*helm,"upgrade",*flags,"--reset-values","--set","port="+str(port),timeout=20)

    # Refuse any additional template before invoking Helm.
    hook=chart/"templates/extra.yaml"
    hook.write_text("metadata: {annotations: {helm.sh/hook: pre-upgrade}}")
    try:
        chart_guard()
    except ValueError:
        hook.unlink()
    else:
        raise AssertionError("chart hook accepted")
    helm_prepare(8081)
    run(*helm,"install",*flags,"--set","port=8081",timeout=30)
    svc=json.loads(run(*k,"expose","deployment/api","--port=80","--target-port=8080","-o","json"))["spec"]["clusterIP"]
    def deployment():
        return json.loads(run(*k,"get","deployment/api","-o","json"))
    identity=deployment()["metadata"]["uid"]
    def helm_read(port):
        chart_guard()
        assert json.loads(run(*k,"get","namespace",namespace,"-o","json"))["metadata"]["uid"]==scope
        d=deployment()
        assert d["metadata"]["uid"]==identity
        history=json.loads(run("helm","history","api","-n",namespace,"-o","json"))
        last=history[-1]
        assert last["status"]=="deployed"
        render=rendered(run("helm","get","manifest","api","-n",namespace),port)
        rv=d["metadata"]["resourceVersion"]
        rev=str(last["revision"])
        return rev,rv,sha(encode([d,rev,sha(render),scope]))

    def helm_verify(port):
        def ready():
            d=deployment()
            status=d.get("status",{})
            if status.get("observedGeneration")!=d["metadata"]["generation"] or status.get("updatedReplicas")!=1:
                return False
            pods=json.loads(run(*k,"get","pods","-o","json"))["items"]
            if len(pods)!=1 or pods[0]["status"].get("phase")!="Running":
                return False
            pod=pods[0]
            assert pod["spec"]["containers"][0]["readinessProbe"]["httpGet"]["port"]==port
            if port==8081:
                events=json.loads(run(*k,"get","events","-o","json"))["items"]
                return next((e["message"].encode() for e in events if e["involvedObject"]["uid"]==pod["metadata"]["uid"]
                    and "Readiness probe failed" in e.get("message","") and not status.get("readyReplicas")),False)
            if status.get("readyReplicas")!=1:
                return False
            curl=["docker","exec",node,"curl","-fsS","--max-time","2"]
            try:
                exact(run(*curl,"-o","/dev/null","-w","%{http_code}",f"http://{svc}/healthz"),b"200")
                metric=run(*curl,f"http://{svc}/metrics")
            except subprocess.CalledProcessError:
                return False
            assert metric.startswith(b"probe_health_requests_total ") and int(metric.split()[1])>0
            print("PASS Helm ready HTTP 200",metric.strip().decode())
            return True
        return wait(ready)

    incident=remember(helm_verify(8081))
    cycle("helm",scope,identity,incident,helm_read,helm_prepare,helm_apply,helm_verify)

    exact(run(*k,"get","secrets","-o","name"),b"")
    print("PASS Helm configmap history, zero lab Secrets")

    # A fresh project with no networks, mounts, plugins or host environment.
    workspace=root/"compose-probe"
    workspace.mkdir()
    project="odcompose"
    scope,identity=str(uuid.uuid4()),str(uuid.uuid4())
    docker=["docker","--host","unix:///var/run/docker.sock"]
    image="opendevops-check:fixture"
    image_id=run(*docker,"image","inspect",image,"--format","{{.Id}}").strip().decode()
    assert image_id.startswith("sha256:")
    selector=["ps","-aq","--filter","label=com.docker.compose.project="+project]
    assert not run(*docker,*selector).strip()
    revision=0
    def compose_source(port):
        assert port in (8080,8081)
        service=dict(image=image,pull_policy="never",user="65532:65532",read_only=True,network_mode="none",
            cap_drop=["ALL"],security_opt=["no-new-privileges:true"],labels={"od.scope":scope,"od.target":identity},
            healthcheck=dict(test=["CMD","/app","probe",str(port)],interval="2s",timeout="2s",retries=1))
        return encode(dict(services=dict(api=service)))

    def compose(raw,*args):
        if raw not in (compose_source(8080),compose_source(8081)):
            raise ValueError("untrusted Compose source")
        cmd=[*docker,"compose","--project-directory",str(workspace),"-p",project,"-f","-",*args]
        return subprocess.run(cmd,input=raw,check=True,capture_output=True,cwd=workspace,timeout=20,
            env=dict(PATH=os.environ["PATH"],HOME=str(workspace),COMPOSE_DISABLE_ENV_FILE="1")).stdout

    up=["up","--detach","--no-build","--no-deps","--force-recreate","--pull","never","api"]
    def compose_prepare(port):
        raw=compose_source(port)
        config=json.loads(compose(raw,"config","--format","json"))
        assert set(config["services"])=={"api"} and not any(config.get(k) for k in ("volumes","secrets","configs"))
        service=config["services"]["api"]
        assert not any(service.get(k) for k in ("privileged","volumes","build","ports","environment","secrets","devices","entrypoint","command"))
        assert service["network_mode"]=="none" and service["image"]==image
        exact(service["healthcheck"]["test"],["CMD","/app","probe",str(port)])
        compose(raw,"--dry-run",*up)
        return raw,encode(config)

    def container():
        cid,=run(*docker,*selector).split()
        item,=json.loads(run(*docker,"inspect",cid))
        assert item["Config"]["Labels"]["od.scope"]==scope and item["Config"]["Labels"]["od.target"]==identity
        host=item["HostConfig"]
        assert item["Image"]==image_id and not host["Privileged"] and not item["Mounts"] and host["NetworkMode"]=="none"
        return item

    def compose_read(port):
        item=container()
        exact(item["Config"]["Healthcheck"]["Test"],["CMD","/app","probe",str(port)])
        assert item["State"]["Health"]["Status"]==("healthy" if port==8080 else "unhealthy")
        fp=sha(encode([scope,identity,item["Id"],item["Image"],item["Config"],item["HostConfig"],item["State"]["StartedAt"],item["RestartCount"]]))
        return str(revision),str(revision),fp

    def compose_apply(port,expected):
        nonlocal revision
        exact(compose_source(port),expected)
        exact(run(*docker,"image","inspect",image,"--format","{{.Id}}").strip().decode(),image_id)
        compose(expected,*up)
        revision+=1

    def compose_verify(port):
        wait(lambda: container()["State"]["Health"]["Status"]==("healthy" if port==8080 else "unhealthy"))
        item=container()
        cmd=[*docker,"exec",item["Id"],"/app"]
        exact(run(*cmd,"probe","8080").strip(),b"HTTP 200")
        metrics=run(*cmd,"metrics","8080").split()
        assert metrics[:3]==[b"HTTP",b"200",b"probe_health_requests_total"] and int(metrics[3])>=1
        print("PASS Compose",item["State"]["Health"]["Status"],"HTTP 200 requests",int(metrics[3]))

    for forbidden in ({"network_mode":"host"},{"command":["denied"]},{"privileged":True},{"volumes":["/:/host"]},{"secrets":["token"]},{"post_start":[{"command":"denied"}]}):
        rejected=json.loads(compose_source(8080))
        rejected["services"]["api"].update(forbidden)
        try:
            compose(encode(rejected),"config")
        except ValueError:
            continue
        raise AssertionError("unsafe Compose config accepted")

    try:
        raw,_=compose_prepare(8081)
        compose_apply(8081,raw)
        compose_verify(8081)
        incident=remember(b"(unhealthy)")
        cycle("compose",scope,identity,incident,compose_read,compose_prepare,compose_apply,compose_verify)
    finally:
        if run(*docker,*selector).strip():
            owned=container()
            run(*docker,"rm","-f",owned["Id"])
    assert not run(*docker,*selector).strip()
    history=post("operator","history",[])
    assert [t["state"] for t in history["tasks"]]==["verified","reverted"]*3
    assert sum(e["state"]=="approved" for e in history["audit"])==6