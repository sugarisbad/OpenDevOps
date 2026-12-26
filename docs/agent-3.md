# OpenDevOps 3.0 development plan

Baseline [2.9.0](../CHANGELOG.md), starting at faca47d. Develop only on develop/3.0. Keep the public site, stable CLI, v2 module path, schemas and release tags unchanged during development. No paid accounts or production access. One 3.0.0 after a separate owner decision.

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
- Stage 1 snapshot loop implemented. Windows CLI, 11 Go packages, vet, Chrome WASM and broker regression passed locally. Ranking exercised through loopback HTTP simulation only. No live inference or infrastructure claims. Stage 2 is next.

## Stage 1 operator guide

Build from this branch with Go 1.26+. The stable binary and public app still identify as 2.9.0. Use a local build to try the new command.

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