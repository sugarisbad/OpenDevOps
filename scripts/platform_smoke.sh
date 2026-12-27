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
trap 'stack down' EXIT
stack up -d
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
stack restart broker
probe readyz
stack stop db
probe healthz
test "$(curl -s --max-time 5 --cacert "$OD_HOME/config/crt" -o /dev/null -w '%{http_code}' https://127.0.0.1:8787/readyz)" = 503
stack up -d db
stack restart broker
probe readyz
echo "PASS Compose TLS health, restart, DB loss and recovery"
