# OpenDevOps

| English | Русский |
|---|---|
| [Complete feature inventory](docs/features.md) | [Полный перечень возможностей](docs/features.ru.md) |
| [Install and solve common tasks](docs/how-to.md) | [Установка и пошаговые инструкции](docs/how-to.ru.md) |
| [CLI manual: commands, flags and limits](docs/manual.md) | [Справочник: команды, параметры и ограничения](docs/manual.ru.md) |
| [Local tools and custom paths](docs/tools.md) | [Поиск программ и настройка путей](docs/tools.ru.md) |
| [Chat examples](docs/workflows.md) | [Примеры диалогов в чате](docs/workflows.ru.md) |

[![CI](https://github.com/sugarisbad/OpenDevOps/actions/workflows/ci.yml/badge.svg)](https://github.com/sugarisbad/OpenDevOps/actions/workflows/ci.yml)
[![License: Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)

**Describe a deployment problem in your terminal and review the checks before they run.** OpenDevOps checks [cloud VMs](docs/cloud.md), connects Kubernetes and Helm evidence with Prometheus, Loki and Grafana, and inspects Git, Docker, Terraform, OpenTofu, Ansible, Argo CD and Flux. Use offline checks, your own local model or OpenAI.

[Install](#install) · [First-run setup](docs/setup.md) · [Controlled changes](docs/changes.md) · [Maintainer automation](docs/automation.md) · [Infrastructure and GitOps](docs/infrastructure.md) · [Roadmap](ROADMAP.md)

**Upgrading to v2?** Existing commands, report fields and local settings are preserved. Go installs use a new `/v2` module path. See the [migration guide](docs/migration.md), [compatibility contract](docs/compatibility.md) and [JSON reports](docs/schema/report-v1.json).

## Ask for a task in English or Russian

```sh
opendevops chat
```

Try `Check CI`, `Составь чек-лист релиза`, `Run a team investigation`, `Разбери инцидент` or `Scale the deployment to three replicas`. The CLI opens a guided dialog and asks for the actual inputs. For scaling, `yes` authorizes a live read. Only a separate `approve <ID>` for that specific plan authorizes the write.

Type `/do` to see the available dialogs, `/do scale` to open one directly, or `/exit` to leave. [English walkthrough](docs/workflows.md) · [Примеры на русском](docs/workflows.ru.md)

## Investigate a capacity incident

Try a complete diagnosis from the repository root without a cluster or API key:

```sh
opendevops incident --snapshots examples/rollout --namespace staging \
  --deployment checkout --from 2 --to 3 --allow pods,events,releases,prometheus,loki \
  --until 2026-01-15T12:15:00Z --run "Check the rollout, Prometheus and Loki"
```

Type `yes` to collect. The example shows a Deployment requesting two replicas against a target of three, a failed release and a pod with matching log and scrape signals. For live incidents, `--run --remediate` adds a separate scale review, conditional recovery and follow-up checks. [Walk through the workflow](docs/incidents.md) · [Reproduce the evaluation](docs/evaluations.md#incident-workflow)

## Start a conversation

```sh
opendevops
```

Press Enter to skip optional setup prompts. Type `Check my containers` or `Review my Git changes`, review the proposed scope, then type `yes` to collect. You can also ask a single question:

```sh
opendevops "Check my containers"
opendevops chat --snapshots examples/rollout --namespace staging "Why did my deployment fail?"
```

The second example runs from a checkout without a cluster. Offline routing recognizes English and Russian keywords. For model-based routing and follow-up questions, start a local server such as Ollama, then run:

```sh
opendevops models
opendevops setup --provider local --model qwen2.5:7b
opendevops chat
```

Replace `qwen2.5:7b` with an installed ID. [Chat and local models](docs/chat.md) covers LM Studio, llama.cpp, OpenAI and the information shared with each provider.

## Let the model choose the next check

With a model that supports function calling, use `/agent` in chat, or run this example from a checkout:

```sh
opendevops chat --agent --snapshots examples/rollout --namespace staging \
  "Inspect Helm releases first. If one failed, check pods and events. What should I verify?"
```

The CLI asks for `yes` before **each** batch. The model receives check names and aggregate rule counts and can request another check or explain the evidence. [Investigation limits and examples](docs/chat.md#multi-step-investigations)

## Split an investigation across specialists

```sh
opendevops team --allow pods,events,releases,disk --budget 4 \
  --snapshots examples/rollout --namespace staging \
  --linux-snapshots examples/linux/incident --run "Check the rollout and disk"
```

Review the assignments and type `yes`. The rollout and Linux specialists work in parallel. Each reports its own findings; the coordinator highlights conflicting signals. Add `--provider local --ask "What should I verify first?"` before the request for independent model explanations. [See the six roles or connect an MCP client to selected snapshots](docs/team.md).

## Continue an investigation after a restart

From a checkout, run the first command and confirm the plan. Replace `ID` with the printed session ID:

```sh
opendevops chat --provider offline --save --snapshots examples/rollout --namespace staging "Check the rollout"
opendevops sessions list
opendevops chat --provider offline --resume ID --snapshots examples/rollout --namespace staging
```

Type `/history` to see the recorded findings or `/rerun` to compare them with a freshly confirmed report. With a model selected, `/ask` can explain the last report. [Local snapshots](docs/sessions.md) are opt-in, expire after seven days by default and contain no transcript, targets or approvals.

## Inspect a Linux host

Check a systemd service, root filesystem usage and CPU, memory and I/O pressure. Replay an incident from a checkout, then type `yes`:

```sh
opendevops chat --provider offline --linux-snapshots examples/linux/incident "Check Linux"
```

For a live server, [configure a verified SSH host](docs/ssh.md) and a non-root identity. The CLI previews the checks before connecting.

## Check virtual machines across clouds

Use AWS, Google Cloud, Azure, Yandex Cloud, Selectel and VK Cloud in one investigation or select just the providers you need. Try the [sample inventories](examples/cloud) from a checkout:

```sh
opendevops chat --provider offline --cloud-snapshots examples/cloud "Check Yandex Cloud, Selectel and VK Cloud"
opendevops plan --cloud-snapshots examples/cloud --run --json "Check VMs"
```

Confirm each plan with `yes`. The first reports two providers with failed VMs and one with an unknown state. The second covers all six providers. For live checks, [sign in with the provider CLI and supply explicit scope flags](docs/cloud.md).

## Match metrics and logs to a rollout

Replay the [synthetic outage](examples/rollout) from a checkout. No cluster, telemetry servers or API credentials are required.

```sh
opendevops plan --snapshots examples/rollout --namespace staging --until 2026-01-15T12:15:00Z --run "Check rollout, Prometheus, Loki and Grafana"
```

Confirm with `yes`. The failing pod matches one failed scrape target, two error-pattern log lines and one Grafana annotation. `OBS003` flags the match for investigation. See [live endpoints, access and limits](docs/observability.md) to use your own services.

## Preview a Deployment scale change

```sh
opendevops change scale --context lab --namespace staging --name checkout --from 2 --to 3
opendevops change scale --engine terraform --context lab --namespace staging --name checkout --from 2 --to 3
opendevops change scale --engine ansible --context lab --namespace staging --name checkout --from 2 --to 3
```

All three previews work offline. Choose one and add `--run` to review live state and approve a single change. The optional [Terraform and Ansible engines](docs/changes.md#terraform-and-ansible-execution) run built-in local templates to generate the patch. OpenDevOps checks the patch, submits it through `kubectl` with server-side preconditions, verifies the desired count and records a redacted audit trail. See [permissions, approval and conditional recovery](docs/changes.md).

## Propose a Dockerfile fix

Pin a `FROM …:latest` image using a verified digest. Set `DIGEST` to `sha256:` and the 64 hexadecimal digits from your registry. Select the line in a committed Dockerfile:

```sh
opendevops fix --repo . --base main --file Dockerfile --line 1 --digest "$DIGEST"
```

The CLI prints a diff, checks `IMG001` and tests the patch in a temporary directory. Add `--publish OWNER/REPO` to review and approve a new GitHub branch, commit and draft PR. [Try the offline example and review publication safeguards](docs/fixes.md).

## Find the failing CI step

```sh
gh run view "$RUN_ID" --json jobs | opendevops ci --file -
```

Or try `opendevops ci --file examples/ci/failed.json` from a checkout. The report identifies failed jobs, the steps that failed or timed out, and any cancellations or incomplete checks. See [maintainer automation](docs/automation.md) for pull request annotations and release checklists.

## Compare infrastructure plans

The same action counts can hide different changes. Run this example from a checkout with Go 1.26+:

```sh
go run ./cmd/opendevops terraform --file examples/iac/terraform.json --compare examples/iac/opentofu-drift.json
```

Both plans have the same totals. Only one resource has the same ordered actions. Three differ, and each plan contains one resource the other lacks. OpenDevOps compares identities locally and omits resource addresses and values from the report.

## Investigate a deployment

From a checkout, try a multi-step investigation without a cluster or an API key:

```sh
go run ./cmd/opendevops plan --snapshots examples/rollout --namespace staging --run "Why did my deployment fail?"
```

Inspect the three proposed checks, then type `yes`. The report connects the pod's last exit to its warning events and the matching Helm release:

```text
Pod checkout-76bc6
  api waiting: CrashLoopBackOff
  api previous exit: OOMKilled (137)
  Warnings: BackOff
  Helm: checkout revision 12 (failed)
```

Omit `--run` for a preview. The planner uses local keyword matching. To check a live cluster, replace `--snapshots examples/rollout` with `--context NAME`. See [planning and Terraform](docs/planning.md) for all targets and limitations.

## Try a failed rollout

With Go 1.26 or newer:

```sh
git clone https://github.com/sugarisbad/OpenDevOps.git
cd OpenDevOps
go run ./cmd/opendevops diagnose --file examples/rollout.log
```

On the first interactive run, press **Enter** through the optional setup prompts to try this example locally.

```text
OpenDevOps diagnose | 2 findings

[POD002] Image pull failed (line 2)
  Check the image name, tag, registry availability and image pull secret in the workload namespace.

[HELM001] Helm release failed (line 4)
  Compare Helm history and rendered values with the previous revision, then inspect failed hooks and workload events.
```

The Helm timeout is the last error in the log. The earlier image pull failure gives you a place to start. Try `go run ./cmd/opendevops review --file examples/deployment.diff` to see what changed in a sample deployment.

## Install

Download [v2.2.0 binaries and checksums](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.2.0) for Windows x64, macOS Intel or Apple Silicon, and Linux x64 or ARM64. The [support matrix](docs/support.md) includes Windows and macOS instructions. See [troubleshooting](docs/troubleshooting.md) for common installation and runtime errors.

### Linux

No Go toolchain is required. Choose your architecture with `uname -m`.

| Architecture | Debian / Ubuntu | Standalone Linux |
|---|---|---|
| x86-64 (`x86_64`) | [amd64.deb](https://github.com/sugarisbad/OpenDevOps/releases/download/v2.2.0/opendevops_2.2.0_amd64.deb) | [amd64 binary](https://github.com/sugarisbad/OpenDevOps/releases/download/v2.2.0/opendevops-linux-amd64) |
| ARM64 (`aarch64`) | [arm64.deb](https://github.com/sugarisbad/OpenDevOps/releases/download/v2.2.0/opendevops_2.2.0_arm64.deb) | [arm64 binary](https://github.com/sugarisbad/OpenDevOps/releases/download/v2.2.0/opendevops-linux-arm64) |

On Debian or Ubuntu, run these commands from the directory containing the downloaded package:

```sh
sudo apt install "./opendevops_2.2.0_$(dpkg --print-architecture).deb"
opendevops version
```

See the [Linux installation guide](docs/linux.md) for checksum verification, a standalone installation without root privileges and removal instructions.

### Go

```sh
go install github.com/sugarisbad/OpenDevOps/v2/cmd/opendevops@v2.2.0
opendevops version
```

Make sure your Go binary directory is on `PATH`. To build the checked-out source instead, run `go build -o bin/ ./cmd/opendevops`. On Windows, run `.\bin\opendevops.exe --help`.

## First-run setup

Run `opendevops` with no arguments to start the wizard. It also opens on your first interactive report or `check-api` run. Plans, help, version, CI, `--json` and pipes skip automatic setup.

The first tool check lists 12 optional clients without running them. Press Enter to continue, or type a tool name and supply the full path to its executable. Saved logs, patches and snapshots work without these clients. For a live Kubernetes rollout, install `kubectl` and `helm` and configure cluster access. The cluster can be remote.

```sh
opendevops setup --tools
opendevops setup --tool helm --path "/opt/team tools/helm"
opendevops setup --tool helm --reset
```

Replace the example path with your installation. [Discovery order and requirements](docs/tools.md) · [Какие программы нужны и как их найти](docs/tools.ru.md)

Use `opendevops setup` to revisit the optional OpenAI key, AWS profile and Google Cloud project. Run `opendevops setup --status` to see saved settings and the key source. See [setup and headless use](docs/setup.md) for credential storage, provider login and environment overrides.

## Everyday commands

| Task | Command |
|---|---|
| Preview a multi-tool investigation | `opendevops plan --context dev --namespace staging "Check Git and the rollout"` |
| Count Terraform changes locally | `opendevops terraform --file examples/terraform.json --json` |
| Count OpenTofu changes | `opendevops opentofu --file examples/iac/opentofu.json` |
| Inspect failed Ansible tasks | `opendevops ansible --file examples/ansible/failed.json` |
| Check an Argo CD Application | `opendevops gitops --kind argocd --context dev --namespace argocd --name checkout` |
| Inspect an offline Flux Kustomization | `opendevops gitops --kind flux --namespace staging --name checkout --file examples/gitops/flux-drift.json` |
| Review tracked changes against HEAD | `opendevops review` |
| Check the Git index before committing | `opendevops review --staged` |
| Review a branch from its merge base | `opendevops review --base origin/main` |
| Annotate a GitHub Actions run | `opendevops review --base origin/main --github` |
| Gate a build on saved job results | `opendevops ci --file jobs.json --fail-on-finding` |
| Generate a Markdown release checklist | `opendevops checklist --version v1.2.3 --base v1.2.2` |
| Find stopped, restarting or unhealthy containers | `opendevops diagnose --source docker` |
| Inspect pod statuses | `opendevops diagnose --source kubernetes --namespace staging` |
| Check failed or pending releases | `opendevops diagnose --source helm --namespace staging` |
| Read a saved log as JSON | `opendevops diagnose --file rollout.log --json` |
| Gate a CI job on added configuration lines | `git diff HEAD~1 HEAD \| opendevops review --file - --fail-on-finding` |

Live checks use a saved tool path, an absolute `PATH` entry or a standard installation directory. `diagnose` uses the current context; `gitops` and cluster checks in `plan --run` require an explicit context for live access. Direct report commands accept `--file -` for standard input. The limit per input is 2 MiB.

### Optional AI guidance

Save your key with `opendevops setup` or set `OPENAI_API_KEY`, which takes priority. `opendevops check-api` reads model metadata without sending a prompt or generating tokens. A successful response does not establish available credits or permission to generate. To ask a question:

```sh
opendevops diagnose --file examples/rollout.log \
  --ask "Which symptom should I investigate first, and how can I verify it?"
```

`--ask` sends your question verbatim and counts grouped by rule ID and issue title to the [selected model](docs/chat.md). The CLI excludes raw logs, patches, filenames and resource names from the generated summary. Keep sensitive data out of the question. OpenAI requests use the Responses API with `store: false`; set `OPENDEVOPS_MODEL` to override `gpt-5.4-mini`. OpenAI usage is billed to your API account.

### Run the offline checks in Docker

```sh
docker build -t opendevops:local .
docker run --rm -i opendevops:local diagnose --file - < examples/rollout.log
```

The minimal image contains the CLI and CA certificates. Use the native binary for live checks.

## Behavior and limits

- **Infrastructure access:** diagnostics are read-only. `change scale --run` and `incident --run --remediate` use the same separately approved Deployment scale operation. The CLI never runs model-generated commands.
- **Heuristic:** review scans added lines in Dockerfiles, Containerfiles and YAML. Diagnostics recognize known status strings. A clean report does not prove a deployment is healthy.
- **Exit codes:** `0` for success, `1` when `--fail-on-finding` matches in a report or confirmed plan, `2` for cancellation, partial collection, input, tool or API errors. If the optional API request fails, the CLI still prints the local report.
- **Automation:** finding reports support `--json` with `command`, `findings` and optional `advice`. Our [CI workflow](.github/workflows/ci.yml) annotates pull requests with review findings.

## Project

[Rule catalog and evaluations](docs/evaluations.md) · [Roadmap](ROADMAP.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Changelog](CHANGELOG.md)

Licensed under [Apache 2.0](LICENSE).
