"""Only imported by test_locked_plan in a disposable networkless container."""
import json
import os
import socket
import uuid
import zipfile
from approved_local import approved_cycle, require, reject, sha


def exercise_local(binary, tool, work, run, approved_lock, provider):
    require(os.getenv("OD_LOCAL_LAB") == "disposable-only" and os.getuid() != 0)
    require({n for _, n in socket.if_nameindex()} == {"lo"} and tool in ("terraform", "tofu"))
    main, lock, state, plan = (work / n for n in ("main.tf", ".terraform.lock.hcl", "sandbox.tfstate", "approved.bin"))
    header = main.read_text().split('resource "random_id"')[0]
    require('backend "local"' in header and provider in header)
    lineage, identity = str(uuid.uuid4()), str(uuid.uuid4())
    builtin = 'provider["terraform.io/builtin/terraform"]'
    number = dict(type="number", value=8081)
    attrs = dict(id=identity, input=number, output=number, triggers_replace=None)
    resource = dict(mode="managed", type="terraform_data", name="probe", provider=builtin,
                    instances=[dict(schema_version=0, attributes=attrs, sensitive_attributes=[])])
    initial = dict(version=4, terraform_version="1.0.0", serial=7, lineage=lineage, outputs={}, resources=[resource])
    state.write_text(json.dumps(initial))

    def read(port):
        raw = state.read_bytes()
        data = json.loads(raw)
        require(data["lineage"] == lineage and data["serial"] >= 7 and not data["outputs"])
        item, = data["resources"]
        require(item["type"] == "terraform_data" and item["name"] == "probe" and item["provider"] == builtin)
        instance, = item["instances"]
        a = instance["attributes"]
        require(a["id"] == identity and a["input"] == a["output"] == dict(type="number", value=port))
        return str(data["serial"]), sha(raw)

    def config(port):
        require(port in (8080, 8081))
        return (header + 'resource "terraform_data" "probe" {\n  input = %d\n}\n' % port).encode()

    def pins():
        return [(str(p.relative_to(work)), sha(p.read_bytes())) for p in sorted(work.rglob("*"))
                if p.is_file() and (p.name in (tool, "tools.rc") or ".terraform" in p.parts)]
    trusted = pins()

    def source(port):
        require(not any(p.is_symlink() for p in work.rglob("*")))
        require([p for p in work.iterdir() if p.name.endswith((".tf", ".tf.json", ".tofu", ".tofu.json", ".tfvars", ".tfvars.json"))] == [main])
        require(main.read_bytes() == config(port) and lock.read_bytes() == approved_lock and pins() == trusted)
        return sha(main.read_bytes() + approved_lock + json.dumps(trusted).encode())

    def check(port, src, digest):
        require(source(port) == src and sha(plan.read_bytes()) == digest)

    def validate(change, port):
        require(change["actions"] == ["update"] and change["before"]["input"] == 16161-port
                and change["after"]["input"] == port and change["before"]["id"] == identity
                and change["after"]["id"] == identity)

    def prepare(port):
        main.write_bytes(config(port))
        src = source(port)
        run("validate", "-no-color")
        run("plan", "-input=false", "-refresh=false", "-no-color", "-out=approved.bin")
        digest = sha(plan.read_bytes())
        with zipfile.ZipFile(plan) as archive:
            previous = json.loads(archive.read("tfstate"))
        require(previous["lineage"] == lineage and str(previous["serial"]) == read(16161-port)[0])
        item, = json.loads(run("show", "-json", "approved.bin"))["resource_changes"]
        require(item["address"] == "terraform_data.probe" and item["provider_name"] == "terraform.io/builtin/terraform")
        validate(item["change"], port)
        for actions in (["delete"], ["delete", "create"], ["create", "delete"]):
            reject(lambda: validate({"actions": actions}, port))
        for path in (lock, main, plan):
            saved = path.read_bytes()
            path.write_bytes(saved + b' provisioner "local-exec" {}')
            reject(lambda: check(port, src, digest))
            path.write_bytes(saved)
        check(port, src, digest)
        if (binary.parent / "od-runner").exists():
            import subprocess
            env=dict(OD_LOCAL_LAB="disposable-only",OD_PLAN_SHA=digest,OD_TOOL_SHA=sha((work/tool).read_bytes()))
            probe=subprocess.check_output([binary.parent/"od-runner","collect","opentofu" if tool=="tofu" else tool],cwd=work,env=env,timeout=35)
            require(b"update=1 delete=0 replace=0" in probe)
            print("COLLECT",probe.decode().strip())
        return src, digest

    def apply(port):
        run("apply", "-input=false", "-no-color", "approved.bin")
        print("READBACK",tool,port,"serial",read(port)[0])
        run("plan", "-input=false", "-no-color", "-detailed-exitcode")

    state.write_text(json.dumps(initial | {"lineage": str(uuid.uuid4())}))
    reject(lambda: read(8081))
    state.write_text(json.dumps(initial))
    approved_cycle(binary, work, tool, lineage, identity, read, prepare, check, apply)
