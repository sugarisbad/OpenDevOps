"""Loopback-only approval harness for isolated CI fixtures. No user inputs."""
from datetime import datetime
import os
import hashlib
import http.client
import json
import secrets
import subprocess
import time
from urllib.parse import urlsplit


def sha(data):
    return hashlib.sha256(data).hexdigest()


def require(ok):
    if not ok:
        raise ValueError("fixture scope or evidence mismatch")


def reject(check):
    try:
        check()
    except ValueError:
        return
    raise AssertionError("unexpected policy acceptance")


def approved_cycle(binary, work, adapter, scope, identity, read, prepare, check, apply):
    require(os.getenv("OD_LOCAL_LAB") == "disposable-only" and os.getuid() != 0)
    require(__debug__ and adapter in ("terraform","tofu","ansible") and read(8081))
    _fixture_cycle(binary, work, adapter, scope, identity, read, prepare, check, apply)


def _fixture_cycle(binary, work, adapter, scope, identity, read, prepare, check, apply):
    memory=work/"records"
    memory.mkdir(mode=0o700)
    env=dict(OPENDEVOPS_MEMORY_DIR=str(memory),OPENDEVOPS_MEMORY_KEY=secrets.token_hex(32),
             OPENDEVOPS_MEMORY_TENANT="ci",OPENDEVOPS_MEMORY_ENV="local",OPENDEVOPS_MEMORY_PROJECT="demo",
             OPENDEVOPS_MEMORY_ACTOR="user-operator")
    if os.name == "nt":
        env.update(SystemRoot=os.environ["SystemRoot"],TEMP=str(work),TMP=str(work),USERPROFILE=str(work))
    def cli(*args,data):
        return json.loads(subprocess.run([binary,"agent",*args],env=env,input=data,capture_output=True,check=True,timeout=8).stdout)
    # Synthetic incident only. The state checks below, not this label, establish the port.
    incident=cli("investigate","--remember",data=b"Readiness probe failed: fixture port 8081")["memory_id"]
    keys={r:secrets.token_hex(32) for r in ("operator","approver","runner")}
    accounts="".join(f"demo {r} {sha(v.encode())} user-{r}\n" for r,v in keys.items())
    broker=subprocess.Popen([binary,"tasks","serve","--listen","127.0.0.1:0","--journal",memory/"journal","--init-journal"],
        stdin=subprocess.PIPE,stdout=subprocess.PIPE,env=env)
    try:
        broker.stdin.write(accounts.encode())
        broker.stdin.close()
        url=urlsplit(broker.stdout.readline().decode().strip())
        require(url.hostname=="127.0.0.1")
        conn=http.client.HTTPConnection(url.hostname,url.port,timeout=5)
        conn.request("GET","/epoch")
        epoch=conn.getresponse().read().decode().strip()
        def post(role,op,args,expected=200):
            conn.request("POST","/v1/demo/"+op,json.dumps(args),{"Content-Type":"application/json","Authorization":"Bearer "+keys[role],
                "X-Request-ID":f"{epoch}.{int(time.time())}.{secrets.token_hex(16)}"})
            response=conn.getresponse()
            data=response.read()
            require(response.status==expected)
            return json.loads(data) if data else None

        for operation,port in (("repair",8080),("rollback",8081)):
            old=8081 if port==8080 else 8080
            before=read(old)
            serial,state=before
            source,plan=prepare(port)
            require(read(old)==before)
            args=[operation,scope,identity,serial,state,incident,adapter,serial,source,plan]
            view=cli("lab-adapter",data=json.dumps(args).encode())
            require(view["before"]==old and view["after"]==port)
            task=post("operator","lab-propose",args)
            require(task["lab"]==view)
            approval=[task["id"],task["action"],task["input"],task["actor"]]
            post("operator","approve",approval,403)
            post("approver","approve",approval[:2]+[sha(b"wrong"),approval[3]],409)
            post("approver","approve",approval)
            import platform_pipe
            platform_pipe.gate(args)
            take=[task["id"],task["input"],state]
            post("runner","lab-take",take[:2]+[sha(b"drift")],409)
            check(port,source,plan)
            require(read(old)==before)
            ticket=post("runner","lab-take",take)
            try:
                require(ticket["change"]==view)
                check(port,source,plan)
                require(read(old)==before and datetime.fromisoformat(ticket["deadline"]).timestamp()-time.time()>25)
                apply(port)
                new_serial,after=read(port)
                require(int(new_serial)>int(serial) and after!=state)
            except Exception:
                post("runner","lab-finish",[task["id"],ticket["lease"],"uncertain",""])
                raise
            post("runner","lab-finish",[task["id"],ticket["lease"],"verified" if port==8080 else "reverted",after])
            post("runner","lab-take",take,409)
            platform_pipe.report(after)
            print("PASS",adapter,operation,"serial",new_serial,"exact approval and verified state",flush=True)
        result=post("operator","history",[])
        require([t["state"] for t in result["tasks"]]==["verified","reverted"])
        require(sum(e["state"]=="approved" for e in result["audit"])==2)
        require(post("operator","incidents",[])["records"][0]["id"]==incident)
    finally:
        broker.terminate()
        broker.wait(timeout=5)
