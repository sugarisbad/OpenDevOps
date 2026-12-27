#!/usr/bin/env bash
# GitHub-hosted disposable Ubuntu only. Never use an existing cluster.
set -euo pipefail
[[ "$GITHUB_ACTIONS" == true && "$RUNNER_ENVIRONMENT" == github-hosted ]]
d=$(mktemp -d)
v=$(ls /usr/lib/postgresql | sort -V | tail -1)
sudo pg_createcluster "$v" odidentity -p 55432 --start-conf=manual
trap 'sudo pg_dropcluster --stop "$v" odidentity' EXIT
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=localhost -addext subjectAltName=DNS:localhost -keyout "$d/key" -out "$d/crt" 2>/dev/null
dir="/var/lib/postgresql/$v/odidentity"
sudo install -o postgres -m 600 "$d/key" "$dir/od.key"
sudo install -o postgres -m 600 "$d/crt" "$dir/od.crt"
sudo pg_conftool "$v" odidentity set ssl on
sudo pg_conftool "$v" odidentity set ssl_cert_file "$dir/od.crt"
sudo pg_conftool "$v" odidentity set ssl_key_file "$dir/od.key"
sudo pg_ctlcluster "$v" odidentity start
admin(){ sudo -u postgres "$@" ; }
pw=$(openssl rand -hex 24)
echo "::add-mask::$pw"
admin psql -p 55432 -v ON_ERROR_STOP=1 <<<"CREATE ROLE odapp LOGIN PASSWORD '$pw'; CREATE DATABASE identity;"
admin psql -p 55432 -d identity -v tenant=local -v project=demo -v runtime=odapp < scripts/001_identity.sql
keeper=$(openssl rand -hex 24)
echo "::add-mask::$keeper"
admin psql -p 55432 -v ON_ERROR_STOP=1 <<<"CREATE ROLE odkeeper LOGIN PASSWORD '$keeper';"
admin psql -p 55432 -d identity -v environment=test -v runtime=odapp -v custodian=odkeeper < scripts/002_platform.sql
admin psql -p 55432 -d identity -v runtime=odapp < scripts/003_access.sql
export OD_TEST_DB="postgres://odapp:$pw@localhost:55432/identity?sslmode=verify-full" PGSSLROOTCERT="$d/crt"
umask 077
go build -o "$d/vault" ./cmd/od-vault
openssl rand -hex 32 > "$d/old"
openssl rand -hex 32 > "$d/new"
echo "postgres://odkeeper:$keeper@localhost:55432/identity?sslmode=verify-full" > "$d/uri"
worker=$(openssl rand -hex 24)
echo "::add-mask::$worker"
admin psql -p 55432 -v ON_ERROR_STOP=1 <<<"CREATE ROLE odworker LOGIN PASSWORD '$worker';"
admin psql -p 55432 -d identity -v worker=odworker < scripts/004_worker.sql
admin psql -p 55432 -d identity -v worker=odworker < scripts/005_dispatch.sql
echo "postgres://odworker:$worker@localhost:55432/identity?sslmode=verify-full" > "$d/worker"
python3 -m venv "$d/env"
"$d/env/bin/pip" install --disable-pip-version-check 'ansible-core==2.18.12'
peer=$(openssl rand -hex 24)
echo "::add-mask::$peer"
admin psql -p 55432 -v ON_ERROR_STOP=1 <<<"CREATE ROLE odpeer LOGIN PASSWORD '$peer'; CREATE ROLE peerkeeper NOLOGIN; CREATE ROLE peerworker NOLOGIN; CREATE DATABASE peerdb;"
python3 scripts/bootstrap_platform.py init peerdb local second staging odpeer peerkeeper peerworker admin@example.invalid | admin psql -X -p 55432 -d peerdb
if python3 scripts/bootstrap_platform.py init peerdb local second staging odpeer peerkeeper peerworker admin@example.invalid | admin psql -X -p 55432 -d peerdb 2>/dev/null; then exit 1; fi
export OD_TEST_PEER="postgres://odpeer:$peer@localhost:55432/peerdb?sslmode=verify-full"
if [[ ( "${GITHUB_REF:-}" == refs/heads/develop/platform || "${GITHUB_REF:-}" == refs/heads/main ) && "${OD_TEST_PROBE:-}" != disposable-only ]]; then
  source scripts/panel_model.sh
fi
OD_TEST_LAB="$d" go test -race ./internal/taskapi -count=1 -run '^TestIdentityPG$' -v
vault(){ "$d/vault" "$1" local demo test example "$d/uri" "$d/$2" ; }
marker=$(openssl rand -hex 28)
printf %s "$marker" | vault put old
vault check old
if vault check new 2>/dev/null; then exit 1; fi
if "$d/vault" check local demo other example "$d/uri" "$d/old" 2>/dev/null; then exit 1; fi
"$d/vault" rotate local demo test example "$d/uri" "$d/old" "$d/new"
admin pg_dump -p 55432 -Fc identity > "$d/backup"
admin pg_dump -p 55432 -t od.secrets identity > "$d/plain"
if grep -Fq "$marker" "$d/plain" || grep -Fq "$(printf %s "$marker" | od -An -tx1 | tr -d '[:space:]')" "$d/plain"; then exit 1; fi
sudo pg_createcluster "$v" odrestore -p 55433 --start-conf=manual
trap 'sudo pg_dropcluster --stop "$v" odrestore; sudo pg_dropcluster --stop "$v" odidentity' EXIT
dir="/var/lib/postgresql/$v/odrestore"
sudo install -o postgres -m 600 "$d/key" "$dir/od.key"
sudo install -o postgres -m 600 "$d/crt" "$dir/od.crt"
sudo pg_conftool "$v" odrestore set ssl on
sudo pg_conftool "$v" odrestore set ssl_cert_file "$dir/od.crt"
sudo pg_conftool "$v" odrestore set ssl_key_file "$dir/od.key"
sudo pg_ctlcluster "$v" odrestore start
admin psql -p 55433 -v ON_ERROR_STOP=1 <<<"CREATE ROLE odworker NOLOGIN; CREATE ROLE odapp NOLOGIN; CREATE ROLE odkeeper LOGIN PASSWORD '$keeper'; CREATE DATABASE restored;"
admin pg_restore -p 55433 -e -d restored < "$d/backup"
echo "postgres://odkeeper:$keeper@localhost:55433/restored?sslmode=verify-full" > "$d/uri"
vault check new
if vault check old 2>/dev/null; then exit 1; fi
test "$(admin psql -p 55433 -At -d restored -c "SELECT count(*) FROM od.users WHERE epoch>=4 AND allowed=false AND email='a@example.invalid'")" = 1
test "$(admin psql -p 55433 -At -d restored -c 'SELECT count(*) FROM od.memory')" = 1
test "$(admin psql -p 55433 -At -d restored -c 'SELECT count(*) FROM od.broker WHERE snapshot IS NOT NULL')" = 1
echo "PASS isolated PostgreSQL backup and restore, key rotation and scope refusal"
