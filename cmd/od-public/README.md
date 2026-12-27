# Public console candidate

Separate service. The public WASM site and private broker stay independent.
Each verified member owns a private workspace with named projects. An assigned
second account can approve only an exact device probe. No shared reports,
private broker, vault, admin or infrastructure write API. See the
[coverage and runner guide](../../docs/public-coverage.md).
The browser sends snapshots to the service, unlike offline WASM.

## Disposable verification
Use a new local PostgreSQL cluster only. The test removes throttle records
and expires challenges in that cluster. Run migrations 001.sql through 004.sql in order as the migration owner.
The disposable test login labowner must be able to SET ROLE od_web.
Set OD_TEMP_TEST to the exact string in main_test.go, PGPASSWORD via the
test environment, and OD_TEST_CHROME=1 with Python Playwright and local Chrome.
Run go test -count=1 -v ./cmd/od-public. Test mail goes to an ephemeral
file or channel. Chrome accepts the test server's ephemeral certificate only
in its temporary context. This does not test SMTP delivery or edge TLS.

## Before activating
* Build with go build ./cmd/od-public. Use a separate unprivileged service
  account without shell, Docker socket, broker or lab access. Only the local
  DB and approved mail relay may be reached. Bound memory and CPU.
* On a fresh private cluster, revoke PUBLIC database CONNECT/TEMP and
  grant CONNECT to the dedicated runtime login. Apply 001.sql once under a
  separate migration owner. Grant od_web to the inheriting runtime login,
  never superuser, database/schema owner, CREATEROLE or BYPASSRLS.
  Test row_security_active and cross-account reads using that login.
  RLS guards report rows against accidental query omissions. The service
  itself is trusted to set app.member from a valid session in each transaction.
* Use a restricted file outside the repo as the only argument. JSON fields
  DSN (local socket or verify-full), Origin (https://app.opsmith.ru),
  SMTP (implicit TLS host:465), Sender (approved @opsmith.ru only), User,
  Password, Cert and Key (private upstream TLS). Never copy actual values
  into this tree. Confirm relay authorization and delivery before opening.
* HTTPS listener binds 127.0.0.1:9444. Only route exact /console/,
  /console/ui.js and /console/api with unchanged URI, Host app.opsmith.ru,
  verified upstream certificate and X-OD-IP overwritten at a trusted proxy.
  Validate CDN source ranges first. Never pass arbitrary forwarding headers.
  Enforce rate limits at the edge, 32 KiB body limit, bypass caches,
  disable body/query logging and deny all other console paths.
  Do not publish broker or PostgreSQL ports. If the proxy is in a container,
  loopback is not shared. Resolve topology before enabling.
* Take a protected pg_dump -Fc and back up configuration separately.
  Restore into a fresh isolated database with roles provisioned, remove
  sessions/challenges, repeat isolation tests before routing.
  Stage the login link on both localized home pages only after tests pass.
  Validate nginx configuration before atomically switching and reloading.
  Roll back by restoring the prior static release and proxy config, checking
  nginx again and stopping the new service. Preserve the DB for recovery.
  No schema downgrade. No live restore, email or edge verification yet.
