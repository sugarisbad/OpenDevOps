"""Disposable Windows test fixture. No user configurations, credentials or external providers."""
import ctypes
import platform_pipe
import os
import json
import uuid
import subprocess
import tempfile
import zipfile
from pathlib import Path
from approved_local import _fixture_cycle, require, sha

def exercise():
    require(os.getenv('OD_PANEL_REQUIRED')=='1')
    require(__debug__ and os.name == 'nt' and not ctypes.windll.shell32.IsUserAnAdmin())
    root = Path(__file__).resolve().parents[1]
    binary = root / 'dist/opendevops.exe'
    terraform = root / 'dist/native/terraform.exe'
    pinned = '2df340201e06986236e0a4f93d00e41ff1d2e819d2e153c70d16f55ea87a5151'
    with tempfile.TemporaryDirectory(prefix='od-test-') as name:
        work = Path(name)
        env = dict(SystemRoot=os.environ['SystemRoot'], TEMP=name, TMP=name, HOME=name,
                   APPDATA=name, USERPROFILE=name, CHECKPOINT_DISABLE='1', TF_IN_AUTOMATION='1',
                   TF_CLI_CONFIG_FILE=str(work/'tools.rc'))
        (work/'tools.rc').write_text('disable_checkpoint = true\n')
        main, plan, state = (work/n for n in ('main.tf','approved.bin','terraform.tfstate'))
        def run(*args):
            require(sha(terraform.read_bytes()) == pinned)
            result = subprocess.run([terraform,*args], cwd=name,env=env,timeout=18,capture_output=True)
            if result.returncode:
                raise RuntimeError('failed '+args[0])
            return result.stdout
        def config(port):
            require(port in (8080,8081))
            return ('resource "terraform_data" "probe" {\n  input = %d\n}\n'%port).encode()
        main.write_bytes(config(8081))
        print('native',json.loads(run('version','-json'))['terraform_version'],flush=True)
        run('init','-backend=false','-input=false','-no-color')
        run('apply','-auto-approve','-input=false','-no-color')
        first=json.loads(state.read_bytes())
        scope=first['lineage']
        identity=first['resources'][0]['instances'][0]['attributes']['id']
        def read(port):
            data=state.read_bytes()
            v=json.loads(data)
            require(v['lineage']==scope and not v['outputs'])
            r,=v['resources']
            require(r['type']=='terraform_data' and r['name']=='probe' and r['provider']=='provider["terraform.io/builtin/terraform"]')
            i,=r['instances']
            a=i['attributes']
            require(a['id']==identity and a['input']==a['output']==dict(type='number',value=port))
            return str(v['serial']),sha(data)
        def check(port,src,digest):
            require(not any(p.is_symlink() or p.is_junction() for p in work.iterdir()))
            require([p for p in work.iterdir() if p.name.endswith(('.tf','.tf.json','.tfvars','.tfvars.json'))]==[main])
            require(main.read_bytes()==config(port) and sha(main.read_bytes())==src and sha(plan.read_bytes())==digest)
        def prepare(port):
            main.write_bytes(config(port))
            run('plan','-input=false','-refresh=false','-no-color','-out=approved.bin')
            src,digest=sha(main.read_bytes()),sha(plan.read_bytes())
            with zipfile.ZipFile(plan) as archive:
                old=json.loads(archive.read('tfstate'))
            require(old['lineage']==scope and str(old['serial'])==read(16161-port)[0])
            r,=json.loads(run('show','-json','approved.bin'))['resource_changes']
            c=r['change']
            require(r['address']=='terraform_data.probe' and r['provider_name']=='terraform.io/builtin/terraform')
            require(c['actions']==['update'] and c['before']['id']==c['after']['id']==identity and c['before']['input']==16161-port and c['after']['input']==port)
            check(port,src,digest)
            return src,digest
        def apply(port):
            run('apply','-input=false','-no-color','approved.bin')
            serial,_=read(port)
            run('plan','-input=false','-no-color','-detailed-exitcode')
            print('READBACK',port,'serial',serial,flush=True)
        require(read(8081))
        _fixture_cycle(binary,work,'terraform',scope,identity,read,prepare,check,apply)
def interactive():
    """Only frames cross the runner pipe. The operator confirms on the console."""
    import sys
    require(len(sys.argv)==1 and sys.stdin.isatty() and os.name=='nt')
    runner=Path(__file__).resolve().parents[1]/'dist/od-runner.exe'
    require(runner.is_file() and not runner.is_symlink())
    proc=None
    def gate(args):
        nonlocal proc
        require(proc is None and args[0] in ('repair','rollback') and args[6]=='terraform')
        proc=subprocess.Popen([runner,'bridge'],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
        proc.stdin.write('OD_REQUEST '+json.dumps(args,separators=(',',':'))+'\n')
        proc.stdin.flush()
        require(proc.stdout.readline(32).strip()=='authorized')
    def report(digest):
        nonlocal proc
        proc.stdin.write('OD_RESULT '+digest+'\n')
        proc.stdin.flush()
        require(proc.stdout.readline(32).strip()=='recorded')
        require(proc.wait(timeout=10)==0)
        print('readback='+digest,flush=True)
        proc=None
    platform_pipe.gate=gate
    platform_pipe.report=report
    os.environ['OD_PANEL_REQUIRED']='1'
    try:
        exercise()
    finally:
        if proc is not None and proc.poll() is None:
            proc.kill()
            proc.wait()

if __name__=='__main__':
    interactive()
