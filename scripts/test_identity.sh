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
admin psql -p 55432 -c "CREATE ROLE odkeeper NOLOGIN"
admin psql -p 55432 -d identity -v environment=test -v runtime=odapp -v custodian=odkeeper < scripts/002_platform.sql
export OD_TEST_DB="postgres://odapp:$pw@localhost:55432/identity?sslmode=verify-full" PGSSLROOTCERT="$d/crt"
go test ./internal/taskapi -count=1 -run '^TestIdentityPG$' -v
admin pg_dump -p 55432 -Fc identity > "$d/backup"
admin createdb -p 55432 restored
admin pg_restore -p 55432 -e -d restored < "$d/backup"
test "$(admin psql -p 55432 -At -d restored -c 'SELECT count(*) FROM od.users WHERE epoch>=4 AND allowed=false AND email='a@example.invalid'')" = 1
test "$(admin psql -p 55432 -At -d restored -c 'SELECT count(*) FROM od.memory')" = 1
test "$(admin psql -p 55432 -At -d restored -c 'SELECT count(*) FROM od.broker WHERE snapshot IS NOT NULL')" = 1
echo "PASS isolated PostgreSQL backup and restore"
