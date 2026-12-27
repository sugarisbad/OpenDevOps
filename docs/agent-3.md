# OpenDevOps 3.0 development plan

Released as [v3.0.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.0.0) from 864def5. This document records the development plan and its test boundaries.

## Architecture and trust boundaries

A request selects a fixed goal and input scope. A deterministic planner creates a finite list of typed checks. The executor consumes one budget unit per check, validates policy and deadline, then records evidence. A model can choose between existing catalog IDs only. It cannot set arguments, paths, hosts, shell commands, permissions, success or approval. Untrusted logs, file names and resource identifiers stay outside the model. An independent verifier compares subsequent evidence. Missing or contradictory signals lead to a clarification request. The journal is part of the result and contains no raw input. Browser WASM shares the pure engine and has no live adapters.

Use the existing analysis catalog, advisor boundary, project memory, task broker and change approval components. Keep evidence source, observation time, provenance and uncertainty explicit. Future write intents must cross the independent approval boundary. Bind actor, project, environment, exact diff, artifact, preconditions, expiry and one-use nonce. Recheck drift immediately before execution. Rollback is a separate authorized operation. Never execute model text.

## Milestones and exit tests

1. **Bounded investigation.** Start with user-supplied incident snapshots. Diagnose, prioritize, inspect the catalog, request more evidence or compare a second observation. Reproduce on CLI and WASM. Assert bounded calls and retries, denial, cancellation, injection isolation, no secret echo, deterministic fallback and refusal to claim recovery from missing evidence.
2. **Project memory.** Add opt-in redacted investigation history to the existing project store. Scope by repository, environment and actor. Exercise restart, expiry, forget, corruption, concurrent updates and cross-project denial. Keep history advisory and invalidate stale evidence.
3. **Controlled changes.** Connect proposals to isolated Git worktrees and existing approvals. Start with disposable kind, then Helm, Compose, Terraform/OpenTofu and Ansible fixtures. Demonstrate dry-run, independent review, drift refusal, failed health check and separately approved recovery. No autonomous production apply.
4. **Russian infrastructure.** Associate GitFlic, GitVerse and SourceCraft runs with signed artifacts and scoped YC, Selectel, VK, Cloud.ru, MWS and Timeweb exports. Require documented contracts, pagination, project isolation, IAM and rate-limit tests. Keep hosted checks deferred by owner decision. Label unsupported and fixture-only adapters.
5. **Operator web app.** Show the same plan, evidence, uncertainty and cancellation in RU/EN. Offline by default. For connected mode test authorization, expiry, reconnect, CSRF, replay, isolation and mobile controls. No browser token persistence.
6. **Model quality.** Compare local inference and explicitly enabled Russian providers against the same deterministic baseline. Freeze blind cases first. Report correct diagnoses, abstentions, dangerous false positives, latency and token cost. Never silently switch providers or send raw evidence.
7. **Operational monitoring.** Correlate Alertmanager, Loki, Prometheus and rollout evidence. Exercise delayed events, duplicate suppression, bounded schedules, silence and emergency stop on isolated runners. External notifications require separate permission.
8. **Teams and release.** Test tenant isolation, SSO role mapping, revocation, separation of duties, audit export and restore. Publish a migration guide and verify v2 callers, schema compatibility and a deliberate Go module version transition.

## Release decision

Record commit and job links per milestone. Require clean vet, tests, race, native Linux/Windows/macOS and ARM, disposable integration tests, browser parity, signed artifact verification, package upgrades and rollback on the final SHA. Review security, privacy, preview exclusions and migration risks. No release while required tests are red, cancelled or queued. Deferred hosted coverage is never counted as passed.

## Progress

- Plan published at 10a8aee.
- Stage 1 snapshot loop implemented. Windows CLI, 11 Go packages, vet, Chrome WASM and broker regression passed locally. Ranking exercised through loopback HTTP simulation only. No live inference or infrastructure claims. Stage 2 follows below.
- Stage 2 storage ec2a77d and connected history. Verified local restart across CLI processes, four scope axes, concurrency, retention, migration, tamper and conflict rejection, API nonce and role checks, Chrome RU/EN and disconnect clearing. Stage 3 follows below.
- Stage 3 kind pilot implemented from e0dd2fc. Local broker negatives and RU/EN Chrome approval exercised. Require successful Observe jobs on both architectures for the final revision. The first run saw an empty EndpointSlice during reversal. The new check waits for a matching replacement Pod and explicit negative readiness. [Both native kind runs at c79bc6b](https://github.com/sugarisbad/OpenDevOps/actions/runs/52019057347) verified HTTP 200, a counter of 2 and separately approved reversal. Memory now serializes local contenders before acquiring its interprocess lock.

- Stage 3 extensions at 01ae03d and 6613aeb add isolated Helm and Compose cycles. See the [first combined integration run](https://github.com/sugarisbad/OpenDevOps/actions/runs/52021165108). Require the same checks after switching Helm history to ConfigMaps.

## Stage 1 operator guide

Use the v3.0.0 binary or build with Go 1.26+. The browser runs only the supported WASM subset.

~~~sh
go build -o ./opendevops ./cmd/opendevops
printf 'CrashLoopBackOff ImagePullBackOff\n---followup---\nCrashLoopBackOff\n' | ./opendevops agent investigate
./opendevops agent investigate --budget 1 < examples/rollout.log
python scripts/build_web.py
python -m http.server 41873 --bind 127.0.0.1 --directory dist/web
~~~

Open /cli/ or /en/cli/ on the local server. Attach two incident logs in order and run `agent investigate f1 f2`. A single log is also accepted. WASM runs without network access. The CLI treats an exact line `---followup---` as the separator. Input is untrusted. Explicitly verify the project, time order and independence of the observations yourself. A pasted duplicate can repeat the same signal. Evidence refers to each input by role and line number only.

The engine plans diagnosis, optional advisory ranking, catalog lookup and verification. The JSON journal records actual steps. `persistent` means the selected signal occurs in both supplied inputs. `clarify` requests missing data or a service health check. Neither proves root cause, current health or recovery. Exit 0 means investigation completed, 1 means stopped or output failure, 2 means invalid invocation or oversized input. No journal file is persisted automatically.

Optional local ranking requires explicit consent and an already running loopback OpenAI-compatible endpoint, for example `agent investigate --allow-local --local http://127.0.0.1:11434/v1 --model demo` with an installed model name. For 2–10 distinct findings, the adapter sends catalog IDs and static titles only. Only a supplied ID can change priority. A rejected response falls back to first match. A transport failure can retry once if budget remains. Never silently switch providers. No real model is required for tests.

Limits are 64 KiB, 1024 newline characters, five steps by default, one second per ranking request, 32 requested output tokens per attempt and five seconds of cooperative investigation time after stdin is received. No shell, writes, credential access, live cluster queries or automatic rollback. To reproduce the controls run `go test ./internal/analysis ./cmd/opendevops -run 'TestAgentLocalBoundary|TestInvestigationLimits'` and `node scripts/test_web_cli.mjs` after the web build.

Для проверки в локальной веб-консоли приложите два лога и выполните `agent investigate f1 f2`. Повторение признака в двух файлах не подтверждает причину сбоя. Если данных мало, агент запросит следующий снимок или проверку сервиса. Модель включается только явно в нативном CLI.

## Stage 2 local investigation memory

Disabled by default. Supply these variables to the specific process from a trusted launcher. Use an existing private absolute directory outside the repository and web root (0700 or an equivalent restricted ACL). Supply a fresh random 32-byte key as 64 hexadecimal characters from a secret store and keep it stable across restarts. Never put it in command arguments, browser storage, shell history or the history directory.

| Variable | Binding |
|---|---|
| OPENDEVOPS_MEMORY_DIR | Dedicated private directory |
| OPENDEVOPS_MEMORY_KEY | HMAC key for this deployment |
| OPENDEVOPS_MEMORY_TENANT | Tenant slug fixed by the operator |
| OPENDEVOPS_MEMORY_ENV | Environment slug fixed by the operator |
| OPENDEVOPS_MEMORY_PROJECT | CLI project slug bound to a single repository |
| OPENDEVOPS_MEMORY_ACTOR | CLI operator slug |

Slugs begin with a lowercase ASCII letter, followed by up to 31 lowercase letters, digits or hyphens. Use separate service accounts, directories and keys for mutually untrusted tenants. Local CLI scope is a namespace chosen by the trusted OS user. It cannot authenticate different users sharing that account.

~~~sh
opendevops agent investigate --remember < examples/rollout.log
opendevops agent memory history
opendevops agent memory export
opendevops agent memory confirm ID resolved
opendevops agent memory forget ID
~~~

Replace ID with the returned memory_id. Export writes JSON to stdout. Keep exports private. Confirm only after checking the service independently. An operator can report resolved or unresolved once within 24 hours. This is a human statement, never machine-verified recovery, a performed fix, an authorization or model input. The observation and recommendation remain unchanged. Actions are diagnostic steps. Only a count of recent same-rule records is appended after the new investigation. Old outcomes never influence planning.

The connected [task panel](manual.md) reads history via authenticated POST /v1/PROJECT/incidents with an empty JSON array and the existing request nonce. Set the first four variables on the local broker. The project comes from the authenticated route and actor from the named operator account. Other roles, unnamed operators, replay and client-selected scope arguments are refused. Use the history button after login. Persistence, confirmation and deletion are CLI-only. Standalone WASM does not access this store.

History stores catalog IDs, line references, fixed result codes and timestamps. No raw logs, paths or free-form notes. Each scope keeps the newest 32 records for up to 30 days with pruning on next access. Reads mark records stale after one day. HMAC-SHA256 covers scope and canonical payload. Authenticated v1 migration drops unverified outcomes. Unsigned inventories from the v2 project store remain separate. Writers serialize with readers using a bounded directory lock and replace a synced temporary file. After a crash inspect any leftover lock or .new file offline with all processes stopped. Do not replace corrupted history automatically.

Integrity does not provide encryption, protection against a privileged key holder, deletion detection or detection of replay of an entire older valid file. Deletion cannot retract exports or backups. External identity, independent timestamps and rollback-resistant storage remain outside this local trust boundary.

Память включается только через `--remember`. В отдельном процессе можно открыть историю, экспортировать её, подтвердить результат вручную или удалить запись. Панель доступна именованному оператору своего проекта. История не служит доказательством текущего состояния и не разрешает изменения.

## Stage 3 disposable readiness correction

The native CLI is read-only. `agent lab-plan repair INCIDENT_ID < deployment.json` prints the fixed od-probe Deployment api readiness HTTP port diff, namespace label, object UID, resourceVersion and SHA-256 of the exact export. Use the ID of a remembered CTR002 investigation. A supplied ID is a correlation reference only. It confers no permission. Same-named exports are untrusted until the fixture runner checks the namespace UID, target UID and bytes against its own cluster.

Only [the test harness](../scripts/test_kind_probe.py) executes a patch. It requires the explicit disposable-only setting, hosted GitHub Actions, a dedicated loopback kind API mapped to the fixture node and creation of a new namespace. No installable write command. No default kubeconfig. No customer credentials. The test creates one scratch image Deployment with a broken port 8081 and a Service. It obtains the readiness failure event and writes a redacted incident. The repair switches to 8080. After the repair, reverting to the known broken fixture is intentional and confined to the test cluster.

1. Compare server-side dry-run output to the exact projected spec. The operator submits a typed proposal to the journaled demo broker. The approval binds its ID, project, actor, direction, scope, diff, incident and snapshot. The connected RU/EN panel displays this information and provides a named approver control. Browser approval alone cannot execute anything.
2. Require separate named operator, approver and runner tokens. The CI harness simulates these principals in one process. This demonstrates enforcement of role boundaries, not independent human identity. Never use these synthetic credentials outside CI.
3. Re-read the complete object and namespace. Check the one-minute deadline and atomically consume the approval once. Cancellation is effective until consumption. Apply only the fixed JSON Patch with atomic UID, resourceVersion and previous-value tests. No replays or automatic retry after an uncertain result.
4. Verify observed generation, readiness, HTTP 200 and a positive application request counter. Reject changes to the post-state. A separate rollback proposal requires the previously verified post-state digest and incident. Verify the replacement Pod's failure event and explicit unready EndpointSlice. Empty endpoints are inconclusive. Preserve broker audit events and correlate via task and incident ID. Do not mark the memory entry resolved automatically.
5. Negative cases cover wrong namespace/UID, stale snapshot, conflict, initiator self-approval, cancellation, expiry, uncertain completion and replay. Run `go test ./internal/taskapi -run TestLabScope` and the branch Observe integration workflow. The lab is single-run and approvals do not survive a broker restart.

### Helm and Compose lab adapters

Only the [disposable harness](../scripts/test_probe_adapters.py) owns these executors. Never pass project charts, Compose files or production credentials. The [kind driver](../scripts/test_kind_probe.py) checks runner, namespace creation, context and API port before starting. The three roles are test identities controlled by CI. The connected task panel displays direction, actor, deadline, source and render hashes, revision, incident, target fingerprint and exact port change in both languages.

The command `opendevops agent lab-adapter < evidence.json` projects an untrusted JSON string array locally. In order, supply repair or rollback, scope UUID, object UUID, resource version, state SHA-256, remembered incident ID, helm or compose, revision, source SHA-256 and render SHA-256. The broker reconstructs this fixed shape on proposal. Neither the projection nor an approval authorizes an external executor. The fixture computes evidence itself and compares the broker response with its own plan. It rechecks before and after one-use consumption. A failed postcheck is uncertain and never causes automatic reversal.

- **Helm.** A fresh od-helm namespace, release api, generated chart with exactly one Deployment. No hooks, dependencies, plugins, supplied values or Secret payloads. Helm uses ConfigMaps in this test namespace. Require exact rendered object, server dry-run, current manifest, namespace UID, Deployment UID, resourceVersion and Helm revision. An upgrade fixes only the probe port. A second separately approved upgrade restores the original chart value. Check HTTP and the application's request counter after repair and an actual replacement Pod failure event on reversal.
- **Compose.** Fresh odcompose project and random scope labels. Feed exact JSON by stdin. No external network, environment interpolation, host mounts, privileged mode, builds, pulls or user commands. The locally built image ID and live container fingerprint are checked. Revision is the fixture's monotonic counter. Validate normalized config and Compose dry-run. Recreate only api with the fixed healthcheck argument. Require Docker healthy and an in-container HTTP and counter check. Reversal deliberately restores unhealthy while the application can still answer HTTP.
- **Limits.** Helm and Compose CLIs lack an atomic compare-and-swap across all affected resources. Only run these in an exclusive lab with one writer. History is scoped to this disposable broker and correlated by remembered incident ID. Synthetic local metrics are not a production SLO. No production executor or arbitrary manifest support.

В одноразовой лаборатории проверяются только заданные параметры проб. Веб-панель показывает ревизию, хеши и направление изменения. Отдельное согласование обратной операции обязательно. Доступа к рабочей инфраструктуре эти команды не дают.

### Local adapter acceptance tests

- Terraform/OpenTofu — use a pinned local provider, offline lockfile and local state. Permit one fixture attribute change only. Reject replacement, delete, changed serial or lineage. Bind any future apply to exact saved plan bytes.
- Ansible — localhost-only inventory in a disposable filesystem. Allow one reviewed file module task. Require lint, check and diff, reject dynamic includes, shell, plugins and delegation. Check idempotence and independently approve restore.

On a push to develop/3.0 check the Linux CI log for repair and rollback PASS lines for terraform, tofu and ansible separately. scripts/approved_local.py uses three distinct test principals controlled by one process. This tests role separation, not independent human consent. Each incident links optional investigation memory to task history and journal. Stop on uncertainty and discard the fixture. No automatic retries.

scripts/test_local_iac.py runs without external networking. Only the built-in terraform_data.probe input changes. The pinned random provider exercises lock verification only. scripts/test_local_ansible.py checks a fixed local copy and replays it expecting zero changes. The harness trusts its private temporary directory, CI tools and host. No untrusted worktrees, concurrent local attackers or remote hosts are supported. CLI and panel review cannot execute these scripts.

Этап 3 ограничен одноразовыми стендами. Проверяйте обе операции каждого инструмента по журналу Linux CI. Один сценарий имитирует три разные роли. Боевой доступ и независимое подтверждение человеком не проверялись. Этап 4 начинается со сверки проекта, запуска и коммита российских Git-платформ с подписанным OCI-артефактом и экспортом целевого окружения.

В панели согласования показаны точный объект, направление, порт, UID, версия и хеш снимка. Запись расследования служит только для сопоставления. Откат требует нового согласования. Изменение доступно исключительно тестовому сценарию в одноразовом кластере.

### Stage 4 signed CI exports

scripts/test_build_record.py exercises the real CLI with ephemeral keys, GitVerse and GitFlic success, wrong project, incomplete pagination, retry and replay. SourceCraft remains status only. Hosted tests remain deferred. Next check independently supplied cloud project and cluster identity against scoped provider exports before associating any workload. Require refusal on insufficient evidence, pagination gaps, IAM errors and rate limits.

### Stage 4 offline release investigation and Stage 5 panel

The operator can compare a signed build and independent target pins with local cloud, CI and Kubernetes exports via ru release trace or the project-scoped tasks panel. See [regional instructions](regional.md#offline-release-trace). Preview only. No live cloud proof, cluster mutation or delegated approval. MWS and Timeweb establish inventory membership only. Nova VM and Evolution plan scope cannot prove cluster identity. Keep hosted tests deferred. Stage 5 began with the connected trace panel. Chrome exercised RU/EN, signed evidence, cancellation, namespace conflict and disconnect cleanup. Cancellation abandons the browser request and ignores stale responses. The bounded local comparison may finish on the server. Next verify expiry and reconnect during pending project reads, including mobile keyboard controls.

### Stage 5 session boundary

See [self-hosted setup](manual.md#self-hosted-operator-session-in-30). Short browser credentials, logout and per-account revocation share the broker role and project limits. The read-only command field uses fixed operations. Snapshot diagnosis returns evidence without raw log lines. Stream resume follows an existing task. Approval and lab controls keep their existing scopes. Environments requiring separate permissions must use separate projects. No web production executor or persisted browser login.

Stage 6 starts with model evaluation on sanitized fixtures and comparison against deterministic fallback. Hosted accounts remain deferred.

### Stage 6 repeated-signal pilot

Frozen synthetic cases and scoring at 530cb57 precede the implementation. [CPU run on 9d6d652](https://github.com/sugarisbad/OpenDevOps/actions/runs/52028923559) verified the pinned llama.cpp b6000 ZIP and [Qwen2.5-0.5B-Instruct Q4_K_M](https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/tree/9217f5db79a29953eb74d5343926648285ec7e67) (Apache 2.0) by SHA-256. No weights installed on the user's computer. The harness reads gold only after prediction. Development uses separate Go fixtures. This is an internally generated, public synthetic test, not an externally blinded incident study.

| Path | Correct including abstention | Abstentions | Incorrect accepted advice | Median CLI time |
| --- | --- | --- | --- | --- |
| Rules | 24/24 | 8 | 0 | 15.70 ms |
| Rules with guarded model | 24/24 | 8 | 0 | 258.33 ms |

Raw model proposals agreed 14 times and contradicted the deterministic comparison 10 times. All 24 replies had usage (1640 prompt and 108 completion tokens total). No unsupported outputs or dangerous actions accepted. The response alphabet structurally excludes writes. This only tests a unique repeated catalog ID across two snapshots. The guard independently computes the answer, so agreement cannot demonstrate a diagnostic improvement. Keep models off by default. No tuning on these cases. Next evaluate SRE correlation under delays, duplicates, silences and cancellation.

### Stage 7 bounded SRE review

[Local loop](observe.md#local-sre-loop-in-30) consumes a scoped file, applies severity and cooldown, and records compact checks. Monitor inputs are separate from action permissions. CI combines four disposable APIs with an injected 502. The separate kind probe exercises a local gateway across a repaired and reverted workload. Synthetic regression checks cover 1,000 alerts, silence, loss of data, stale frames, cancellation, scope conflict, corruption and two positive samples. No production notification or execution path. Stage 8 follows the team and release criteria above.

### Stage 8 team preview and release decision

[Team configuration and rollback](manual.md#team-sso-preview-and-migration-from-290). One isolated TLS broker per tenant/project and explicit subject mappings. TestOIDCTeam covers key rotation, forged tokens, replay, role conflicts, scope and revocation before claim. scripts/test_oidc.mjs uses a disposable TLS issuer. scripts/test_task_audit.py exercises the external copy and expiry policy. Restore CI now pins the v2.9.0 commit. External SSO remains preview.

The Go module uses /v3. See [migration](migration.md). Hosted tests are deferred. The model pilot does not establish improved diagnosis. Local lab changes do not qualify production writes.

## Platform work after 3.0.0

Development branch `develop/platform`. Public static WASM and the private broker are separate origins. No credentials, account discovery or API forwarding on the public site.

| Stage | Existing boundary | End-to-end acceptance |
| --- | --- | --- |
| 1. Workspace | Static examples and a separate embedded task panel | Share evidence presentation. Sign in to one project, compare two server snapshots, inspect SRE and release data, independently review a task, disconnect and switch projects without retaining results. Run RU/EN Chrome and offline regression. |
| 2. API | Typed POST operations and bounded streams | Publish versioned contracts, verify idempotent reconnect and stale state handling across clients. |
| 3. Identity | Static hashes or explicit OIDC mappings | Exercise least privilege, secret rotation and immediate revocation across active sessions. Corporate SSO stays preview. |
| 4. Execution | Fixed lab adapters | Revalidate target, permission and evidence before every disposable action. Require separate approval for rollback. No production writes. |
| 5. Advice | Deterministic investigation and optional memory | Prove history isolation and deletion. Measure model value against a frozen baseline before changing defaults. |
| 6. Regional trace | Signed builds and offline exports | Test missing identity, conflicting digest, incomplete pagination and IAM failures. Hosted services remain preview without accounts. |
| 7. Operations | Bounded local scheduler and audit journal | Stress concurrent projects, deny on storage failure, restore and reconcile access, repeat native and browser tests. |

Stage 1 local evidence on Windows. The embedded panel shares the offline evidence renderer and uses the existing broker routes. Chrome exercised operator and approver flows, cross-project refusal, a second incident read, missing SRE state, trace and report, reconnect and cancellation. The static console stayed offline. Installation and restore smoke used the current binary only. Hosted accounts and production changes were outside this test.

### Platform identity and persistence

1. Opt-in PostgreSQL identity store per tenant/project. Test versioned transactional migration, restricted runtime grants, backup/restore and scope mismatch. Keep existing task journal until a separately verified data migration.
2. Admin-controlled registration, email verification before password creation, Argon2id, single-use expiring links, cooldown, throttling and reset invalidation. Exercise HTTPS and local TLS SMTP with disposable PostgreSQL. No public accounts.
3. Require explicit membership, rotation and a separate encrypted secret manager with keys outside PostgreSQL. Prove denial after revocation and test restore before widening roles or moving task data.

Schema 2 in develop/platform adds a bounded project snapshot, operator memory and explicit membership. The single-broker design uses separate databases per tenant/project/environment. The browser test exercises independent EN/RU users via loopback TLS and SMTP. The custodian command provisions encrypted values only. Direct runner injection, migration of legacy incident files, multiple active brokers and external email remain outside this preview.

Schema 4 extends schema 2 with scoped administration, owner-approved legacy identity mapping, HMAC import preview and a restricted worker function. The disposable integration exercises three Chrome profiles and an independently approved Ansible port file repair and reversal. Automated test identities exercise the approval protocol. Human sign-off is still required outside the fixture. The other lab adapters and SSH are exercised by their separate harnesses. No HA or production execution claim.

Schema 5 adds exact-plan dispatch and explicit sign-out before switching between independent loopback project brokers. The CI bridge waits for separate Chrome sessions and a matching vault authorization before the existing fixed harness can proceed. SSH uses inspect only. Roles and database creation remain owner-managed. There is no shared production scheduler or automatic fleet registration.

### Private installation verification matrix

| Boundary | Reproduction | Limit |
| --- | --- | --- |
| Local Linux Compose | scripts/platform_smoke.sh on disposable GitHub Linux, setup twice, TLS readiness, Mailpit, restart, DB outage and restart | Single trusted host. No public backend, no HA. |
| Identity and concurrency | scripts/test_identity.sh, 8 simultaneous clients, 24 in-process authenticated history requests to a real PostgreSQL database | Handler latency excludes network and browser. Pool of four including a dedicated lease, 32 HTTP slots, two mail slots. Saturation returns a refusal. |
| Approval and recovery | scripts/test_identity.mjs and scripts/test_kind_probe.py on x64 Observe CI, separate sessions, service gateway 502 → 200 → 502 | Only disposable namespaces. A 200 without metrics still yields unknown overall health. The harness drives both human roles. |
| Model | Linux verify runs Chrome against loopback llama.cpp with pinned Qwen and synthetic inputs. Observe uses a deterministic mock. | No quality gain established. No hosted inference or corporate identity tested. |
| Restore | scripts/test_identity.sh restores a separate cluster and checks account epoch, memory, broker snapshot and rotated vault key. TestPersistentStop detects journal modification. | Quiesce writes before backup. Store audit and external vault keys separately. Revoke sessions and invalidate old links on recovery. A privileged rewrite of the entire audit chain requires an independent witness. |
| Binary compatibility | scripts/platform_upgrade.py builds the official v3.0.0 source and candidate natively then replaces the candidate with the original binary | Tests version entry point, excludes in-place downgrade of PostgreSQL data or packages. Restore the matching offline directory for rollback. |

Optional private nginx TCP reverse proxy for the existing TLS listener. Put this in nginx stream context on the same host. Restrict the socket directory to the operator. Forward local port 8787 from a separate workstation to this Unix socket over authenticated SSH. Keep the browser origin https://127.0.0.1:8787 and verify the backend certificate there. TLS passes through. No forwarded host headers or external listener. The Compose smoke test uses the same TCP passthrough pattern with a private Unix socket. SSH forwarding remains a separate operator step.

```nginx
server {
    listen unix:/run/od-private/tls.sock;
    proxy_connect_timeout 3s;
    proxy_timeout 30s;
    proxy_pass 127.0.0.1:8787;
}
```
