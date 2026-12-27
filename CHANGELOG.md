# Changelog

## Unreleased

## 3.1.0

[Operator guide](docs/operations.md) · [Эксплуатация](docs/operations.ru.md) · [Roadmap](ROADMAP.md)

- Self-hosted preview adds PostgreSQL-backed projects, invitations, email confirmation, role checks, investigation memory and audit history.
- Operators can review scoped evidence, SRE snapshots, release trace and lab-only changes with independent approval and rollback.
- Model review is optional. Rules remain the default. The public RU/EN console stays offline WASM.
- Single active broker. External SMTP, corporate SSO and hosted clouds require independent qualification. No production execution or automatic database downgrade.
- The Go module remains /v3. Keep a separate verified backup before enabling the new platform.

## 3.0.0

- Go module path changes to /v3. See [migration](docs/migration.md) for source installation and rollback.
- Scoped investigations, opt-in memory, signed release evidence, local web console and bounded incident checks.
- Controlled remediation requires independent approval in disposable labs only.
- Hosted Russian integrations, enterprise OIDC and model advice remain preview. No demonstrated model advantage or production execution support.

## 2.9.0

Published stable baseline for the 3.0 migration.

- Inspect project dependencies and replay scoped diagnostics for Kubernetes, Helm, Compose, Linux, Terraform/OpenTofu and Ansible. Use isolated Git previews and review the exact change before any separate operation.
- Follow a signed OCI build through a dry-run approval and a read-only rollout report. See [release verification](docs/regional.md) for setup, digest checks, required evidence and unknown results.
- Use the RU/EN browser CLI offline. Connected mode requires a separately configured broker and an authorized runner. Keep credentials and infrastructure exports off public sites.
- Upgrade from 2.8.1 without changing the Go module path. Keep a backup of configuration and journals. See [migration](docs/migration.md) and [platforms](docs/support.md). Preserve existing CLI status codes and report-v1 consumers. New commands have separate schemas.
- Preview only — hosted Russian cloud and Git integrations are covered by documented contracts, exports or fixtures as specified per adapter. Live customer account tests were explicitly deferred by the owner. No production certification. Model-assisted diagnosis, full domestic OS deployments and external runner operations remain experimental. Community ingress-nginx is retired and limited to legacy telemetry. Disposable kind and Istio tests do not validate a customer cluster.
- Safety — never infer permission to deploy from a passing report. Keep write operations disabled outside independently approved environments. CI signing uses a disposable test key and confers no release trust.

Кандидат 2.9.0 добавляет проверку сборки и состояния сервиса, изолированный просмотр изменений и локальную диагностику. Облачные проверки в реальных аккаунтах отложены владельцем. Поддержка по контрактам и примерам не подтверждает готовность к эксплуатации. Автономный браузерный CLI не имеет доступа к кластеру. Перед обновлением сохраните конфигурацию и журналы.

## 2.8.1

- Route requests to remove clusters on the five Terraform clouds to a separate destroy plan. The Yandex Cloud teardown dialog remains available through `/do destroy`.
- Recognize control-plane labels and taints, including the legacy `master` role. With expected workers and version, an empty node list now reports `not_ready`. Malformed or incomplete responses still fail inspection.
- Preserve cloud CLI configuration paths for `kubectl` credential plugins. Restrict AWS K3s projects to commercial regions for the pinned Ubuntu publisher.

## 2.8.0

- [Prepare Terraform projects](docs/infra.md) for managed Kubernetes or K3s on AWS, Google Cloud, Azure, Selectel and VK Cloud. Export after review, apply separately and verify server version, node topology and DNS endpoints with `ops`. [Инструкция на русском](docs/infra.ru.md).

[v2.8.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.8.0) passed [ten mocked Terraform plans and five Ansible syntax checks](https://github.com/sugarisbad/OpenDevOps/actions/runs/49151554213). A [disposable K3s test](https://github.com/sugarisbad/OpenDevOps/actions/runs/49151554233) verified a matching cluster and rejected a missing worker. [Downloads, package checks and remaining live acceptance](https://github.com/sugarisbad/OpenDevOps/issues/38#issuecomment-7678627244).

## 2.7.0

- [Set up monitoring and preview maintenance](docs/observe.md) with Prometheus, Alertmanager, Loki, a Grafana dashboard and optional Slack or Telegram receivers. Inspect node capacity and estimate compute charges. [Инструкция на русском](docs/observe.ru.md).

[v2.7.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.7.0) passed [disposable monitoring and recovery checks](https://github.com/sugarisbad/OpenDevOps/actions/runs/49149485270) after a registry download retry, including service API checks before and after replacing four pods. [Downloads, package checks and remaining live acceptance](https://github.com/sugarisbad/OpenDevOps/issues/37#issuecomment-7678422814).

## 2.6.0

- [Prepare delivery from Git](docs/delivery.md) with a Dockerfile, GitHub Actions or GitLab CI, Helm or Kustomize, and Argo CD or Flux. Review a separate [image rollout](docs/delivery.md#4-roll-out-one-image-directly) with guarded recovery. [Инструкция на русском](docs/delivery.ru.md).

[v2.6.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.6.0) passed [two disposable Kubernetes jobs](https://github.com/sugarisbad/OpenDevOps/actions/runs/49143187284), including HTTP checks after conditional recovery. [Downloads, package checks and remaining live acceptance](https://github.com/sugarisbad/OpenDevOps/issues/36#issuecomment-7677445791).

## 2.5.0

- [Deploy a pinned application](docs/platform.md) into a Kubernetes namespace with optional ingress, ExternalDNS, TLS references, autoscaling, a database and a CSI volume snapshot. A local journal supports create-only recovery. [Инструкция на русском](docs/platform.ru.md).

[v2.5.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.5.0) passed [four disposable Kubernetes scenarios](https://github.com/sugarisbad/OpenDevOps/actions/runs/49140589455), including authenticated PostgreSQL, MySQL and Redis clients. [Downloads, package checks and remaining live acceptance](https://github.com/sugarisbad/OpenDevOps/issues/35#issuecomment-7677101936).

## 2.4.0

- Preview and provision [Managed Kubernetes or K3s on Yandex Cloud](docs/provision.md) in a guided terminal dialog. Review the network, access, capacity and cost assumptions first. Resume a partial creation or review a separate reverse-order teardown. [Инструкция на русском](docs/provision.ru.md).

[v2.4.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.4.0) passed [disposable K3s readiness](https://github.com/sugarisbad/OpenDevOps/actions/runs/49138453949), [five native upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49139159384) and [both Debian upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49139705705). Yandex Cloud lifecycle tests use simulated responses; [live acceptance is pending](https://github.com/sugarisbad/OpenDevOps/issues/34).

## 2.3.0

- Choose missing clients after discovery, review the package manager commands and confirm with `yes`. Repeat with [`setup --install`](docs/install-tools.md).
- Configure models, GitHub, Docker, Kubernetes, SSH, Prometheus, Loki, Grafana and six cloud providers with [`setup --connections`](docs/connections.md). Store tokens in the OS credential store. Remove a connection with `setup --forget NAME`.
- Reuse targets in bare interactive chat or with `--saved` in `chat`, `plan`, `team` and `incident`. Snapshot replay stays separate.
- Browse the [English](docs/README.md) or [Russian](docs/README.ru.md) knowledge base and connect [MCP clients](docs/mcp.md) to local snapshots.

[v2.3.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.3.0) passed [CI and selective package installation](https://github.com/sugarisbad/OpenDevOps/actions/runs/49133722338), [five native upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49133734319), [both Debian upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49134887598), [Kubernetes with saved settings](https://github.com/sugarisbad/OpenDevOps/actions/runs/49133722444), [MCP](https://github.com/sugarisbad/OpenDevOps/actions/runs/49133722406) and [SSH](https://github.com/sugarisbad/OpenDevOps/actions/runs/49133722368). [All nine downloads and the Go install were verified](https://github.com/sugarisbad/OpenDevOps/issues/32#issuecomment-7676101624).

## 2.2.0

- Discover 12 optional local clients at first interactive setup. List them with `setup --tools`, select an absolute executable with `setup --tool NAME --path FILE` and restore discovery with `setup --tool NAME --reset`.
- Use the same path selection for diagnostics, login, fixes, scaling and engine identity checks. Stale overrides stop that tool instead of switching executables.
- Publish a [feature inventory](docs/features.md), [CLI reference](docs/manual.md), [task recipes](docs/how-to.md) and [tool guide](docs/tools.md) in English and Russian. [Документация на русском](docs/features.ru.md).

[v2.2.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.2.0) passed [CI and first-run terminal setup](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128898336), [five native upgrades from v2.1.0 and Git path selection](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128917365), [both Debian upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49129725024), [Kubernetes with a kubectl override](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128898454), [MCP](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128898350) and [SSH](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128898505). The Go module and all nine downloads were verified.

## 2.1.0

- Start 24 guided dialogs from English or Russian chat, including team investigations, incidents, CI reports, release checklists, Deployment scaling, Dockerfile fixes and session management. See [English](docs/workflows.md) or [Русский](docs/workflows.ru.md).
- Accept a single workflow name from normal model routing or a first-turn `start_workflow` call. Ask for inputs locally. `/do` lists dialogs and `/do NAME` bypasses model selection.
- Reuse existing exact approvals, version guards, audit and recovery. Keep snapshot chats separate from live changes. Credential entry and MCP server startup remain separate terminal operations.

[v2.1.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.1.0) passed [CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49126066378), [chat, incident and scale integration in kind](https://github.com/sugarisbad/OpenDevOps/actions/runs/49126066594), [five native upgrades from v2.0.0](https://github.com/sugarisbad/OpenDevOps/actions/runs/49126144837), [both Debian upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128366232), [MCP](https://github.com/sugarisbad/OpenDevOps/actions/runs/49126066399) and [SSH](https://github.com/sugarisbad/OpenDevOps/actions/runs/49126066427). The Go module and all nine downloads were verified.

## 2.0.0

- Add [`incident`](docs/incidents.md) for a Deployment capacity investigation, optional model explanations, separately approved scaling, conditional recovery and repeat diagnostics. Replay the bundled Kubernetes, Helm and telemetry snapshots offline.
- Reject changes when the diagnosed Deployment identity, version or desired count changes before review. Include before/after counts in the aggregate incident report.
- Preserve existing CLI flags, JSON fields, settings and history. **Go installs now require `/v2`**. See [upgrading from v1.9.0](docs/migration.md), [compatibility](docs/compatibility.md) and the [public incident evaluation](docs/evaluations.md#incident-workflow).

[v2.0.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.0.0) passed [CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49121496898), [six incident scenarios and scale engine integration in kind](https://github.com/sugarisbad/OpenDevOps/actions/runs/49121496820), [13 report commands and five native v1.9.0 upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49121558004), [both Debian upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49122126260), [MCP client integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49121496999) and [SSH integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49121496867). The published Go module and all nine release downloads were verified.

## 1.9.0

- Add [`team`](docs/team.md) for confirmed parallel diagnostics with six scoped roles, a shared check budget, conflicting signal counts and optional isolated model explanations.
- Add [`mcp --serve`](docs/team.md#connect-an-mcp-client) for typed, snapshot-only diagnostics over stdio. Return aggregate counts and enforce per-tool grants, cancellation and session limits.
- Extend the [v1 report schema](docs/schema/report-v1.json) and native acceptance suite. Add an [official Python MCP client check](.github/workflows/mcp-integration.yml).

[v1.9.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.9.0) passed [CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49118679290), [MCP client integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49118679371), [12 report commands and five native install, upgrade and team tests](https://github.com/sugarisbad/OpenDevOps/actions/runs/49118752765), [both Debian targets](https://github.com/sugarisbad/OpenDevOps/actions/runs/49119104804), [SSH](https://github.com/sugarisbad/OpenDevOps/actions/runs/49118679278) and [Terraform, Ansible and Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49118679351). See [team and MCP evaluation scope](docs/evaluations.md#specialist-teams-and-mcp).

## 1.8.0

- Add [`fix`](docs/fixes.md) for `IMG001` on a Dockerfile `FROM …:latest` line. Select a local branch, file, line and verified SHA-256 digest. Test the proposal on a private copy and export the unified diff with `--patch` or the report with `--json`.
- Add optional `--publish OWNER/REPO` for a new GitHub branch, guarded commit and draft pull request. Require a fresh approval, recheck both refs before each write and audit publication stages.
- Document [partial publication and recovery](docs/fixes.md#interrupted-or-failed-attempts), [installation](docs/support.md) and [upgrading](docs/migration.md).

[v1.8.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.8.0) passed [CI and simulated GitHub publication](https://github.com/sugarisbad/OpenDevOps/actions/runs/49115512782), [11 JSON report commands and five native install, upgrade and Git tests](https://github.com/sugarisbad/OpenDevOps/actions/runs/49115566804), [Debian packaging for both architectures](https://github.com/sugarisbad/OpenDevOps/actions/runs/49116206918), [Ubuntu SSH integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49115512765) and [Terraform, Ansible and Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49115512725). See [fix evaluation scope](docs/evaluations.md#dockerfile-fixes-and-draft-pull-requests).

## 1.7.0

- Add [Terraform and Ansible execution](docs/changes.md#terraform-and-ansible-execution) to `change scale`. Choose an optional engine to generate the conditional patch for a single Kubernetes Deployment. Both use built-in local templates.
- Bind approval to the reviewed target, live state, inputs, workspace and tool versions. Reject drift and unexpected output before submitting the patch. Record the engine in the redacted audit trail and guard recovery with the confirmed post-write version.
- Preview both engines offline on every supported platform. See [installation](docs/support.md) and [upgrade and rollback](docs/migration.md).

[v1.7.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.7.0) passed [CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49112822886), [Terraform, Ansible and Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49112822840), [Ubuntu SSH integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49112822901), [JSON validation and five native install, upgrade and preview checks](https://github.com/sugarisbad/OpenDevOps/actions/runs/49112886968) and [AMD64 and ARM64 Debian packaging](https://github.com/sugarisbad/OpenDevOps/actions/runs/49113206736). See [execution scenarios](docs/evaluations.md#guarded-scale-execution).

## 1.6.0

- Add [Linux diagnostics over SSH](docs/ssh.md) to read-only plans, chat and agent investigations. Require an explicit non-root account, identity file and verified host key before remote collection.
- Check a named systemd service (`LNX001`), root filesystem usage (`LNX002`) and CPU, memory and I/O stalls (`LNX003`). Include successful measurements in the optional `linux` report field.
- Replay incident and healthy text snapshots with `--linux-snapshots DIR`. See [upgrade and rollback](docs/migration.md).

[v1.6.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.6.0) passed [CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49110642860), [disposable Ubuntu SSH integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49110642871), [JSON validation and five native install, upgrade and replay checks](https://github.com/sugarisbad/OpenDevOps/actions/runs/49110697327), [AMD64 and ARM64 Debian packaging](https://github.com/sugarisbad/OpenDevOps/actions/runs/49111051163) and [isolated Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49110642851). The [regression set](docs/evaluations.md) covers 42 scenarios and 27 rule IDs.

## 1.5.0

- Inspect [VM inventories](docs/cloud.md) for AWS, Google Cloud, Azure, Yandex Cloud, Selectel and VK Cloud using explicit scopes and provider-managed authentication. Replay saved responses with `--cloud-snapshots DIR`.
- Select providers in English or Russian in `plan` and chat, including scoped agent investigations. Preview the targets and confirm before collection.
- Report VM state counts in `inventory`, with `CLOUD001` for failures and `CLOUD002` for unknown states. Keep raw resources out of model requests and saved sessions. See [upgrade and rollback](docs/migration.md).

[v1.5.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.5.0) passed [CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49108175046), [JSON validation and five native install, upgrade and cloud replay checks](https://github.com/sugarisbad/OpenDevOps/actions/runs/49108222872), [AMD64 and ARM64 Debian packaging](https://github.com/sugarisbad/OpenDevOps/actions/runs/49108503481) and [isolated Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49108175037). The [regression set](docs/evaluations.md) covers 40 scenarios and 24 rule IDs. Cloud acceptance uses synthetic data.

## 1.4.0

- Add read-only [Prometheus, Loki and Grafana checks](docs/observability.md) to `plan`, chat and agent investigations. Preview the scope and confirm each batch. Replay saved responses with `--snapshots` and `--until`.
- Correlate scrape failures, matching log lines and annotations with symptomatic pods by namespace and name. Surface `OBS001`, `OBS002` and `OBS003` in text, JSON and saved histories.
- Bound each query by time, result count and response size. Keep raw telemetry out of reports, model input and sessions. See [upgrade and rollback](docs/migration.md).

[v1.4.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.4.0) passed [CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49105541394), [JSON validation, installation, upgrade and telemetry replay on five native targets](https://github.com/sugarisbad/OpenDevOps/actions/runs/49105652897), [AMD64 and ARM64 Debian packaging](https://github.com/sugarisbad/OpenDevOps/actions/runs/49105926658) and [isolated Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49105541373). The regression suite covers 34 fixtures and 22 rule IDs. See [live telemetry smoke tests](docs/evaluations.md#live-telemetry-smoke-tests) for service versions and results.

## 1.3.0

- Save up to 20 completed investigations with `chat --save` or `/save`. [Session snapshots](docs/sessions.md) contain timestamps, check types and rule counts. History stays in memory by default.
- Resume with `chat --resume ID` or `/resume ID`. Review `/history`, ask about the latest historical findings, or `/rerun` the checks with new confirmation to compare counts.
- List, inspect, delete and prune local snapshots with `opendevops sessions`. Set a lifetime from one hour to 30 days. [Upgrade from v1.2](docs/migration.md) without migrating settings or credentials.

[v1.3.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.3.0) passed [CI on Linux, macOS and Windows](https://github.com/sugarisbad/OpenDevOps/actions/runs/49103472906), [schema checks, native installation, upgrade and session lifecycle on five targets](https://github.com/sugarisbad/OpenDevOps/actions/runs/49103536422), [AMD64 and ARM64 Debian packaging](https://github.com/sugarisbad/OpenDevOps/actions/runs/49103794429) and [isolated Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49103473053). All nine published downloads were verified. See the [session continuity evaluation](docs/evaluations.md#session-continuity) for the local model result.

## 1.2.0

- Opt in to [multi-step investigations](docs/chat.md#multi-step-investigations) with `chat --agent` or `/agent QUESTION`. OpenAI Responses and compatible local Chat Completions models can call a single typed `inspect` function.
- Restrict the available checks to the current scope and remove checks after collection. Require confirmation per batch. Stop after three batches, four model calls or five minutes.
- Report combined token usage on the final answer and keep tool output local. See the [scripted comparison](docs/evaluations.md#investigation-loop) for the limits of the evaluation.

[v1.2.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.2.0) passed [cross-platform CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49101694437), [schema validation and native installation, upgrade and chat replay on five targets](https://github.com/sugarisbad/OpenDevOps/actions/runs/49101740284), [native AMD64 and ARM64 Debian package checks](https://github.com/sugarisbad/OpenDevOps/actions/runs/49102052554) and [isolated Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49101694473). The [local smoke test](docs/evaluations.md#local-smoke-test) exercised llama.cpp. OpenAI adapter tests used simulated responses.

## 1.1.0

- Start [interactive chat](docs/chat.md) from a terminal or use `opendevops "Check my containers"` for a single request. CI and redirected no-argument invocations still print help.
- Match direct requests locally, including common Russian phrases. For free-form questions, opt into a model to select from 11 built-in read-only checks and explain findings. Confirm each plan before collection.
- Discover and select a loopback OpenAI-compatible server for chat, `--ask` and `check-api`. Existing OpenAI keys do not automatically opt chat into cloud requests.
- Use `/ask` for follow-up questions about the last report and `/clear` to discard the in-memory counts. No transcript is saved.

[v1.1.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.1.0) passed [CI and terminal setup](https://github.com/sugarisbad/OpenDevOps/actions/runs/49100767680), [native installation, upgrade and chat replay on five targets](https://github.com/sugarisbad/OpenDevOps/actions/runs/49100844762), [Debian packaging](https://github.com/sugarisbad/OpenDevOps/actions/runs/49101091462) and [isolated Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49100767688).

## 1.0.0

- Establish the [v1 CLI contract](docs/compatibility.md) for commands, flags, exit codes and 19 existing finding IDs.
- Publish a [JSON Schema](docs/schema/report-v1.json) for all ten JSON report commands and validate candidate reports against it.
- Test clean installs and upgrades from v0.5.0 using the candidate binaries and native Debian packages.
- Publish the [support matrix](docs/support.md), [migration guide](docs/migration.md) and [troubleshooting runbook](docs/troubleshooting.md). Existing settings require no conversion.

### Release acceptance

Results for [v1.0.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.0.0), commit [`b4536cb`](https://github.com/sugarisbad/OpenDevOps/commit/b4536cb941945dbd5b9914bc4f04883d82d72f26):

| Suite | Result |
|---|---|
| [Cross-platform CI](https://github.com/sugarisbad/OpenDevOps/actions/runs/49097682768) | Passed on Linux, macOS and Windows. Includes offline Go tests; Linux also exercises terminal setup, Docker and Debian packaging. |
| [Schema and release binaries](https://github.com/sugarisbad/OpenDevOps/actions/runs/49097746702) | Passed for all 10 JSON commands, 30 fixture cases and 19 rule IDs. All five native targets passed a clean install and a v0.5.0 upgrade: Linux AMD64/ARM64, macOS Intel/Apple silicon, Windows x64. |
| [Debian packages](https://github.com/sugarisbad/OpenDevOps/actions/runs/49097987552) | Fresh installation, removal, upgrade from v0.5.0 and binary equality checks passed on Ubuntu AMD64 and ARM64. |
| [Kubernetes integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49097682747) | Passed in a disposable kind cluster: stale approval rejection, conditional rollback, desired count verification and redacted audit events. |

The [native tests](scripts/test-install.py) used isolated home directories and verified that synthetic preferences and audit data survived replacement. They did not exercise saved provider credentials. The [local model pilot](evaluations/triage/README.md) is separate from release acceptance; no live OpenAI generation was required.

## 0.5.0

- Preview a named Kubernetes Deployment scale change offline with `change scale`.
- Require a fresh, five-minute approval and server-side version checks to update desired replicas.
- Verify the resulting desired count, attempt guarded recovery on a failed verification read and record redacted events in `changes.jsonl`.
- Exercise stale approval rejection and conditional rollback in a disposable Kubernetes cluster.

## 0.4.0

- Emit GitHub Actions warnings on changed lines with `review --github`.
- Summarize failed jobs and steps, cancellations and pending checks from GitHub Actions JSON with `ci`.
- Generate Markdown or JSON release checklists based on changed files and review findings.
- Publish a [local triage comparison](evaluations/triage/README.md) with paired scenarios, prompts, token counts and failures.

## 0.3.0

- Compare Terraform and OpenTofu resource actions without printing addresses or values.
- Summarize changed, failed and unreachable tasks in Ansible check-mode reports.
- Inspect Argo CD Applications, Flux Kustomizations and Flux HelmReleases from local JSON or a named Kubernetes context.
- Combine infrastructure checks in confirmed plans and gate CI with `--fail-on-finding`.

## 0.2.1

- Configure optional OpenAI, AWS and Google Cloud access on the first interactive launch or with `opendevops setup`.
- Store OpenAI keys in the operating system's credential store and support environment overrides.
- Use AWS CLI SSO and Google Cloud CLI sign-in for cloud authentication. Apply saved profile and project defaults to Kubernetes and Helm.

## 0.2.0

- Preview and confirm multi-step read-only investigations selected by English keywords.
- Correlate pod warnings, container exit reasons and Helm revisions in live or saved snapshots.
- Preserve partial results on failed checks and stop further collection on cancellation.
- Summarize Terraform plan JSON without printing addresses or values.
- Check OpenAI model metadata without generating tokens using `check-api`.

## 0.1.0

- Review tracked, staged and branch changes or a saved Git patch.
- Diagnose common Docker, Kubernetes and Helm failures from local tools or logs.
- Export JSON reports and optionally fail CI on a finding.
- Request OpenAI guidance using a summary of rule matches and report token usage.
- Run a public, offline evaluation suite with synthetic incidents and patches.
