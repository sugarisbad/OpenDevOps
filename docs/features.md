# OpenDevOps v3.1.0 capabilities

## 3.1.0 support by execution mode

| Operation | Browser | Native | Private broker |
|---|---|---|---|
| File diagnosis, CI, Terraform/OpenTofu and Ansible reports | Offline subset | Local | Selected server files only |
| Investigation and repeat evidence | Local inputs | Logs and follow-up | Broker-owned snapshots with optional PostgreSQL history |
| SRE, release chain, approvals | Synthetic walkthrough | CLI reports and clients | Preview with real evidence. Signed provenance and observed state are distinct |
| Accounts, vault and review | Unavailable | Setup and trusted worker tools | Invitations, RBAC and scoped references. No browser secret retrieval |
| Kubernetes, Helm, Compose, Terraform/OpenTofu and Ansible corrections | Unavailable | Separate adapter policies | Disposable labs with separate rollback approval. SSH inspection only |
| Hosted integrations and AI | No remote model | Configured provider or import | Optional model review. Hosted contracts are preview |
| HA, generic remote shell, unattended production recovery | Unavailable | Outside this workflow | Not implemented |

[Operate a private scope](operations.md). The older domain inventory below describes native commands unless explicitly marked.


**English** · [Русский](features.ru.md) · [Knowledge base](README.md) · [Home](../README.md)

| Guide | English | Русский |
|---|---|---|
| Commands and flags | [Manual](manual.md) | [Справочник](manual.ru.md) |
| Tasks by goal | [How-to](how-to.md) | [Практические инструкции](how-to.ru.md) |
| Conversations and prompts | [Chat workflows](workflows.md) | [Сценарии чата](workflows.ru.md) |
| External programs | [Tools](tools.md) | [Инструменты](tools.ru.md) |
| Install missing clients | [Installation](install-tools.md) | [Установка](install-tools.ru.md) |
| Accounts and live targets | [Connections](connections.md) | [Подключения](connections.ru.md) |
| External assistants | [MCP guide](mcp.md) | [Руководство по MCP](mcp.ru.md) |

OpenDevOps reviews changes, provisions clusters, deploys applications and diagnoses failures. A model is optional. **33 chat dialogs** guide tasks, **23 read-only planner checks** collect evidence, and **27 deterministic rules** identify symptoms. These are separate catalogs: a single rollout request can run three checks and produce several findings.

## Platforms, setup and providers

- **Platforms:** standalone binaries for Linux and macOS on amd64 and arm64, and Windows on amd64. Linux also has Debian packages for both architectures. Source builds require Go 1.26+. The repository's minimal Docker image runs as a non-root user and has no external CLIs; it can analyze input from stdin.
- **First run:** `opendevops` and `opendevops chat` in a terminal offer the full wizard, including on upgrade from an older setup. `opendevops setup` reopens it. Review detected paths, optionally install missing clients, then choose connections. Press Enter at each list to skip.
- **Installation:** `setup --install` lists missing clients. Select names or numbers separated by commas. Review the package commands and type `yes` to run them. Where no command is available, follow the manual instructions.
- **Tool paths:** `opendevops setup --tools` shows status. `opendevops setup --tool NAME --path ABSOLUTE_PATH` saves an override in `tools.json`; `opendevops setup --tool NAME --reset` restores lookup in absolute `PATH` entries, then standard locations. An unavailable override blocks that tool until corrected or reset.
- **Access:** `setup --connections` saves model settings, GitHub access, Docker and Kubernetes contexts, telemetry origins, VM scopes and SSH settings. Each selection saves before any optional sign-in or access check. `setup --status` shows settings and credential sources without verifying access. `setup --forget NAME` removes one connection and its stored secret; vendor logins and environment variables still apply.
- **Credentials:** hidden prompts store the OpenAI key and GitHub or telemetry tokens in the OS credential store. JSON holds markers, not secrets. Service tokens are bound to the service and origin. `OPENAI_API_KEY`, `GH_TOKEN` and the respective `OPENDEVOPS_*_TOKEN` variables take precedence.
- **Live targets:** only bare interactive chat attaches saved targets automatically. Use `--saved` for `chat` with options or a request, `plan`, `team` and `incident` (cluster and telemetry only). `provision --saved` uses the saved Yandex profile and folder instead of `--profile` and `--folder`. Snapshot directories exclude `--saved`. Review each proposed check before confirming.
- **Models:** `offline` (default chat) uses English and Russian keyword matching. It disables model calls; confirmed live checks can still use the network. `local` uses an OpenAI-compatible HTTP server on loopback with an explicit port and `/v1` (e.g. Ollama, LM Studio, llama.cpp or vLLM). `openai` uses the OpenAI Responses API. A key alone can select OpenAI for standalone report advice and `check-api`, but chat requires provider selection. A local failure does not switch to OpenAI.

## CLI to chat: local dialogs

Run `opendevops` in a terminal or use `opendevops chat`. With no arguments in CI or with redirected streams, the CLI prints help. For one turn, use `opendevops chat "REQUEST"` or pass a single quoted multiword request to `opendevops`. A single turn can still prompt for inputs and approval.

Type `/do` to list dialogs. Use `/do NAME` to bypass language matching. The CLI column omits `opendevops`. Some dialogs have a direct chat shortcut; others only explain a separate CLI operation.

| Chat dialog | CLI counterpart | Scope in chat |
|---|---|---|
| `/do review` | `review` | Tracked changes against HEAD, staged changes, committed changes from a merge base, or a saved unified diff. |
| `/do diagnose` | `diagnose` | Saved log file only. For live sources, request checks below. |
| `/do ci` | `ci` | Saved GitHub Actions jobs JSON: totals, problem jobs and failing or timed-out steps. |
| `/do checklist` | `checklist` | Release tag and HEAD, base or patch file. Produces a Markdown checklist, without running tests or publishing. |
| `/do fix` | `fix` | Test one Dockerfile pin locally; optionally review publication of a draft PR. |
| `/do team` | `team` | Choose exact checks to authorize and run across specialist roles. |
| `/do incident` | `incident` | Diagnose Deployment capacity; optionally review a live scale change and repeat checks. |
| `/do scale` | `change scale` | Preview a desired replica change, then decide whether to read live state for approval. |
| `/do provision` | `provision` | [Create or resume a Yandex Cloud cluster](provision.md), managed or K3s on VMs. |
| `/do destroy` | `provision --destroy` | Review removal of the recorded stack using its original parameters. |
| `/do platform` | `platform` | [Deploy a pinned image](platform.md) with optional ingress, autoscaling, a database and a storage snapshot. |
| `/do delivery` | `delivery` | [Export Docker, CI and GitOps files](delivery.md) from a local Git project for review. |
| `/do rollout` | `rollout` | Change one Deployment container image; verify readiness and conditionally restore the previous image. |
| `/do observe` | `observe` | [Install monitoring](observe.md) with a dashboard and optional Slack and Telegram alerts. |
| `/do infra` | `infra` | [Export a cloud project](infra.md) for managed Kubernetes or K3s. Terraform and Ansible run separately. |
| `/do verify-cluster` | `ops --expect-workers N --expect-version VERSION` | Verify API version, Ready node topology and kube-dns endpoints after deployment. |
| `/do ops` | `ops` | Inspect node capacity and estimate costs. Plan a minor upgrade or node maintenance. |
| `/do settings` | `setup --status` | Show effective settings, key source, saved cloud defaults and current chat provider. |
| `/do provider` | `setup --provider` | Save provider and, for local use, URL and model ID. The current chat keeps its provider. |
| `/do models` | `models` | List model IDs on the configured local server. Use the CLI for a one-off URL. |
| `/do check-api` | `check-api` | Read metadata for this chat's provider. No generation, credit or tool-calling test. |
| `/do history` | Within `chat` | `/history` shows completed investigations in memory. |
| `/do save` | `chat --save` | `/save` creates a new local snapshot now; the CLI option saves on successful exit. |
| `/do sessions` | `sessions list` | `/sessions` lists active snapshots. |
| `/do show-session` | `sessions show ID` | Inspect a saved investigation history without loading it. |
| `/do resume` | `chat --resume ID` | `/resume ID` loads history. Save or clear unsaved work first. |
| `/do rerun` | Within `chat` | `/rerun` proposes the last checks together on current targets, then compares counts after confirmation. |
| `/do delete-session` | `sessions delete ID` | Delete one saved snapshot, including an expired one. |
| `/do prune-sessions` | `sessions prune` | Remove expired snapshots. No background cleanup. |
| `/do clear` | Within `chat` | `/clear` forgets in-memory history and advice context. Saved files remain. |
| `/do mcp` | `mcp --serve` | Instructions only. The client must launch a separate stdio process. |
| `/do version` | `version`, `--version` | Print the CLI version. |
| `/do help` | `help`, `-h`, `--help` | `/help` shows chat help. Use the terminal for command-specific flags. |

**Chat controls** are separate from the dialog count. Besides `/do` and the shortcuts above, `/ask QUESTION` requests advice using the latest available counts, `/agent QUESTION` starts a bounded model investigation, and `/exit` or `/quit` ends interactive chat. `chat --agent` enables agent mode for requests that do not match a local dialog. Neither `ask` nor `agent` is a `/do` dialog.

**History** holds the latest 20 completed investigations. A completed agent run counts as one. Report and operation dialogs do not record their actions as investigations. Opt-in saves contain timestamps, check names and rule counts, without transcripts, raw evidence, targets, credentials or approvals. Each save has a new ID and expires after seven days by default (configurable from 1 to 720 hours). Resumed counts are historical; rerunning requires fresh confirmation.

## Read-only checks by domain: 23

`plan` maps to an ordinary chat request, such as “Check the rollout” (`pods`, `events`, `releases`). There is no `/do plan`. The names below are check identifiers for plans, specialist permissions and model proposals, not slash commands. `terraform`, `opentofu`, `ansible` and `gitops` also have standalone CLI reports; their chat equivalents are checks.

| Role | Check | Evidence and scope |
|---|---|---|
| `workspace` | `git` | Tracked changes against HEAD in the current repository. Other diff modes use `review`. |
| `workspace` | `docker` | All container names and statuses, including stopped containers. `chat`, `plan` and `team` use `--docker-context NAME`, an attached saved context or the current context. |
| `rollout` | `pods` | Kubernetes init and regular container states, including previous exits. |
| `rollout` | `events` | Pod warnings matched by UID. Request together with `pods`. |
| `rollout` | `releases` | Deployed, failed and pending Helm releases, revisions and status; first page only. Pod association uses `app.kubernetes.io/instance`. |
| `rollout` | `argocd` | Argo CD Application sync, health and revision. |
| `rollout` | `flux` | Flux Kustomization readiness, observed generation and last applied revision. |
| `rollout` | `helmrelease` | Flux HelmRelease readiness and generation; prefers the last attempted revision. |
| `infrastructure` | `terraform` | Saved Terraform `show` JSON 1.x: create, update, delete, replace, read, no-op and forget counts. |
| `infrastructure` | `opentofu` | Same summary for OpenTofu. Select both plans together to compare ordered actions by address and optional deposed key, ignoring values. |
| `infrastructure` | `ansible` | Saved `ansible.posix.json` check-mode report: tasks and affected hosts by changed, failed and unreachable status. Changes alone are informational. |
| `telemetry` | `prometheus` | Latest in-window `up` sample per series with namespace and pod labels. |
| `telemetry` | `loki` | Counts of matching log lines by namespace and pod, without log text. |
| `telemetry` | `grafana` | Namespace-tagged annotations and pod associations. Context only; no standalone alert rule. |
| `cloud` | `aws` | AWS EC2 instance and health checks via `aws`: profile and region. |
| `cloud` | `gcp` | Google Compute Engine via `gcloud`: project and zone. |
| `cloud` | `azure` | Azure VM power and provisioning states via `az`: subscription and resource group. |
| `cloud` | `yandex` | Yandex Cloud Compute via `yc`: profile and folder ID. |
| `cloud` | `selectel` | Selectel servers via `openstack`: project profile and region. |
| `cloud` | `vk` | VK Cloud servers via `openstack`: separate `clouds.yaml` project profile and region. |
| `linux` | `service` | Load and active states of one named systemd `.service` unit. |
| `linux` | `disk` | Root filesystem usage from `df -Pk /`. |
| `linux` | `pressure` | Linux PSI `some avg60` for CPU, memory and I/O. |

### Input and coverage limits

- **Git, CI and logs:** review scans added lines in `.yaml`, `.yml`, `Dockerfile*`, `*.dockerfile` and `Containerfile`, reporting new-file line numbers. Checklists use review counts and changed paths to suggest testing, release and rollback tasks. CI accepts a REST jobs response, `gh run view --json jobs` output or a jobs array; it does not fetch jobs or logs. `diagnose` reports each symptom once per log or live resource. Its direct Docker, Kubernetes and Helm sources use current contexts; the latter two read a pod table or failed/pending releases, respectively.
- **Cluster and GitOps:** live plans need a supplied or attached context. Namespace falls back to `default`. A saved kubeconfig applies to `kubectl` and Helm even without `--saved`, unless `KUBECONFIG` overrides it. GitOps selects one object by API group, kind, namespace and name through `kubectl` or JSON. Use standalone `gitops` for an arbitrary file or stdin. No sync or reconciliation is triggered.
- **Telemetry:** fixed queries cover one namespace, 1–60 whole minutes and 1–100 results per source. Live origins use HTTPS, or HTTP on `127.0.0.1` or `[::1]`, with optional per-service bearer tokens. Replay needs an explicit window end. Correlation requires the same batch; name matches do not establish identity or cause.
- **Cloud and Linux:** each VM inventory accepts up to 100 instances, with aggregate running, stopped, transitional, failed and unknown counts. It cannot assess guest health or manage VMs. Linux uses fixed reads over OpenSSH to one non-root account with an identity file and strict `known_hosts` verification. No arbitrary commands, restarts or disk cleanup.
- **Replay:** attach cluster/telemetry JSON, cloud JSON and Linux text snapshot directories separately. Infrastructure checks read named files. Snapshot chat excludes live Git and Docker and requires file-based review/checklists. Start a fresh chat without snapshots for `scale`, `fix`, incident remediation, `provision`, `destroy`, `infra`, `platform`, `delivery`, `rollout`, `observe`, `ops` or `verify-cluster`. Diagnostic inputs are limited to 2 MiB each.

## Investigations, models and external clients

- **Plan:** `plan`, `team` and `incident` preview by default. Running them requires confirmation (`yes`) before collection. Chat prompts for missing context, GitOps name or infrastructure files. Requests select operations; explicit inputs supply targets. Offline matching can misread negation. Review the proposed scope.
- **Model advice:** messages may be sent verbatim before a preview. The CLI supplies rule IDs, titles and counts, and where relevant check and role names. Raw inputs, resource identifiers and local dialog fields are excluded from automated summaries. Keep secrets out of questions. Advice is displayed, never executed. Standalone advice is available for `review`, `diagnose`, `ci` and executed plans. In `team` and `incident`, each role receives the same optional question separately with only its own initial counts.
- **Agent:** a tool-capable model can propose up to three separately confirmed batches in four calls over five minutes. Attach infrastructure files and GitOps names in advance. A proposed dialog needs confirmation and can only replace the first decision. Repeated, malformed or out-of-scope requests stop the investigation.
- **Team:** up to six roles run concurrently with separate scopes. CLI requests must fit the allowlist and shared budget (default 12, range 1–32); chat uses the selected checks as the allowlist and sizes the budget automatically. Results include per-role counts, failed checks, the number of symptomatic pods linked to deployed releases and cross-role pod matches. Independent results can survive a failed check.
- **MCP:** the stdio JSON-RPC server exposes allowed `inspect_rollout`, `inspect_telemetry`, `inspect_infrastructure`, `inspect_cloud` and `inspect_linux` tools. Starting it authorizes bounded local snapshot reads without further prompts. One role per call, aggregate counts only, up to 16 calls in five minutes under a shared check budget. No workspace, live access, model, cross-call correlation or writes.

## Changes and recovery

`yes` can authorize collection or local testing. For each change below, enter `approve` followed by the full fresh plan ID within five minutes. Attempts are audited locally in `changes.jsonl`. Inspect actual state after an uncertain result.

- **Cloud resources:** [Yandex creation and teardown](provision.md) require separate approvals. For [five other clouds](infra.md), approval covers local file export only. Apply and destroy through Terraform separately.
- **Kubernetes:** [platform](platform.md) and [monitoring](observe.md) create new objects in an existing namespace. [Rollout](delivery.md) changes one container image and can restore it only on the same admitted revision.
- **Delivery files:** [delivery](delivery.md) writes a new directory. Committing files, publishing an image and activating GitOps are separate steps.

- **Deployment scaling:** `change scale` previews one Deployment and two distinct desired counts from 1 to 100. `kubectl` submits a Scale patch guarded on the server by UID, resource version and current count. Native code or a built-in Terraform 1.x or Ansible template prepares the patch. Live Ansible requires a Unix controller with ansible-core 2.20+. No arbitrary projects, saved plans or playbooks can be applied. A separate read verifies desired replicas, not readiness. A failed verification read after a confirmed write can trigger one conditional reverse patch using the returned version.
- **Incidents:** compare one Deployment's desired count with an operator target, using live Scale or `scale.json` and namespace evidence. Only rollout and telemetry checks are available; `pods` and `events` are required. Live remediation is optional and separately approved. After verified scaling or confirmed recovery, repeat the checks and compare rule counts. Namespace symptoms alone do not show that scaling will help.
- **Dockerfile:** `fix` tests one literal `FROM image:latest` replacement with a supplied, independently verified SHA-256 digest on a private copy of a local branch commit. It leaves the checkout and index intact and does not resolve, pull or build images. Optional GitHub.com publication uses `GH_TOKEN` or the saved `github` token, checks repository and refs, creates a new branch, commits the tested file and opens a draft PR. No merge or automatic reversal; draft creation is not atomic with ref checks.

## Automation and CLI-only output

Use the standalone commands for stdin files, [JSON reports](schema/report-v1.json), GitHub Actions line warnings (`review --github`), patch-only output (`fix --patch`) and CI exit gates. Chat reserves stdin for interaction. For model advice on a specific `review`, `diagnose` or `ci` report, use that command's `--ask`; the corresponding dialogs do not feed `/ask`. Manage credentials, cloud login and executable paths in terminal `setup`.

The finding gate applies to `review`, `diagnose`, `ci`, `terraform`, `opentofu`, `ansible`, `gitops` and executed `plan` and `team` runs. Exit `0` includes successful previews and ungated findings; `1` means a requested gate matched; `2` means an error, including incomplete collection or a recovered scale failure. Check step status as well as counts.

## Rule inventory: 27 IDs

| ID | What triggers the finding |
|---|---|
| `IMG001` | A `FROM` or `image:` reference uses the mutable `:latest` tag. |
| `K8S001` | `replicas: 0` requests zero replicas. |
| `K8S002` | `imagePullPolicy: Never` disables image downloads. |
| `CI001` | `continue-on-error: true` allows a CI failure to be ignored. |
| `CI002` | A GitHub Actions job failed, timed out or failed to start. |
| `CI003` | A job was cancelled. |
| `CI004` | A job is unfinished or has a missing or unrecognized conclusion. |
| `POD001` | Crash loop or backoff restarting a failed container. |
| `POD002` | Image pull failure or pull backoff. |
| `POD003` | `OOMKilled` indicates an out-of-memory termination. |
| `POD004` | Scheduling failed or the pod is unschedulable. |
| `CTR001` | Docker reports a nonzero exit or a restarting container. |
| `CTR002` | Unhealthy container or failed readiness/liveness probe. |
| `HELM001` | Failed Helm install, upgrade, rollback or release status. |
| `HELM002` | Pending Helm install, upgrade or rollback. |
| `IAC001` | Resource identities or ordered actions differ between Terraform and OpenTofu. |
| `ANS001` | An Ansible task reports a failure. |
| `ANS002` | An Ansible task reports an unreachable host. |
| `GITOPS001` | Health unconfirmed: Argo CD needs both `Synced` and `Healthy`; Flux needs current-generation `Ready=True` without blockers. Terminating resources also match. |
| `OBS001` | The latest in-window sample for a scoped Prometheus `up` series is zero. |
| `OBS002` | A scoped Loki line contains `error`, `fatal` or `panic`, ignoring case. |
| `OBS003` | Kubernetes pod symptoms, a down scrape target and matching Loki logs share namespace and exact pod name in one batch. |
| `CLOUD001` | A provider scope includes at least one failed or impaired VM. |
| `CLOUD002` | A provider scope includes at least one VM whose state cannot be classified confidently. |
| `LNX001` | The selected systemd unit is not both loaded and active. |
| `LNX002` | Root filesystem usage is at least 90%. |
| `LNX003` | PSI `some avg60` reaches 50% for CPU or 10% for memory or I/O. |

Counts describe rule matches, not necessarily affected resources. For example, several failed VMs in one provider scope produce one `CLOUD001`. An empty report does not establish health. See [evaluation cases](evaluations.md) for examples and test coverage.
