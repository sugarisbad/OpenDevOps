# Operating OpenDevOps 3.1.0 · self-hosted preview

[English](operations.md) · [Русский](operations.ru.md) · [Linux Compose EN](manual.md#private-linux-compose-installation) · [Linux Compose RU](manual.ru.md#закрытая-установка-linux-compose) · [API client](../internal/taskapi/panel.js) · [Regional](regional.md)

## Pick the trust boundary

Use the public WASM console for sanitized local input. Its SRE and approval examples are simulations. The native CLI can invoke installed tools with your own permissions. The optional private panel talks to its own broker at a distinct HTTPS origin. It never needs access from the public site.

## First sign-in and roles

Follow the Compose steps in the manual. The archive contains setup scripts and migrations, not a running server. Check SHA256SUMS for the archive and binary. Use a fresh private directory, a dedicated Linux host and the dev mail profile only for synthetic accounts. Inventory the private files under OD_HOME before rotating certificates. The generated certificates expire after 90 days.

Register the initial invited address, open the local confirmation link, set a password, then run activate exactly once as the installation owner. A verified email alone grants no role. The admin invites members for 24 hours, assigns access and can suspend the scope. Use different identities for operator and approver. A viewer reads history. A runner is a separate machine identity. Sign out and test refusal after revocation. A peer switch opens another origin with its own database and authentication.

Passwords use Argon2id with an individual salt, 64 MiB, three passes and two lanes. The confirmation or recovery token is random and stored as a hash. Links expire in 15 minutes, with a 90-second resend delay. A generic 202 does not prove delivery. Check SMTP TLS, sender and invitations without copying links into logs. Password sessions last 15 minutes. Keep the Secure, HttpOnly, SameSite=Strict cookie in the browser. External OIDC is an alternative preview configuration.

## Operator API

The embedded client is the reference for this preview. GET /epoch supplies the broker boot ID. POST /account takes same-origin JSON with X-OD-Intent set to account. Actions are register, reset, confirm and login. Never put a password or bearer token in a query string. The confirmation fragment is consumed by the panel.

Use POST /v1/demo/OP with application/json, exact Origin and an X-Request-ID of BOOT.unixSeconds.32LowercaseHex. Use a new random suffix each time. The broker checks a 30-second clock window for protected operations. Replace demo with the authenticated project. These are example array bodies, not shell commands.

| OP | JSON | Result |
|---|---|---|
| history | `[]` | Tasks, role, audit, workspace |
| investigate | `["rules","rules","discard"]` | One server-side read, no memory write |
| investigate | `["pilot","local","remember"]` | Requires profile pilot and Memory |
| incidents | `[]` | Own advisory records |
| sre | `[]` | Saved events and current frame |
| trace | `[]` | Signed release evidence and offline inventory |
| report | `[]` | Post-rollout observations |
| logout | `[]` | End session |

A 403 requires a fresh access check. On 409 refresh evidence and review the current task. On 429 wait. On 503 check readiness and storage. After a disconnect read history before deciding whether to submit again. Never replay approval or execution requests blindly.

## Investigate a 502

Place target, incident.log and followup.log under the broker review root for the project. target must match Environment. Start with rules and compare both samples. Model review receives only rule IDs with a fixed prompt. Hosted profiles require fresh consent. The local Qwen pilot found no gain over rules. Saving history is optional, capped at 32 records per actor and pruned on access after 30 days. Export and clear apply to that history only.

Supply sre.json and sre-frame.json from a trusted collector. Distinguish missing metrics from recovery. In the disposable kind harness the gateway sees 502, a separate approver reviews the exact probe change, the runner verifies fresh state and the gateway sees 200. A separately approved reversal deliberately restores 502. The test drives both roles. Production execution is disabled. Signed CI evidence does not establish a healthy service. Check workload, digest, revision and endpoints in the report.

## Vault and recovery

Compose leaves odkeeper and odworker without login. Provision isolated roles and a separate trusted worker only when required. Build od-vault from the matching source tag. The web role must not access plaintext. Keep the custodian URI and a 32-byte random hex key outside the database and the web container, each in its own protected file. Rotate only after a verified backup. The following read-only example checks a previously stored entry.

```sh
go build ./cmd/od-vault
./od-vault check local demo test registry /private/keeper-uri /private/key
```

Stop writers, preserve roles and key generations, and use pg_dump -Fc for an encrypted-at-rest backup. Archive the journal, identity settings, evidence, TLS material and any external audit checkpoint separately. Restore to an isolated empty cluster with matching roles using pg_restore -e. Confirm od.scope version 5 and exact tenant, project and environment. Check rotated vault access, revoked memberships and the audit chain. Invalidate restored links and revalidate access before reopening. A privileged rewrite needs an independent audit witness.

Only one active broker may hold the database lease. A second broker must fail. After database loss, expect /readyz to fail even if /healthz succeeds. Restart the broker after connectivity returns. Never remove a journal lock until the previous writer is proven stopped. Restore matching files for a binary rollback. No automatic schema downgrade or HA failover.


## Investigating a refusal

| Symptom | Check | Stop condition |
|---|---|---|
| Only demo data appears | Open the installed private origin and sign in with the assigned role | Never enter keys at app.opsmith.ru |
| Email missing | Invite lifetime, address, CA, SMTP and resend interval | Keep mail bodies out of logs |
| Empty investigation | target file, directory read access and freshness of both samples | Never substitute previous history for missing evidence |
| Approval refused | Actor, project, expiry, plan hash, state and pinned target | Drift requires a fresh plan and independent approval |
| Expired task after restart | History, audit and observed runner state | Recheck before requesting any new action |
