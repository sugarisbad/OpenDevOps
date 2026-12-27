#!/usr/bin/env bash
set -euo pipefail
[[ "$RUNNER_ENVIRONMENT" == github-hosted && "$RUNNER_OS" == Linux ]]
export OD_UID="$(id -u)" OD_GID="$(id -g)" OD_HOME="$RUNNER_TEMP/od-private"
test ! -e "$OD_HOME"
CGO_ENABLED=0 go build -mod=readonly -o opendevops ./cmd/opendevops
setup(){ python3 scripts/platform_setup.py owner@example.invalid ./opendevops; }
setup
setup
stack(){ docker compose -f scripts/platform.compose.yml "$@"; }
stack --profile dev config -q
trap 'stack --profile dev down' EXIT
stack --profile dev up -d
probe(){
 for i in {1..30}; do
   if curl -fs --max-time 3 --cacert "$OD_HOME/config/crt" "https://127.0.0.1:8787/$1" >/dev/null; then return; fi
   sleep 2
 done
 stack logs broker
 exit 1
}
probe healthz
probe readyz
python3 - <<'PY'
import os,json,ssl,http.client,time,secrets,re
ctx=ssl.create_default_context(cafile=os.environ["OD_HOME"]+"/config/crt")
def account(expected,**fields):
    c=http.client.HTTPSConnection("127.0.0.1",8787,context=ctx,timeout=5)
    c.request("POST","/account",json.dumps(fields),{"Origin":"https://127.0.0.1:8787","Content-Type":"application/json","X-OD-Intent":"account"})
    r=c.getresponse()
    assert r.status==expected,r.status
    c.close()
def inbox(path):
    c=http.client.HTTPConnection("127.0.0.1",8025,timeout=4)
    c.request("GET","/api/v1/"+path)
    return json.load(c.getresponse())
account(202,action="register",email="owner@example.invalid")
for i in range(20):
    time.sleep(.5)
    mail=inbox("messages")["messages"]
    if mail:break
assert len(mail)==1
message=inbox("message/"+mail[0]["ID"])
token=re.search(r"https://127[.]0[.]0[.]1:8787/#confirm=([a-f0-9]{64})",message["Text"]).group(1)
for status in (204,400):
    account(status,action="confirm",token=token,password=secrets.token_hex(32))
print("PASS Mailpit implicit TLS, confirmation and replay refusal")
PY
python3 scripts/bootstrap_platform.py activate platform local demo test odapp odkeeper odworker owner@example.invalid | stack exec -T db psql -X -U postgres -d platform -v ON_ERROR_STOP=1 -c "SET ROLE odmigrate" -f -
stack restart broker
probe readyz
stack stop db
probe healthz
test "$(curl -s --max-time 5 --cacert "$OD_HOME/config/crt" -o /dev/null -w '%{http_code}' https://127.0.0.1:8787/readyz)" = 503
stack up -d db
stack restart broker
probe readyz
echo "PASS Compose TLS health, restart, DB loss and recovery"
