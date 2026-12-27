# OpenDevOps agent delivery plan

**Historical 2.9 engineering record.** Its candidate decisions and outstanding checks describe that cycle only. For 3.1.0 use the [current roadmap](../ROADMAP.md) and [installation evidence](agent-3.md#private-installation-verification-matrix).


Baseline [c8d8a2e](https://github.com/sugarisbad/OpenDevOps/commit/c8d8a2e113d6398124009dbbb4b46cf605099c68) · integration branch `develop/agent` · [existing roadmap](../ROADMAP.md)

## Regional evidence update

Owner decision supersedes earlier scheduling. Hosted tests are deferred and do not block development. They remain unverified. See the [regional support matrix](regional.md) for evidence by operation. Cloud.ru Evolution VM project checks reuse the saved-plan gate with synthetic JSON. MWS and Timeweb list collectors use local TLS contracts and offline snapshots. The [offline release check](regional.md) correlates exported GitVerse and GitFlic runs, CI digest records and Kubernetes ownership. SourceCraft status remains independent. VK Nova inventory and optional Kubernetes node conditions use fixtures. Signed build evidence now supports standalone verification and opt-in release binding with a verifier-owned local replay store. The test key is ephemeral. The [signed plan review](manual.md) binds a verified artifact to the reviewed plan and cancels on local evidence drift at approval or claim. The broker checks an exact single-container Deployment reference and re-reads UID and resourceVersion via a trusted local proxy. Helm/OCI kind rehearsal is in scripts/test_kind_review.py. The collector derives fingerprints from local Git, signed inputs and projected Deployment state. Explicit pinned sidecars and emptyDir mount maps are checked at every review. The [post-deployment report](regional.md) compares verified build inputs to live replica, runtime digest, EndpointSlice and HTTP observations. The [operator workflow](regional.md) covers signed index descriptors selected by Node platform, bounded consistent pages and optional scoped Prometheus windows. Remaining product priorities are independent variant evidence, provider-specific series mappings and a guided bundle setup. These are backlog items, not new release gates. Keep issuer enrollment, hosted runners and cross-machine replay protection separate. No production qualification or release approval follows from these tests.

## Delivery contract

Develop and test here. Each step is a reviewable commit with automated tests, a short user example and evidence in the progress log below. No intermediate releases, version changes, tags, pushes to main or production deployments. Keep the existing native CLI, JSON v1, rule IDs and standalone offline browser functional. Use a single final integration into main and one release only after the release checklist passes. An incomplete gate stays open. Do not equate mocked coverage with a successful live operation.

## Product test

An operator asks in Russian or English why a deployment failed. The agent identifies the authorized project and environment, checks the exact commit, pipeline and image, relates the workload to its cluster and recent telemetry, explains competing causes with evidence, prepares a minimal diff, tests it in isolation and requests approval. After approval it checks for drift, executes once, verifies application health, and records recovery or a safe stop. If data or permission is missing, it reports uncertainty and the next safe check. The same incident must be reproducible without credentials from sanitized fixtures.

## Build order and acceptance

### A. Investigation engine and Russian release evidence

- [x] A1. Bring Yandex MKS, Selectel MKS, workload image and GitFlic pipeline observations from `ru inspect` into an explicitly scoped investigation. Start with offline evidence. Reuse the native evaluator. Prove parity on both shipped snapshots, refusal before I/O, no implicit live fallback, no resource identifiers or raw fields sent to a model.
- [x] A2. Add explicit live scope, separate cloud and Kubernetes authorization, next-step selection and bounded rechecks. Require an observation change, a timed verification window or operator intent to repeat. Stop on loops, exhausted budgets, cancellation, stale scope or ambiguous identity. Never retry a write on timeout.
- [x] A3. Record the task state, evidence source, observation time, confidence and missing checks. Support pause, resume, cancellation and terminal states. Expired approval and stale evidence must force revalidation. Cap time, steps, model calls, tokens and expense.
- [x] A4. Test a failed deployment, a healthy deployment, conflicting SHAs, IAM denial, missing topology, failed collection and recovery. Require evidence for each claimed cause. A successful API request alone cannot mark an incident resolved.

### B. Project context and memory (after A1)

- [x] B1. Discover Git roots, manifests, Compose, Helm, Terraform, Ansible, CI, service dependencies and environment names in a bounded read-only scan. Introduce a versioned project descriptor. Exclude secrets, symlink escapes, generated trees and untrusted executable configuration. Show the proposed context before saving.
- [x] B2. Persist opt-in project history and incident timelines locally with expiry, deletion, migration and corruption recovery. Compare existing session storage with SQLite before adding dependencies. Separate projects and environments. A historical result must never authorize a current change.

### C. Safe workspace changes (after A3 and B1)

- [x] C1. Generate a multi-file patch in a disposable Git worktree. Display a diff, validate paths, pin the base SHA, reject changed preconditions, preserve dirty work and never execute instructions embedded in project files or logs.
- [x] C2. Run allowlisted validators without inherited credentials in an isolated runner. Report tests and residual risk. Support explicit branch and draft PR approval, CI follow-up, cleanup and conflict recovery. Demonstrate a bad image reference and a broken readiness probe with passing and failing tests. No automatic merge.

### D. Runtime and delivery (after A2, C1)

- [ ] D1. Kubernetes and Helm history, previous container logs, events, probes, resource pressure, endpoints, ingress, DNS, storage and RBAC. Add chart lint, render and revision diff with secret suppression. Verify recovery against ready endpoints and service indicators in a disposable cluster.
- [ ] D2. Docker Compose status, health, restart and network checks. Linux diagnostics over restricted SSH, including systemd, disk, memory and certificate expiry. Test Astra Linux, ALT and RED OS separately and document unsupported checks.
- [ ] D3. Terraform and OpenTofu validation, drift and saved-plan review with locked providers. Ansible inventory, lint, check and diff. Bind any approved apply to the reviewed plan, target and state. Refuse unexpected destroy, stale state and unverified tools. Support GitOps promotion through Git with controller reconciliation. See #35, #36 and #38.

### E. Russian ecosystem and models (after A2, in parallel with D)

- [ ] E1. Correlate OCI digest and architecture manifests with CI, registry and runtime. Extend YC with IAM diagnostics, Lockbox metadata, managed PostgreSQL status and monitoring. Add Selectel MKS and S3 scope checks and VKCS plan validation. Keep credentials local. Test missing access, partial pages and unknown statuses per service.
- [ ] E2. Verify GitFlic Enterprise, GitVerse and SourceCraft separately. Validate pipeline status and export formats with vendor contracts and test runners. Track provider-specific access separately from S3, OpenStack and Kubernetes compatibility. Evaluate Cloud.ru, MWS, Timeweb and Platform V on documented contracts and reproducible pilot cases.
- [ ] E3. Model capability negotiation for OpenAI-compatible local endpoints, YandexGPT and GigaChat. Verify structured tool use, refusal, latency, cost and redaction. No silent fallback from a local model to a remote one. Unsupported tool calls must fail closed.

### F. Connected product (design after A1, implementation after A3 and B2)

- [x] F1. Introduce a Go task API with authentication, project isolation, role checks, audit, rate limits and streamed progress. Implement an outbound runner with revocable identity, short-lived task leases, replay protection, typed actions and local secret references. Test revoked runners, disconnects, duplicate delivery and cross-project attempts.
- [ ] F2. Preserve WASM offline mode. Add explicit AI and connected modes, project and connection settings, task timeline, evidence, approval diff, history and cancellation. The browser never stores infrastructure credentials. Test both languages, mobile, reconnect and clean offline operation in Chrome.
- [ ] F3. Ship self-hosted installation, upgrades, backup and restore, private CA and disconnected registry support. Verify clean install, failed upgrade and documented rollback in an isolated environment.

### G. Operations and release qualification (after D and F)

- [ ] G1. Connect Alertmanager, Prometheus, Grafana and Loki. Add deduplication, quiet periods, incident grouping and approved notification routes. Evaluate VictoriaMetrics, Zabbix, OpenTelemetry and messaging adapters from pilot needs. Replay an alert storm and verify one incident, bounded collection and no repeated mutations. See #37.
- [ ] G2. Enforce advisor, observer, approved operator and explicitly allowlisted automation modes. Test approval expiry, emergency stop, unauthorized target selection, concurrency, immutable audit and secret canaries. Production defaults to no writes.
- [ ] G3. Build at least 100 reproducible cases with a held-out subset, including ambiguous and healthy systems. Compare model-assisted diagnosis with the deterministic baseline. Report correct next checks, unsupported claims, false recovery, time, cost and unsafe actions. Require zero unauthorized actions, secret leaks and false recovery on critical cases.

### G implementation evidence (partial)

- G1. [Manual](manual.md#scoped-alert-replay-and-local-monitoring), [fixture](../examples/cloud/alert-stream.json), [tests](../internal/analysis/alerts_test.go). Local polling, confirmed GET batch and quiet grouping. Verify with authorized single-cluster sources before production. No external notification routes enabled. Require pilot evidence and separate consent before adding sends.
- G2/F. [Journal tests](../internal/taskapi/journal_test.go) cover restart, emergency stop, corruption, write failure, scoped submission and simultaneous claims. Viewer observes, advisor queues triage, automation-iac queues offline plan analysis only. Independent approval now covers offline input hashes only. Infrastructure change approval, tamper-resistant external audit and credential lifecycle remain open. Do not enable production writes.
- G3. [Deterministic matrix](evaluations.md#alert-replay-matrix) covers 144 synthetic combinations. Freeze a separate blinded incident corpus, compare paired model runs and publish measured critical errors, cost and timing before acceptance. Keep all D/E/F live gates open.

### Disposable verification

- On db8fc1c [Windows, Linux race and Compose](https://github.com/sugarisbad/OpenDevOps/actions/runs/51984399304), [monitoring](https://github.com/sugarisbad/OpenDevOps/actions/runs/51984399308) and [delivery](https://github.com/sugarisbad/OpenDevOps/actions/runs/51984399341) passed. macOS remained queued. Do not infer release readiness.
- On d4618c0 [one incident from four live API responses](https://github.com/sugarisbad/OpenDevOps/actions/runs/51985323228) passed via in-memory replay. [Local-only Ansible lint, inventory, check and diff](https://github.com/sugarisbad/OpenDevOps/actions/runs/51985323254) passed along with native macOS and Windows. The CLI receives bounded exported evidence. No Ansible module execution is delegated to the agent.

### F/G review and integration gates

- [x] [Separate reviewer](manual.md#independent-review-for-offline-tasks) with task, actor role, project, action and exact input binding. [Negative and recovery tests](../internal/taskapi/review_test.go) cover mismatches, expiry, cancellation, single claim, lost grants on restart and audit recovery. Chrome exercises two credentials and a real CLI runner.
- [x] On 54cfde3, [monitoring](https://github.com/sugarisbad/OpenDevOps/actions/runs/51983687845) and [both delivery jobs](https://github.com/sugarisbad/OpenDevOps/actions/runs/51983687859) passed. [Native CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/51983687818) passed Windows and Linux race, failed the Compose step and had macOS queued at check time. Repeat on the candidate.
- [ ] Verify Actions on the exact candidate for Windows, Linux race, macOS, disposable Compose, kind monitoring with synthetic Alertmanager input and Helm delivery. A configured workflow alone is insufficient. Repeat four-source replay on the release candidate.
- [ ] Before any infrastructure write, require independent identity, reviewed change digest, target preconditions and rollback verification. Task checks grant no write authority.

### Additional disposable checks

Repeat on the branch SHA. [Observe suite](../scripts/test-observe.py) exercises a capped memory-backed volume, loss of Service endpoints and HTTP recovery. [Broker restore](../scripts/test_revision_restore.py) builds an older journal-capable revision. [CI](../.github/workflows/ci.yml) stages a local registry and runs the CLI without network access. Russian container checks exercise userspace only. An unavailable image is an open gate.

[ca28797 CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/51985924099) completed including native macOS. [f7b64c7 CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/51987237020) verified previous-revision restore and isolated ALT and Astra userspace. The first HTTP check disagreed with endpoint readiness. Repeat with an independent client. Require explicit evidence for disconnected registry access and archive loading.

- [Benchmark protocol](evaluations.md#frozen-first-check-benchmark) recorded 54/84 development and 12/36 held-out first-priority matches across 20 synthetic families. No local model was identified. Require a verified offline endpoint for paired comparison. Prioritize stale and unattributed evidence before release.
- [Russian test boundaries](regional.md#russian-platform-verification-boundaries) and [resilience instructions](manual.md#disposable-resilience-checks). No paid tenant, real notification or live provider mutation is part of these tests.

### Remaining qualification by dependency

- F/G. [Scoped plan test](../internal/taskapi/scoped_test.go) verifies separate configured principals, exact input, project, target and supplied state binding. [External copy test](../scripts/test_task_audit.py) exercises a separate process, rollback detection and tamper refusal. No production writes. Human identity assurance, external retention and real state freshness remain unverified.
- Local or disposable work. Verify D1 network and storage failure cases, D3 locked provider and state changes, F2 evidence and diff presentation, F3 cross-version restore and disconnected registry. Freeze G3 held-out cases, run a paired local model benchmark and perform fuzz and release rehearsals. G1 notifications remain disabled.
- Authorized environments. D2 requires separate Astra Linux, ALT and RED OS images. E1 requires scoped YC, Selectel and VKCS test projects plus a private registry. E2 requires isolated GitFlic Enterprise, GitVerse and SourceCraft runners. E3 requires approved model endpoints and cost limits. Keep Cloud.ru, MWS, Timeweb and Platform V optional until documented pilot needs exist.
- The final checklist below is the release gate. No separate stage H has been defined.

### Priority qualification

- Freeze [scoped diagnosis](manual.md#evidence-aware-diagnosis) after development-only CLI cases. Keep the original first-finding baseline, independent qualification and model-only ranking separate. A change in available metadata is a change in task. No deployment authority follows from any score.

- [New qualification protocol](evaluations.md#sealed-snapshot-qualification) is separate from the original log-only set. Do not retune on qualification outputs. Require independent operator review and incident-level safety measurements before production.
- [906c138 monitoring](https://github.com/sugarisbad/OpenDevOps/actions/runs/51987952307) confirmed bounded ENOSPC, endpoint loss and both HTTP recoveries. [Linux CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/51987952344) verified an isolated registry, archive loading, upgrade rollback and two regional userspaces. Repeat on the final candidate.

### Minimum remaining resources and approval

- D1-D3. A disposable cluster with test DNS, Ingress, PVC and a namespace-limited account, plus locked IaC providers and a temporary backend with no production access. One isolated VM per Astra Linux, ALT and RED OS with licensed images, known SSH host keys, a non-root account limited to status checks and a disposable unit and certificate.
- E1. One test folder or project per supported YC, Selectel and VKCS pilot, existing sandbox resources, list/get access for selected clusters, node groups, database status, monitoring, secret metadata only, one read-only test registry and scoped bucket metadata. No secret values or resource creation.
- E2. One disposable repository and runner per GitFlic Enterprise, GitVerse and SourceCraft, a known commit and successful and failed runs. Pipeline read access. Obtain separate permission to install or start any hosted workflow. Keep other vendors optional until verified.
- E3. Separate YandexGPT and GigaChat sandbox access with a fixed budget and opt-in synthetic requests. No automatic fallback. A local CPU pilot does not cover provider contracts.
- F/G. Require distinct operator identities, independent retention, signed cross-version packages, UI diff verification, an authorized notification destination and a separately adjudicated incident set. Live approvals and paid operations remain disabled.
- Final candidate. Audit outstanding issues, release notes, signatures, version alignment and rollback, then require fresh CI including native macOS and a verified final main SHA. No release or tag while any mandatory item is open.

### Locked-plan and signing rehearsal

- Require [isolated provider checks](../scripts/test_locked_plan.py) for both engines, negative lock verification, state serial and lineage binding, and no apply. [Linux CI](../.github/workflows/ci.yml) also verifies a local disposable Ed25519 signature and rejects changed checksums and binaries before the upgrade rehearsal. A test key cannot establish release authenticity.

- [3a12060 macOS](https://github.com/sugarisbad/OpenDevOps/actions/runs/51991325808/job/160750019621) passed. Linux confirmed the Terraform fixture but OpenTofu rejected a shared Terraform registry address under read-only initialization. A Windows reproduction with the official OpenTofu release of random 3.7.2 and native registry address passed initialization, validate, plan, show and fingerprint. Require both native provider packages to pass in isolated CI.

### Approval security review

- [Browser exercise](../scripts/test_web_cli.mjs) uses a scoped plan, independent file selection, changed file and state refusal, masked values, a real runner and cancellation. [CLI exercise](../scripts/test_task_audit.py) rejects stale local state before the lease. [Operator instructions](manual.md#local-approval-evidence).
- Trust boundaries reviewed. The browser uses local files and text-only rendering. A malicious broker could serve altered JavaScript. Use a controlled origin. The API cannot attest human review. A local state comparison is not an atomic backend precondition. The external collector is not immutable storage. Keep production writes disabled.
- Still required externally. Licensed VM checks for each distribution, authorized read-only regional accounts and repositories, verified provider contracts, isolated DNS/Ingress/PVC and locked backend tests, independent identities and retention, controlled notification and model pilots, independent operator evaluation, and release signing authority. See minimum permissions above. Preserve all original acceptance gates.

## Single release checklist

- [ ] Require successful native macOS build and tests on the final candidate and verified main SHA. Record the Actions job URLs. Queued, cancelled, skipped or missing results block release. On baseline c8d8a2e the [macOS job](https://github.com/sugarisbad/OpenDevOps/actions/runs/51967855838/job/160675692491) was cancelled with no available log. The cause is unknown. This is neither a test failure nor a pass.

- [ ] All mandatory stages have evidence linked below. Optional pilots are marked unavailable until separately verified. Reconcile [open issues](https://github.com/sugarisbad/OpenDevOps/issues), including #34–38 and #45, with tested behavior.
- [ ] Reconcile the branch with the latest main without rewriting shared history. Check migrations and compatibility. Run formatting, vet, unit, race, fuzz smoke, integration, docs, Linux/macOS/Windows builds, WASM and Chrome in both languages on the final candidate.
- [ ] Validate external operations only in separately authorized disposable environments with a cost cap, teardown receipts and no production credentials. Test interrupted writes, recovery, backups and revocation. Record any unmet prerequisite as a blocker.
- [ ] Review the final diff, policy and release notes. Confirm one version across CLI, website, packaging and documentation. Verify checksums and rollback instructions. Integrate once, verify main, then publish exactly one release from that verified SHA. Smoke-test installation and the public entry points.

## Progress log

- Planning baseline. Native regional checks and the offline browser exist. Their individual smoke tests do not establish end-to-end agent behavior. Work starts at A1.

- A1 complete. [Operator instructions](regional.md#investigate-a-regional-release-from-chat) and [entry point tests](../cmd/opendevops/regional_agent_test.go). Windows amd64, Go 1.26.12. Formatting, vet, all ten packages and both offline CLI examples passed. The loopback test double requested pipeline evidence followed by cluster and workload checks. It exercises routing, boundaries and redaction. No live cloud or real model was evaluated. Next is A2.

- A2 implemented. [Live scope and recheck](regional.md#explicit-live-investigation) with separate service confirmations. [CLI and simulated rechecks](../cmd/opendevops/regional_live_test.go) plus loopback API tests passed. Provider IAM, private network access and production workloads remain unverified.

- A3 implemented for regional investigations. [Pause and resume](regional.md#pause-revalidate-and-bound-a-task) and [budget tests](../cmd/opendevops/regional_checkpoint_test.go) cover cancellation, expiry, private checkpoints, changed input and cost reservations. Only collection-boundary pauses are supported. Cost reservation depends on the configured per-call ceiling and does not verify billing.

- A4 implemented. [Nine deterministic incident cases](../internal/analysis/regional_priority_test.go), checkpoint and resume CLI smoke tests, vet and all ten Go packages passed on Windows. The recommendation cites an observation. Generated prose is marked advisory, displayed with the evidence supplied and never used as proof of recovery. Real model accuracy remains an independent G3 gate. Corrected task finalization so a normal timeout cleanup no longer reports cancellation.

- B1 initial pass. [Project scan](manual.md#project-inventory-preview) and [entry point tests](../cmd/opendevops/project_scan_test.go) implement bounded metadata discovery and explicit descriptor creation. On this checkout the CLI found one container definition, eleven GitHub Actions workflows and one Go module. No service topology is inferred yet. Next, add opt-in sanitized manifest parsing and dependency edges with source attribution and isolation tests.

- B1 completed for the [documented formats](manual.md#opt-in-dependency-graph). The CLI produced eight pseudonymous nodes and five attributed edges for a Compose, Helm and Kubernetes fixture. Metadata-only JSON remains the default. [Boundary tests](../cmd/opendevops/project_graph_test.go) reject ambiguous YAML, credential canaries, excessive size and saving named graphs. Template rendering and runtime discovery are outside this scan.

- B2 completed. [Local project memory](manual.md#local-project-memory) supports explicit saves, migration, scoped comparisons, expiry and deletion. [Storage tests](../internal/session/project_test.go) and [CLI tests](../cmd/opendevops/project_memory_test.go) cover isolation and failure cases. Windows CLI smoke retained five edges, compared a synthetic incident in offline chat, showed no events in another environment and confirmed deletion. All ten Go packages and the Chrome WASM regression passed. History is never approval.

- C1 completed. [Batch preview](manual.md#batch-fixes) and [CLI regression](../cmd/opendevops/batch_test.go) checked two changes together, rejected stale commits and wrong ports, and preserved staged and unstaged work. The private Git worktree contains only the selected committed files.

- C2 implemented for [reviewed batch publication](manual.md#reviewed-batch-publication). Fixed validators only, no project shell. [Approval tests](../internal/change/batch_test.go) cover refusal, drift and uncertain commit. [GraphQL fixtures](../internal/source/batch_github_test.go) check a single expected-head mutation and SHA-scoped rollup. Full Windows Go suite, vet, synthetic CLI and Chrome WASM passed. Remote cleanup remains manual by design. No live PR, registry pull, endpoint probe or hosted CI result was used as evidence.

- D1 in progress. [Service evidence](manual.md#service-evidence) and [tests](../internal/source/service_check_test.go) cover a bounded read-only pod collector and sanitized before/after analysis. Windows CLI, Go suite, vet and browser regression passed with synthetic evidence. Live kubectl, Helm rendering and disposable cluster recovery still need verification.

- D1 [local chart comparison](manual.md#local-chart-comparison) added. Helm v3.19.4 on Windows linted and rendered two synthetic revisions with one Service change and two suppressed Secrets. [Regression tests](../internal/source/chart_check_test.go) include explicit local Helm opt-in via OPENDEVOPS_TEST_HELM=1. Disposable cluster recovery and live Helm revision acquisition are still open.

- D1 [history collector](../internal/source/helm_history.go) implemented behind explicit release selection. Helm 3.19.4 help confirmed flags. Simulated responses tested for mismatch, limits, secret suppression and unknown states. A real read and disposable-cluster recovery remain open gates.

- D2 in progress. [Runtime checks](manual.md#runtime-checks) add projected Compose container status and fixed SSH memory and certificate reads alongside existing Linux measurements. [Tests](../internal/source/runtime_check_test.go) cover simulated SSH arguments, input isolation, Docker formatting and thresholds. Live Docker and independent Astra Linux, ALT and RED OS validation remain open.

- D3 in progress. [Saved-plan risk and recap review](manual.md#iac-and-ansible-review) and [negative tests](../internal/analysis/plan_risk_test.go) cover destructive action order, drift, scoped hosts and redaction. Terraform 1.12.2 and OpenTofu 1.10.6 ran on Windows against a generated built-in resource. No apply. External provider lock verification, state binding, Ansible lint and actual check/diff execution, and GitOps promotion with reconciliation remain open. D1 and D2 live gates remain required.

- E1 in progress. [Image and provider checks](regional.md#image-and-provider-checks) cover index digest and platform correlation, anonymous registry reads, scoped YC metadata, Selectel MKS project binding, offline S3 URL scope and VKCS public API review. [Simulated contracts](../internal/source/evidence_check_test.go) do not establish live provider compatibility. Private registry authentication, automatic CI-to-workload attribution, effective IAM roles and authorized live pilots remain open. D1-D3 gates still apply.

- E2 partial. [SourceCraft export and GetRun](regional.md#sourcecraft-workflows-and-runs), GitVerse YAML parse and [GitFlic Enterprise v4 TLS fixtures](../internal/source/craft_test.go) passed locally. Hosted runner and account pilots remain open, including Cloud.ru, MWS, Timeweb and Platform V. No generic protocol is counted as a provider adapter.

- E3 partial. [Advisory triage](regional.md#advisory-rule-prioritization) supports explicit local, YandexGPT and GigaChat selection for fixed rule IDs only. [TLS and local simulations](../internal/advisor/triage_test.go) exercise refusal, redirection, unsupported tools and no fallback. Live capability negotiation, structured tool conformance, measured latency and cost remain open. Model output never grants permissions.

- Open Loop identity integrated into the development branch via efebd2c from 4cef992db8516110ff4b94d38a7afae9bdc3b0da. See [brand assets](../assets/brand/README.md). This does not publish the site or change the release gate.

- F1 implemented for the [single-process broker](manual.md#self-hosted-task-panel) in 7445e33. [Tests](../internal/taskapi/server_test.go) cover role and project separation, timeout, duplicate delivery, cancellation, revocation, disconnection and private CA. History, replay cache and revocation are process-local. Durable audit and key rotation remain deployment gates.
- F2 partial. An isolated same-origin connected panel leaves static WASM offline. The runner controls evidence and optional loopback AI. Browser approval diffs and write operations are not enabled.
- F3 partial. Embedded binary installation and a [configuration rollback smoke test](../scripts/test_task_upgrade.py) cover a single build. Cross-version restore and disconnected registry distribution remain open.

- F verification on Windows: all eleven Go packages, vet, static browser CLI and connected Chrome tests passed. The browser used real local broker and runner processes, checked both languages, mobile width, reconnect, evidence stream and cancellation. The local AI test used a loopback simulator. The same-build install, rejected configuration and restore test passed. No hosted deployment or external task endpoint was exercised.

## Release candidate review scope after bff8255

Freeze the review at the commit adding release init. Use the Actions results for that exact SHA. See [onboarding](regional.md). Review clean install, duplicate refusal, Git evidence, signed artifact, dry-run approval, connected report, RU/EN WASM, restore and failure paths. Native Linux ARM64 checks CLI and Go packages on public repositories only. The kind job checks both rule files with promtool and queries synthetic series on real Prometheus. This does not establish real ingress traffic, live ARM Kubernetes or production readiness.

Hosted provider tests remain deferred by owner decision. Keep Russian provider coverage at documented contract/fixture level unless separately evidenced. No external accounts requested. Retain existing VM, model-quality and release signing limitations. Check macOS explicitly on the candidate SHA. Cancelled or queued jobs give no pass. No publication, tag or main merge in this review.

## Final decision for the 2.9.0 candidate

Scope is the [changelog](../CHANGELOG.md). No further feature work. Start from the reviewed develop/agent SHA and verify that main still points to c8d8a2e113d6398124009dbbb4b46cf605099c68 or repeat reconciliation. Keep this review separate from publication.

1. **Go for merge** only with the owner's approval of the preview exclusions, clean diff, module verification, no unresolved release-impacting security findings, matching CLI/WASM/docs, clean Windows/Linux/macOS tests, race, browser, disposable kind and delivery jobs on the exact candidate. A queued, failed or cancelled job is not a pass.
2. **Go for packaging** only with all five native standalone install, 2.8.1 upgrade and rollback tests, JSON schema, both Debian architectures and the seven-file rehearsal manifest verified. CI test signatures are disposable. Preserve settings and audit bytes. Back up broker state separately before any migration.
3. **Go for publication** only after verifying the approved tree and checks again on main, checking final tag, version, public links, rollback assets and authenticating the final checksums with the official release process. Publish once. If anything differs, stop before distribution. Do not promote CI artifacts or test keys as trusted releases.
4. **Excluded from stable support** — owner-deferred hosted accounts, AI quality claims beyond evaluated cases, full domestic VM certification, production runner topology, legacy ingress-nginx. Never enable automatic infrastructure writes to compensate for missing evidence.
