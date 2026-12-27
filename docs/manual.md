# OpenDevOps CLI reference · v3.1.0

**English** · [Русский](manual.ru.md) · [Knowledge base](README.md) · [Feature inventory](features.md) · [How-to guides](how-to.md) · [Chat walkthroughs](workflows.md) · [External tools](tools.md)

Use a **direct command** for a known input, **`plan`** to preview a set of checks, or **`chat`** to work interactively. **`team`** runs checks in parallel by specialty. **`incident`** compares a Deployment's desired replica count with an operator-supplied target and can open a separate change review.

## Contents

- [Invocation, help and version](#invocation) · [Confirmation and access](#confirmation-and-access)
- [Configuration](#configuration): [setup](#setup) · [models](#models) · [check-api](#check-api) · [Files and environment](#files-and-environment)
- [Conversation](#chat): [chat and slash commands](#chat) · [Agent mode](#agent-mode) · [sessions and history](#sessions)
- [Direct reports](#direct-reports): [review](#review) · [diagnose](#diagnose) · [ci](#ci) · [checklist](#checklist) · [terraform and opentofu](#terraform-and-opentofu) · [ansible](#ansible) · [gitops](#gitops)
- [Investigations](#plan): [plan](#plan) · [Check catalog](#check-catalog) · [Target flags and snapshots](#target-flags-and-snapshots) · [Kubernetes and Helm](#kubernetes-and-helm) · [Telemetry](#telemetry) · [Cloud VMs](#cloud-vms) · [Linux and SSH](#linux-and-ssh)
- [team](#team) · [incident](#incident) · [mcp](#mcp)
- [change scale](#change-scale) · [fix and GitHub publication](#fix) · [Audit and recovery](#audit-and-recovery)
- [Reports and exit codes](#reports-and-exit-codes)

## Invocation

```text
opendevops
opendevops "REQUEST"
opendevops COMMAND [OPTIONS] [ARGUMENTS]
opendevops help | -h | --help
opendevops version | --version
```

In syntax blocks, `UPPERCASE` denotes a value to replace, `[ ]` optional input, `( )` a group and `|` alternatives. Put flags **after the command and before the request**. Quote a request or question as one argument. Options belong to the indicated command. Use `opendevops COMMAND --help` for commands with flags. Top-level `help` prints the overview; `version` prints the installed version.

With no arguments and all three streams connected to a terminal, OpenDevOps starts chat after any first-run setup. With redirection or nonempty `CI`, it prints help instead. The shortcut takes one multiword argument that does not start with `-`. Use `chat "REQUEST"` for a single word, flags or an explicit chat invocation.

See [installation and checksums](how-to.md#install). For Go 1.26+, install with `go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0`. Run commands using `examples/` from the [v3.1.0 checkout](how-to.md#get-the-examples). Use the installed executable for exit codes. The minimal Docker image supports file/stdin analysis; external CLIs are separate installations.

## Confirmation and access

| Invocation | What it authorizes |
|---|---|
| Direct reports, `models`, `check-api` | Read the specified input or contact the selected service immediately. `--ask` requests model generation. |
| `plan`, `team`, `incident` | Default: validate and preview without opening evidence, executing tools or calling models. `--run` prompts for `yes` before collection, including file replay. |
| Chat | Review each proposed batch or dialog action. Enter lowercase `yes` and press Enter. Other answers cancel at that prompt. A selected model may receive a message **before** the preview. |
| `mcp --serve` | Authorize listed local snapshot reads for the server session, without per-call prompts. |
| `change scale --run`, `incident --run --remediate`, `fix --publish` | Request a live review. Only `approve ID` with the full fresh 64-hex-digit ID shown in that prompt authorizes the reviewed write sequence. The approval window is five minutes. `yes` cannot approve it. |

Confirmation records intent; control of stdin matters. Credentials, filesystem permissions and service policies determine access. `--json` and `CI` never grant approval. A direct `change scale --run` reads live state before the approval prompt; the scale dialog in chat first asks permission to read. A direct `fix --publish` may inspect GitHub before approval.

**Model choice and data source are independent.** `--provider offline` disables model use for that investigation. A confirmed live check can still connect to a cluster, host, cloud or telemetry service. For fully local analysis, use files or the appropriate snapshot directories, select offline chat and omit model questions. Models cannot supply target arguments, execute commands or authorize actions.

## Configuration

### setup

```text
opendevops setup
opendevops setup --install
opendevops setup --connections
opendevops setup --forget NAME
opendevops setup --status
opendevops setup --remove-key
opendevops setup --provider (offline | openai)
opendevops setup --provider local --model ID [--url URL]
opendevops setup --tools
opendevops setup --tool NAME --path ABSOLUTE_PATH
opendevops setup --tool NAME --reset
```

`opendevops` and `opendevops chat` without arguments offer the full wizard on first interactive use, including upgrades without the `guided_setup` marker. Interactive `review`, `diagnose`, `ci`, `terraform`, `opentofu`, `ansible`, `gitops` and `check-api` can also trigger it. Automatic setup stops once `tools.json` exists and the wizard is complete. Chat with flags or a request, nonempty `CI`, redirected streams, help, `--json`, `--github` and `--fail-on-finding` skip automatic setup. Run `opendevops setup` in a terminal to repeat all steps.

- **Paths → installation → connections.** Press Enter at the tool list to save path choices. [`--install`](install-tools.md) opens only the missing-client list. Select names or numbers separated by commas, review the package commands and type exactly `yes` to install. Enter skips installation. Unsupported combinations show manual instructions.
- [`--connections`](connections.md) accepts comma-separated names: `offline`, `local`, `openai`, `github`, `docker`, `kubernetes`, `prometheus`, `loki`, `grafana`, `aws`, `gcp`, `azure`, `yandex`, `selectel`, `vk`, `ssh`. Use `help` or `status` at the menu. Enter keeps a field, `-` clears an optional visible field. Enter or `done` at the menu marks setup complete. Each connection saves separately before any optional login or check; retry failed access with `setup --connections`.
- For `openai`, enter an optional model ID and choose the default for chat and advice **before** entering the key: `y` selects OpenAI, `n` selects offline, Enter keeps the current preference. Selecting OpenAI requires a key. Use only the hidden prompt (`sk-`, at least 16 characters, no whitespace). Unset `OPENAI_API_KEY` before replacing a stored key. Storage uses Windows Credential Manager, macOS Keychain or Linux Secret Service, with no plaintext fallback.
- For GitHub and telemetry, use the hidden prompt for a single bearer token without the `Bearer ` prefix. Enter skips or keeps a token for the same origin. Unset the corresponding environment variable to replace it.
- Optional checks ask `[y/N]`. OpenAI and local models offer a metadata check. With a token, GitHub can read the viewer ID via GraphQL without checking repository permissions. Prometheus, Loki and Grafana can query the last minute with limit `1` in the saved Kubernetes namespace or `default`.
- AWS offers `configure` (`aws configure sso`), `login` (`aws sso login`) or Enter to skip. Google Cloud, Azure and Yandex Cloud offer `gcloud auth login`, `az login` and `yc init`. These commands can change vendor settings. An AWS profile or GCP project alone supports cluster authentication; add a region or zone to save a VM scope.
- Answer `y` or `yes` at `[y/N]` to authorize the displayed action. Access checks include `docker info`, `kubectl auth can-i get pods`, a server list in a named OpenStack cloud and region, or SSH root disk usage. A successful check does not establish all permissions needed for an investigation.
- `--status` shows settings and authentication sources without contacting providers or reading secret values. `OS credential store` is an unverified marker; a variable name means the environment wins. `no saved token` means neither source is configured for that service.
- `--remove-key` deletes only the saved OpenAI key. `--forget NAME` removes one connection and its stored secret; forgetting the selected model provider switches the saved preference to `offline`. Neither command clears environment variables or vendor sessions.
- `--provider` saves a preference. `--model` and `--url` are local-only; a saved local ID or URL can be reused. No provider switch installs a model.
- `--tools` checks files without executing them or saving changes. `--tool NAME` takes exactly one of `--path ABSOLUTE_PATH` to select an executable or `--reset` to restore discovery. Use the order shown. In the wizard, `-` resets a path; press Enter at the tool list to save.

Supported `NAME` values: `git`, `docker`, `kubectl`, `helm`, `ssh`, `terraform`, `ansible-playbook`, `aws`, `gcloud`, `az`, `yc`, `openstack`. Lookup order: saved `override`, absolute local `PATH` entries, `standard` locations, then `missing`. An `unavailable` override blocks fallback until corrected or reset. Supply an executable regular file without arguments. On Windows use `.exe` (required for SSH) or a supported `.cmd`/`.bat` launcher. See [tool discovery and overrides](tools.md).

### models

`opendevops models [--url URL]` lists IDs from `GET /v1/models`. URL precedence: flag, `OPENDEVOPS_LOCAL_URL`, saved URL, `http://127.0.0.1:11434/v1`. Use HTTP on `127.0.0.1`, `localhost` or `[::1]`, explicit port 1–65535 and `/v1` (optional final slash). No credentials, proxy or redirects. Examples: Ollama port 11434, LM Studio 1234, llama.cpp 8080, vLLM 8000.

Use an exact model ID up to 512 ASCII characters. Separate components with `/` or `:`; start each with a letter, digit or `_`, then use letters, digits, `_`, `.` or `-`. Credential-like IDs are rejected. The server must support non-streaming `POST /v1/chat/completions`; a normal answer needs text and `finish_reason: "stop"`. Local generation has a two-minute timeout. A local failure does not switch to OpenAI.

### check-api

`opendevops check-api` takes no options. It verifies the configured local ID is listed or reads OpenAI model metadata (`GET /v1/models/ID`); offline selection returns an error. Discovery and metadata requests have a 15-second timeout. Success does not verify generation, credits or function calling.

OpenAI generation uses the Responses API with `store: false`, a 60-second timeout and a requested maximum of 1,200 output tokens for normal calls. Usage is billed to the API account. Model questions are sent verbatim. Generated summaries contain counts by rule ID and title, excluding raw evidence, filenames, resource names and credentials. Do not put sensitive details in questions. See [model behavior](chat.md).

### Files and environment

The settings directory is `%AppData%\opendevops` on Windows, `~/Library/Application Support/opendevops` on macOS and `$XDG_CONFIG_HOME/opendevops` or `~/.config/opendevops` on Linux.

| Location | Contents |
|---|---|
| `config.json` | Provider, `local_url`, `local_model`, `openai_model`, `aws_profile`, `gcp_project`, `connections` (including paths and scopes), `guided_setup` and credential markers `openai_key_stored` and `token_stored`. No secret values. |
| OS credential store | Service `OpenDevOps`: `openai-api-key` and separate token entries bound to the service and exact origin. |
| `tools.json` | Machine-specific map of executable overrides. `{}` records completion of the tool prompt with automatic discovery. |
| `sessions/ID.json` | Opt-in, versioned [investigation history](#sessions). |
| `changes.jsonl` | Append-only local [change events](#audit-and-recovery). |

| Variable | Effect |
|---|---|
| `CI` | Any nonempty value suppresses automatic setup and bare-launch chat. |
| `OPENDEVOPS_PROVIDER` | `offline`, `local` or `openai`; overrides the saved preference. `chat --provider` takes priority. |
| `OPENAI_API_KEY` | Overrides the keyring. With no provider selection, a key or stored-key marker makes report `--ask` and standalone `check-api` default to OpenAI. Chat still defaults to offline. |
| `OPENDEVOPS_MODEL` | Overrides the saved OpenAI model ID; fallback `gpt-5.4-mini`. |
| `OPENDEVOPS_LOCAL_MODEL`, `OPENDEVOPS_LOCAL_URL` | Override saved local model ID and API root at runtime. |
| `PATH`, `VIRTUAL_ENV` | Executable lookup and additional OpenStack/Ansible locations. |
| `KUBECONFIG` | Overrides the saved absolute kubeconfig path. That file applies to all `kubectl` and Helm calls even without `--saved`. |
| `AWS_PROFILE`, `AWS_DEFAULT_PROFILE`, `CLOUDSDK_CORE_PROJECT` | Take priority over saved cluster authentication defaults. |
| `OPENDEVOPS_PROMETHEUS_TOKEN`, `OPENDEVOPS_LOKI_TOKEN`, `OPENDEVOPS_GRAFANA_TOKEN` | Override stored bearer tokens for the respective [telemetry services](#telemetry), including when you change the destination. |
| `SSH_AUTH_SOCK` | Local SSH agent, e.g. for an already unlocked key. |
| `GH_TOKEN` | Overrides the saved `github` token for `fix --publish`; neither `ci` nor `review --github` needs it. |

`team` and `incident` default to offline regardless of saved or environment provider. For their advice calls select the provider explicitly. See [setup](setup.md) for credential replacement and headless use.

## chat

```text
opendevops chat [--provider offline|local|openai] [--agent] [--save] [--saved]
                [--resume ID] [--ttl DURATION] [TARGETS] ["REQUEST"]
```

Without a request, read one line at a time; with a request, process one turn, including any prompts. The line buffer is 16 KiB; leave room for the newline. `TARGETS` means the [shared flags](#target-flags-and-snapshots). Missing context, GitOps name or infrastructure filenames can be prompted for. Attach cloud, SSH and telemetry scopes at startup. Stdin is reserved for chat, not evidence.

**`--saved` attaches live targets; `--save` writes history.** Only bare interactive `opendevops` or `opendevops chat` outside CI attaches saved targets automatically. To omit them, run `opendevops chat --saved=false`. To include them with a flag or request, use `opendevops chat --provider offline --saved "Check Docker"`. The shortcut `opendevops "REQUEST"` does not attach saved targets.

English and Russian requests can open local dialogs. Otherwise offline chat matches check keywords. With a model, simple checks can match locally; other messages can first go to the model for routing. A model-proposed dialog requires confirmation to open. After successful ordinary checks the model can explain the findings. A normal turn can use two generation calls; displayed usage covers the answer. Starting collection clears the previous advice context even if collection fails.

| At the prompt | Effect |
|---|---|
| `/help`, `/do`, `/do NAME` | Show help, list dialogs, or open a named local dialog. |
| `/ask QUESTION` | Ask the current model directly, using the latest available summary. |
| `/agent QUESTION` | Start one [agent investigation](#agent-mode). |
| `/history`, `/clear` | Show or discard in-memory investigations, including unsaved work. Disk copies are separate. |
| `/save`, `/sessions`, `/resume ID` | Save new observations, list active sessions or replace memory with a saved history. Save or clear unsaved work first. |
| `/rerun` | Preview the last check set as one plan against current targets, confirm again, then compare rule counts locally without replaying model calls. |
| `/exit`, `/quit`, EOF | Leave the prompt. `--save` applies on successful exit. |

**`/do NAME` catalog:** `review`, `diagnose`, `ci`, `checklist`, `team`, `incident`, `scale`, `fix`, `settings`, `provider`, `models`, `check-api`, `history`, `clear`, `save`, `sessions`, `show-session`, `delete-session`, `prune-sessions`, `resume`, `rerun`, `mcp`, `version`, `help`.

Dialog fields are local; a blank required field cancels. `team` and `incident` take exact comma-separated checks, derive the budget and optionally ask a marked model question. `provider` saves a future preference; `check-api` checks the current chat provider. `mcp` shows launch instructions. Snapshot chat disables `scale`, `fix` and live Git diff sources. For credentials use terminal `setup`. See [guided workflows](workflows.md).

### Agent mode

`--agent` uses function calling for requests outside locally matched dialogs. Select `local` or `openai` and a tool-capable model. The first decision may propose `start_workflow`; otherwise `inspect` selects available check names only. Attach infrastructure files, GitOps `--name` and service scopes in advance. Request `events` with `pods` and related signals in one batch for correlation.

Each question allows **three separately confirmed batches, four model calls, five minutes including prompts and 900 requested output tokens per call**. The model receives the question, check names and aggregate observations. Final usage sums the calls. Repeated, parallel, invalid or out-of-scope requests, cancellation and collection failures stop the loop without retry.

### sessions

```text
opendevops sessions [list]
opendevops sessions show ID
opendevops sessions delete ID
opendevops sessions prune
```

`list` shows active snapshots newest first; `show` displays one history. `delete` immediately removes one file, even if expired. `prune` removes valid expired files; no background cleanup runs. Expired sessions cannot be shown or resumed. Deletion does not clear a running chat.

Chat retains the last 20 completed check investigations. A completed agent investigation contributes one combined entry. Declined or failed collections and standalone dialog reports do not become investigations. `/save` writes immediately; `--save` writes on successful exit only if new results exist. Each save creates a new 16-character lowercase hexadecimal ID, retaining older entries still in memory. `--ttl` sets the new lifetime, default `168h`, range `1h`–`720h`.

Files under `sessions/` are plain JSON under 64 KiB (Unix directory `0700`, files `0600`). They contain version, ID, creation and expiration, UTC observations, check types and rule counts. They omit transcripts, targets, credentials, approvals and raw results. `--resume ID` loads history only. Supply targets again. The latest counts may be sent as historical context on a new model question. A count change is meaningful only for comparable inputs. See [sessions](sessions.md).

## Direct reports

Each command below reads its input immediately. `--file -` reads stdin; files and captured inputs are limited to **2 MiB each**. Regular Git, Docker, Kubernetes, Helm and cloud CLI calls have a 30-second timeout. `--json` selects one object on stdout, `--fail-on-finding` enables the finding gate, and `--ask "QUESTION"` requests advice where shown. See [exit codes](#reports-and-exit-codes).

### review

```text
opendevops review [--staged | --base REF | --file PATCH]
                  [--github | [--json] [--ask "QUESTION"]] [--fail-on-finding]
```

Default: tracked changes against `HEAD`, including index and working tree, excluding untracked files. `--staged` reads the index only. `--base REF` compares committed changes from the merge base to `HEAD` (`REF...HEAD`); use one revision, no leading `-` or `..`, with enough Git history. `--file` accepts a unified diff instead. A truncated hunk is an error.

Only added lines are scanned, with new-file line numbers. Filenames match `Dockerfile*`, `*.dockerfile`, `Containerfile`, `*.yaml` or `*.yml` case-insensitively. Rules flag `:latest` (`IMG001`), zero replicas (`K8S001`), `imagePullPolicy: Never` (`K8S002`) and `continue-on-error: true` (`CI001`).

`--github` emits only GitHub Actions `::warning` commands; unsafe paths omit location, and a clean diff produces no output. It excludes `--json` and `--ask` but supports the gate. See [CI automation](automation.md).

### diagnose

```text
opendevops diagnose (--file LOG | --source docker | --source kubernetes [--namespace NS] | --source helm [--namespace NS])
                    [--ask "QUESTION"] [--json] [--fail-on-finding]
```

`--file` scans text, reporting each rule once at its first matching line. Live sources report each rule once per resource. Docker reads names and statuses from `docker ps --all`; Kubernetes reads `kubectl get pods --no-headers`; Helm lists failed and pending releases. Cluster tools use their **current context and namespace** unless the namespace is explicitly supplied. Use `plan` to pin a context.

Signals include repeated crashes, image pulls, memory exits and scheduling failures (`POD001`–`POD004`), nonzero exits/restarts or failed health probes (`CTR001`, `CTR002`), and failed or pending Helm operations (`HELM001`, `HELM002`).

### ci

`opendevops ci --file JOBS [--ask "QUESTION"] [--json] [--fail-on-finding]`

Supply a GitHub Actions REST list-jobs response, `gh run view RUN_ID --json jobs` output or a nonempty array of named jobs. Include every page. `total_count`, when present, must equal the array length. Fetching private jobs externally requires Actions read access. OpenDevOps reads no job logs.

`success` passes; `neutral` and `skipped` count as skipped. Failures, startup failures and timeouts trigger `CI002`; cancellations `CI003`; unfinished, absent or unknown outcomes `CI004`. A status other than `completed`, if supplied, takes priority. Each category yields one finding. `ci.problems` includes affected job names and identifiable failed or timed-out steps. Sensitive-looking labels are redacted; keep secrets out of names.

### checklist

`opendevops checklist --version vX.Y.Z [--base REF | --file PATCH] [--json]`

Use a stable numeric tag with no leading zeros or suffixes. Default diff, `--base` and `--file` match `review`. Output is GitHub Markdown or JSON with unchecked tasks for distinct rules, tests inferred from paths, release and rollback. An empty diff prompts range verification. The command performs no tests, tagging or publication.

### terraform and opentofu

```text
opendevops terraform --file PLAN [--compare TOFU_PLAN] [--json] [--fail-on-finding]
opendevops opentofu --file PLAN [--json] [--fail-on-finding]
```

Supply saved `terraform show -json` or `tofu show -json` output with `format_version` 1.x and `resource_changes`. Only one input may be `-`. Counts cover create, update, delete, replace, read, no-op and forget. Either create/delete order counts as one replacement. Unknown action sequences fail.

`--compare` compares ordered actions by resource address and optional `deposed` key. Missing or duplicate identities fail comparison. `matched`, `changed`, `only_terraform` and `only_opentofu` distinguish agreement from drift (`IAC001`). Standalone counts do not trigger this rule. Values, variables, addresses and outputs stay out of the report. Neither command runs a plan.

### ansible

`opendevops ansible --file CHECK [--json] [--fail-on-finding]`

Supply saved check-mode `ansible.posix.json` callback output with named tasks and `plays[].tasks[].hosts`. Each task counts once per outcome; affected host counts are shown. Changes are informational, failures trigger `ANS001` and unreachable hosts `ANS002`. Private task names are redacted. The CLI neither runs the playbook nor verifies how the file was generated.

### gitops

```text
opendevops gitops --kind (argocd | flux | helmrelease) --name NAME [--namespace NS]
                  (--file JSON | --context NAME) [--json] [--fail-on-finding]
```

Use the controller object's namespace (default `default`). A single Kubernetes object or `v1` List must contain exactly one match by kind, group, name and namespace. Live mode uses `kubectl` with API discovery and `get` on the named resource.

| Kind | Resource | Health test |
|---|---|---|
| `argocd` | `applications.argoproj.io` | `Synced` and `Healthy` |
| `flux` | `kustomizations.kustomize.toolkit.fluxcd.io` | Current-generation `Ready=True`, no active blockers; last applied revision |
| `helmrelease` | `helmreleases.helm.toolkit.fluxcd.io` | Same readiness test; last attempted chart revision |

`GITOPS001` means health was not confirmed, including stale, suspended, terminating or missing status. See [infrastructure inputs](infrastructure.md).

## plan

```text
opendevops plan [--saved] [TARGETS] [--json] [--run [--ask "QUESTION"] [--fail-on-finding]] "REQUEST"
```

English and Russian keywords select a deduplicated set in catalog execution order. Negation is not interpreted. The request supplies no filenames, commands, arguments or resource identifiers. `--run` is required for advice and the gate. The preview may show a missing live cluster context; supply it to run.

```sh
opendevops plan --snapshots examples/rollout --namespace staging --run --json "Check the rollout"
```

Confirm with `yes`. Steps move from `planned` to `ok` or `failed`; interruption leaves subsequent steps `skipped`. Independent checks can complete after a failure. Incomplete collection skips advice and returns `2`. Only the explicit `--ask` question and rule summary go to a model. See [planning](planning.md).

### Check catalog

These are also the literal names for `--allow`. The role names identify [team](#team) assignments and [MCP](#mcp) tools.

| Role | Check names | Selection examples |
|---|---|---|
| `workspace` | `git`, `docker` | Git/diff/patch; Docker/containers |
| `rollout` | `pods`, `events`, `releases`, `argocd`, `flux`, `helmrelease` | Kubernetes/pods/events selects both `pods,events`; Helm selects `releases`; rollout/deployment selects all three. Argo CD, Flux and HelmRelease select controllers. |
| `infrastructure` | `terraform`, `opentofu`, `ansible` | Terraform/tfplan, OpenTofu/tofu, Ansible |
| `telemetry` | `prometheus`, `loki`, `grafana` | Product names; metrics/logs/annotations for attached sources |
| `cloud` | `aws`, `gcp`, `azure`, `yandex`, `selectel`, `vk` | Named providers or VMs for all attached providers |
| `linux` | `service`, `disk`, `pressure` | Linux/SSH or individual service, disk, PSI checks |

### Target flags and snapshots

`chat`, `plan` and `team` accept the flags below. `incident` and `mcp` accept only their documented subsets. `--saved` attaches live targets from `setup --connections` before selecting checks. It does not authorize collection. `plan`, `team` and `incident` require the flag to attach saved targets. `incident` imports only cluster and telemetry settings. `--saved` conflicts with **any** of `--snapshots`, `--cloud-snapshots` and `--linux-snapshots`.

With `--saved`, explicit options take precedence:

- `--namespace` alone keeps the saved context. `--context` suppresses the saved namespace: supply `--namespace` too or accept `default` where supported.
- Each telemetry URL and `--docker-context NAME` overrides its own setting. Use an existing Docker context name from `docker context ls`, not a daemon URL.
- Either flag for a cloud provider replaces that provider's whole pair. Supply both values. Any SSH host, user, port, identity or known-hosts option replaces the saved SSH group; `--service` alone changes only the unit.

For example, `opendevops plan --saved --namespace staging "Check Kubernetes"` previews the saved cluster in `staging`. Check the targets, then add `--run` before the request and confirm with `yes`.

- `--terraform FILE`, `--opentofu FILE`, `--ansible FILE` attach the [saved inputs](#terraform-and-opentofu) above. Use real paths, not `-`. Select both plans together for comparison. In `plan` mention every attached infrastructure file type and use `--name` only with GitOps.
- `--snapshots DIR` replaces cluster, GitOps and telemetry reads. It excludes `--context` and live telemetry URLs. `--cloud-snapshots DIR` and `--linux-snapshots DIR` apply to their own families. **A cloud or Linux directory alone does not supply cluster snapshots.**
- Any snapshot directory excludes live Git and Docker checks. When combining snapshots, provide a directory for each selected family. Cloud and Linux checks cannot use live scopes alongside other snapshots; `team` also requires saved rollout/telemetry inputs alongside cloud or Linux snapshots. Only selected files are read.
- Without snapshots, `git` reviews tracked changes against `HEAD` in the current repository and `docker` inspects all containers in the selected context (current if none attached). Direct `diagnose --source docker` uses the current context.

### Kubernetes and Helm

`--context NAME` selects the kubeconfig context. `--namespace NS` defaults to `default`, except for explicit scale/incident targets. Use a lowercase DNS label of 1–63 letters, digits or hyphens with alphanumeric ends. GitOps and Deployment names are dot-separated labels up to 253 characters in total.

| Check | File in `--snapshots DIR` | Live read |
|---|---|---|
| `pods` | `pods.json`, Kubernetes list with `items` | List pods, including regular and init-container states and previous exits |
| `events` | `events.json`, Kubernetes list with `items` | List warning events for pods |
| `releases` | `releases.json`, Helm JSON array | First page of deployed, failed and pending releases |
| GitOps | `argocd.json`, `flux.json`, `helmrelease.json` | [Named resource](#gitops); one `--name NAME` for all selected controllers |

Grant namespace `list` access for pods/events and appropriate read access to Helm release storage (often Secrets). “Flux HelmRelease” selects only the HelmRelease; add “Kustomization” to select both. Pod warnings join by namespace and UID; Helm links by namespace and `app.kubernetes.io/instance`. A linked revision does not establish cause.

### Telemetry

| Flag | Snapshot | Fixed GET and selection |
|---|---|---|
| `--prometheus URL` | `prometheus.json` | `/api/v1/query_range`: namespace `up` series with a pod label, 60-second steps; latest in-window zero means down (`OBS001`). |
| `--loki URL` | `loki.json` | `/loki/api/v1/query_range`: matching namespace and pod, case-insensitive error/fatal/panic lines, newest first (`OBS002`). |
| `--grafana URL` | `grafana.json` | `/api/annotations`: `namespace:NS` tag; `pod:NAME` enables a pod link. Annotations alone do not trigger a finding. |

Use an HTTPS origin with optional port, no credentials, path prefix, query or fragment. HTTP is allowed only on literal `127.0.0.1` and `[::1]`. No redirects, environment proxies or extra tenant headers. A stored token is available only for the same service and origin (ignoring a trailing slash), even without `--saved`. An environment token goes to the selected origin, so review it before confirming. Allow the listed reads. Each request is limited to 10 seconds and 2 MiB.

- `--window DURATION`: whole minutes from `1m` to `60m`, default `15m`.
- `--until RFC3339`: whole-second end, e.g. `2026-01-15T12:15:00Z`. Required for telemetry replay; otherwise defaults to collection time. Live `incident` always uses a fresh window. Historical telemetry does not rewind Kubernetes.
- `--limit N`: 1–100 per source, default 50. `at_limit` indicates possible truncation. Oversize, partial or warning responses can fail the step.

Replay uses native response JSON in `--snapshots DIR`. Use one cluster per scope: there is no cluster-label filter. `OBS003` links a symptomatic pod to both down scrapes and matching log lines by namespace and exact pod name within a batch, not UID or event timing. Verify identity before drawing conclusions. See [observability](observability.md).

### Cloud VMs

Attach saved VM scopes with `--saved`, supply **both** live flags per provider or use `--cloud-snapshots DIR` with complete native JSON. A generic VM request with this directory selects all six files. Sign in through the relevant provider CLI before live use.

| Check and file | Live flags | CLI, read access and input |
|---|---|---|
| `aws` · `aws.json` | `--aws-profile PROFILE --aws-region REGION` | AWS CLI v2, `ec2:DescribeInstanceStatus`; `InstanceStatuses` object field, no outstanding `NextToken`. |
| `gcp` · `gcp.json` | `--gcp-project PROJECT --gcp-zone ZONE` | `gcloud`, `compute.instances.list`; array with `status`. |
| `azure` · `azure.json` | `--azure-subscription UUID --azure-group GROUP` | `az vm list --show-details`; VM, instance-view and linked network reads; array with `powerState` and `provisioningState`. |
| `yandex` · `yandex.json` | `--yandex-profile PROFILE --yandex-folder ID` | `yc`, folder `compute.auditor`; 20 lowercase letters/digits for folder ID; array with `status`. |
| `selectel` · `selectel.json` | `--selectel-cloud PROFILE --selectel-region REGION` | `openstack`, `compute.server.viewer`; array with `Status`. |
| `vk` · `vk.json` | `--vk-cloud PROFILE --vk-region REGION` | `openstack`, `nova_view`; array with `Status`. |

Profile names use up to 128 ASCII letters, digits, `_`, `.` or `-`, starting with a letter, digit or `_`. GCP project IDs use 6–30 lowercase letters, digits or hyphens, starting with a letter and ending alphanumeric. Azure groups allow up to 90 characters, OpenStack regions 64. Use distinct named project profiles in `clouds.yaml` for Selectel and VK Cloud, OpenStackClient 10.1+ with `--max-items`, and protected credentials such as `secure.yaml`.

Inventory filters the subprocess environment. Provider-specific paths include `AWS_CONFIG_FILE`, `AWS_SHARED_CREDENTIALS_FILE`, `AWS_CA_BUNDLE`, `CLOUDSDK_CONFIG`, `CLOUDSDK_PYTHON` and `AZURE_CONFIG_DIR` for their respective tools. OpenStack runs from the home directory without `OS_*` overrides.

More than 100 VMs per provider fails that check. Each VM counts once: running, stopped, transitional, failed or unknown. Failed/impaired and unknown states trigger `CLOUD001` and `CLOUD002` once per affected provider, respectively. See [cloud access](cloud.md) and [sample files](../examples/cloud).

### Linux and SSH

Use `--linux-snapshots DIR` with the commands' text output, attach saved SSH settings with `--saved` or supply `--ssh-host HOST --ssh-user USER --identity FILE --known-hosts FILE [--ssh-port PORT] [--service NAME.service]`. Use one DNS name or IP, port 1–65535 (default 22), a non-root account (up to 64 characters) and literal local regular files without SSH expansions. Verify the host key independently; use `[host]:port` for a nonstandard port.

OpenSSH uses public-key batch authentication, strict checking against the supplied file, no local SSH configuration or forwarding. The account must read the data without `sudo`. Connection timeout: 5 seconds; command deadline: 15 seconds. A general Linux request selects disk and pressure, plus service when replaying or when a unit is supplied.

| Check and file | Fixed read under `LC_ALL=C` | Finding |
|---|---|---|
| `service` · `service.txt` | `systemctl show` for `LoadState,ActiveState`; literal unit up to 128 characters including `.service`, no templates or wildcards | `LNX001` unless loaded and active |
| `disk` · `disk.txt` | GNU `df -Pk /` | `LNX002` at 90% usage or higher |
| `pressure` · `pressure.txt` | `some` lines with filenames from `/proc/pressure/{cpu,memory,io}` | `LNX003` at `avg60` ≥50% CPU or ≥10% memory or I/O stall time |

PSI measures stalled time, not resource utilization. See [exact SSH commands](ssh.md) and [sample files](../examples/linux).

## team

```text
opendevops team --allow CHECKS [--budget N] [--saved] [TARGETS] [--json]
                [--run [--fail-on-finding] [--provider local|openai --ask "QUESTION"]] "REQUEST"
```

`--allow` is required once: comma-separated, unique lowercase [check names](#check-catalog), without spaces. Include `pods` with `events`. This list limits permission; the request selects the actual checks. One unauthorized check rejects the batch. `--budget` is shared, default 12, range 1–32. Each selected check costs one. These list and budget rules also apply to `incident` and `mcp`.

`team` and `incident` each accept one request up to 4,096 bytes. An optional nonblank question up to 4,096 bytes requires `--run` and explicit `--provider local` or `--provider openai`; otherwise use the default `offline`. After successful collection, each selected role receives one separate call in role order with the question, its role, check names and its own counts. Failure stops subsequent calls.

One `yes` confirms all assignments. Roles collect concurrently within five minutes including confirmation and advice. Results are aggregate (`preview`, `complete` or `incomplete`). Check each role's `failed` list. `coordination.deployed_with_symptoms` counts symptomatic pods linked to deployed Helm releases and `correlated_pods` counts cross-source `OBS003` matches. Use `plan` for individual evidence.

## incident

```text
opendevops incident (--saved [--context NAME] [--namespace NS] | --context NAME --namespace NS
                    | --snapshots DIR --namespace NS) --deployment NAME
                    --from N --to N --allow CHECKS [--budget N] [--name WORKLOAD]
                    [--prometheus URL] [--loki URL] [--grafana URL]
                    [--window DURATION] [--until RFC3339] [--limit N] [--json]
                    [--engine terraform|ansible] [--run [--remediate]
                    [--provider local|openai --ask "QUESTION"]] "REQUEST"
```

Live diagnosis requires both context and namespace. `--saved` can supply both; if overriding `--context`, also pass `--namespace`. Only `rollout` and `telemetry` role checks are allowed. Select and allow at least `pods,events` (e.g. `"Check Kubernetes"`); `"Check the rollout"` also needs `releases`. `--deployment` names the capacity target; `--name` independently selects GitOps. Evidence covers the namespace. Supply distinct decimal replica counts 1–100, as for [change scale](#change-scale).

- Preview validates the request. `--run` asks `yes` to read Scale and perform diagnostics. Live access needs `get` on the named `deployments/scale` plus selected read permissions. Diagnosis alone reports the observed count even if it differs from `--from`.
- Replay also needs a regular `scale.json` (`autoscaling/v1` `Scale`, matching name and namespace, UID, resource version, `spec.replicas`). It excludes live context, endpoints, engine and remediation. `--until` is replay-only here.
- `--remediate` requires live `--run`. A live preview may select an engine; executing it requires remediation. Reserve **two passes** in `--budget` (at least four for pods and events); Scale reads and patches do not count. The ten-minute deadline includes prompts.
- Failed initial checks or advice, an unexpected count or a changed Scale observation block change approval. Only the initial pass can request advice. A verified change or confirmed rollback triggers a second diagnostic pass. A failed follow-up grants no further write.

`observed` is the initial desired count; `desired_delta` is `to - observed`. `before` and `after` are team reports. `rule_delta` shows nonzero differences (after minus before), including `OBS003`, for complete comparisons. `preview`, `diagnosed` and `verified` succeed. For `incomplete`, inspect `change.status` to determine whether a change occurred. See [incident workflow](incidents.md).

## mcp

```text
opendevops mcp --serve --allow CHECKS [--budget N] [--snapshots DIR] [--namespace NS]
               [--name NAME] [--until RFC3339] [--window DURATION] [--limit N]
               [--cloud-snapshots DIR] [--linux-snapshots DIR]
               [--terraform FILE] [--opentofu FILE] [--ansible FILE]
```

Start as a client-managed stdio process. `--serve` authorizes local reads only. Provide stable regular files for every allowed check, preferably via absolute paths. No workspace checks, live endpoints, models or network listener. Only authorized roles appear: `inspect_rollout`, `inspect_telemetry`, `inspect_infrastructure`, `inspect_cloud`, `inspect_linux`.

Each call accepts only a nonempty array of distinct allowed names, e.g. `{"checks":["pods","events"]}`. The single text item contains JSON with `role`, `checks` and `rules`. Calls share no observations and return no partial results. Invalid or over-budget calls reserve nothing; admitted calls consume one budget unit per check even on cancellation or failure.

Newline-delimited JSON-RPC 2.0 supports `initialize`, `notifications/initialized`, `ping`, `tools/list`, `tools/call`, `notifications/cancelled`. Protocols: `2025-11-25`, `2025-06-18`, `2025-03-26`, `2024-11-05`. Use distinct string or integer IDs, one active call. Limits: 16 KiB per message, 256 incoming messages, 16 admitted calls, 30 seconds per call, five minutes per process. See [MCP client configuration](mcp.md).

## infra

```text
opendevops infra --cloud aws|gcp|azure|selectel|vk --account ID --region REGION_OR_GCP_ZONE
  --name NAME --mode managed|k3s --workers N --admin-cidr IPv4/32 --version VERSION
  --node-hourly-cents N [--control-hourly-cents N] --output ABS [--run] [--json]
```

Choose 1–12 workers, a managed minor such as `1.34` or a K3s release such as `v1.34.3+k3s1`. Supply hourly rates in US cents. The K3s estimate includes one additional server VM. Selectel and VK accept `--availability-zone` with the [matching regional flags](infra.md). `--json` includes the rendered files. `--run` requests `yes` to check the destination and `approve ID` to write a new directory. Terraform and Ansible are separate operator steps.

## observe and ops

```text
opendevops observe --kubeconfig ABS --context NAME --namespace NS --name NAME
  --admin-secret NAME [--slack-secret NAME] [--telegram-secret NAME --telegram-chat-id ID]
  [--run] [--json]
opendevops ops --kubeconfig ABS --context NAME [--node NAME] [--target-version 1.NN]
  [--node-hourly-cents N] [--expect-workers N --expect-version VERSION] [--run] [--json]
```

Both preview offline. `observe --run` asks to inspect the namespace, then requests approval to create missing resources and verify readiness. Use existing Secret names in an isolated namespace. `ops --run` asks for read access to estimate capacity and monthly compute charges and preview maintenance. See [monitoring and operations](observe.md).

## delivery and rollout

```text
opendevops delivery --repo DIR --output ABS --base BRANCH --remote HTTPS_GIT_URL
  --name NAME --namespace NS --image REGISTRY/PATH@sha256:HEX --port N --replicas N
  --ci github|gitlab --format manifests|helm --gitops argocd|flux [--run] [--json]
opendevops rollout --kubeconfig ABS --context NAME --namespace NS --name NAME
  --container NAME --from OLD_PINNED_IMAGE --to NEW_PINNED_IMAGE [--run] [--json]
```

See [delivery and recovery](delivery.md). Both commands preview offline. `--run` requests read consent and exact plan approval. Delivery exports to a new directory outside the checkout. Rollout verifies the selected Deployment and allows a conditional restore after failed readiness. Use Git promotion instead for reconciled workloads.

## platform

```text
opendevops platform --kubeconfig ABS --context NAME --namespace NS --name NAME
  --image REGISTRY/PATH@sha256:HEX --port N --replicas N [--max-replicas N]
  [--host FQDN --ingress-class CLASS [--tls-secret NAME] [--external-dns]]
  [--pull-secret NAME] [--object-secret NAME] [--run] [--json]
  [--database postgres|mysql|redis --db-secret NAME --storage-gib N
    [--storage-class NAME] [--snapshot-class NAME] [--restore-from NAME]]
```

Preview [application resources](platform.md) in an existing namespace. `--json` includes the generated manifests. `--run` requests live read consent and exact plan approval. Repeat the original inputs to resume a partial creation. Existing objects are never overwritten.

## provision

```text
opendevops provision (--saved | --profile NAME --folder ID) --name NAME
  --mode managed|k3s --zone ZONE --version VERSION --workers N --admin-cidr IPv4/32
  [--ha] [--public-key FILE --identity FILE --known-hosts FILE] [--destroy] [--run] [--json]
```

Preview [a Yandex Cloud stack](provision.md). K3s needs all three absolute SSH paths. `--saved` imports the Yandex profile and folder. `--run` asks to check live state before a separate `approve ID`. Repeat the original arguments to resume. `--destroy` reviews teardown of resources from that stack's local journal. A cloud operation may keep running if the terminal closes.

## change scale

```text
opendevops change scale --context NAME --namespace NS --name DEPLOYMENT --from N --to N
                        [--engine terraform|ansible] [--dry-run | --run] [--json]
```

Default or `--dry-run`: offline validation only. Supply a context without a leading dash, explicit namespace and Deployment name, expected `spec.replicas` (`--from`) and target (`--to`), distinct decimal integers 1–100. These are desired counts, not ready pods. Check autoscaler and GitOps ownership first.

`--run` opens the audit, reads live Scale and requires the expected count. Use a trusted `kubectl` supporting `--subresource=scale` and Kubernetes `get` and `patch` on `apps` `deployments/scale` for that name. Review the UID, resource version, counts, recovery policy and expiry. After [exact approval](#confirmation-and-access), the runner re-reads Scale. One JSON Patch tests UID, resource version and old count on the server before replacing only `/spec/replicas`. A separate read verifies the original UID and requested count. Check readiness separately.

| Engine | Preparation and approved execution |
|---|---|
| Omitted | Construct the patch natively. |
| `terraform` | Stable Terraform 1.x: prepare a provider-free plan, inspect `show -json`, apply that exact saved plan locally and read the patch output. |
| `ansible` | `ansible-playbook` (supported: ansible-core 2.20+ on Unix): check then run a built-in localhost play with fixed inventory. Use Linux OpenDevOps and Ansible together in WSL on Windows. |

Only built-in templates run. External engines use a private temporary workspace and 30-second subprocess timeouts. Versions, executable and workspace checks bind preparation to approval (up to 512 MiB per executable, 128 workspace entries and 8 MiB of workspace data). The patch must match the same three tests and replacement. Only `kubectl` submits it. See [controlled changes and RBAC](changes.md).

## fix

```text
opendevops fix --repo DIR --base BRANCH --file PATH --line N --digest sha256:HEX
               [--patch | [--json] [--publish OWNER/REPO]]
```

Select a SHA-1 Git repository root, an explicit local branch (up to 255 characters, not `HEAD`, `refs/...` or a revision expression), and a tracked non-executable regular UTF-8 file. Use a simple repository-relative `/` path up to 1,024 characters: `Dockerfile`, `Dockerfile.suffix` or `prefix.Dockerfile`. The one-based line at that commit must be a literal standalone `FROM image:latest`. Variables and ambiguous continuations or heredocs are rejected.

Supply an independently verified digest with 64 lowercase hex digits after `sha256:`. The CLI replaces the tag with `@sha256:…`, verifies that `IMG001` matches before the change and clears afterward, applies the patch to a private copy and compares bytes. `tested` does not verify the registry or build. The working tree and index are not edited. `--patch` prints only the tested zero-context diff (Git `--unidiff-zero`); it excludes JSON and publication.

`--publish OWNER/REPO` selects GitHub.com explicitly, not `origin` or a clone URL. Use `GH_TOKEN` or the token saved for `github` (`https://api.github.com`) with read/write access to contents and pull requests. The base branch and commit must match. After exact approval the CLI creates a fresh `opendevops/pin-…` branch, commits the full updated file (maximum 1 MiB vs 2 MiB locally) and opens a draft PR. It never merges. GitHub requests have a 30-second timeout.

Local input, repository identity, base and expected head are rechecked before each write. Branch creation requires an absent ref and commit creation checks `expectedHeadOid`. Draft creation uses branch names without an atomic SHA condition; returned SHAs are checked. Inspect the branch, commits and PRs on any uncertain outcome. See [publication safeguards](fixes.md).

## Audit and recovery

`changes.jsonl` records synced events for live scale and publication attempts: UTC time, operation (`scale-deployment` or `pin-image`), plan ID and stage; scale also records counts and optional engine. Targets and raw output are omitted. Protect the file (Unix `0600`, inherited Windows ACLs); it is not tamper-proof. A failed audit can return `2` even after a verified change. A `*_started` record without a terminal result is unresolved.

| Status or situation | Interpretation and response |
|---|---|
| `declined`, `expired`, `cancelled`, `stale`, `read_failed`, `engine_failed`, `test_failed` | Review stopped or preparation failed. Check the target before a new review. Earlier GitHub stages may already exist. |
| `verified`, `draft_created` | Desired count confirmed or draft created. Verify application readiness or review the draft separately. |
| `write_uncertain`, `rollback_skipped`, `rollback_uncertain` | Inspect live Scale and cluster audit before another attempt. There is no blind retry. |
| `rolled_back` | After a confirmed write and failed verification read, a conditional reverse patch tested the exact returned UID, version and count. A new read confirmed restoration. Exit `2`. |
| `branch_uncertain`, `commit_uncertain`, `draft_uncertain` | Inspect GitHub before cleanup. No automatic retry or reversal. |

An intervening update can prevent rollback. A process crash cannot initiate recovery. To undo a previously verified scale later, read the current desired count and obtain a fresh approval for the reverse change.

## Reports and exit codes

Parse stdout and stderr separately. `--json` writes a single object when a report is available. Errors and prompts go to stderr; early failures may produce no report. Text output can change. Use the [report schema](schema/report-v1.json) and [compatibility contract](compatibility.md), tolerate unknown fields and handle absent optional data.

| `command` | Main JSON fields, some conditional |
|---|---|
| `review`, `diagnose`, `ci` | `findings`, `advice`; `ci` adds job counts and `problems` under `ci`. |
| `terraform`, `opentofu`, `ansible`, `gitops`, `plan` | `steps`, `findings`, relevant `terraform`, `opentofu`, `comparison`, `ansible`, `gitops`; `plan` can add `evidence`, `telemetry`, `inventory`, `linux`, `advice`. |
| `checklist` | `version`, `rule_counts`, `tasks` with `section`, `text`, `checked`. |
| `team` | `status`, `budget`, `assignments`, `results`, `coordination`, per-role `advice`. |
| `incident` | `status`, `from`, `to`, `engine`, `remediate`, `replay`, `assignments`, `observed`, `desired_delta`, `before`, `change`, `after`, `rule_delta`; no `target`. |
| `change` | `operation`, `target`, `from`, `to`, `status`, `plan_id`, `engine`, `tool_version`, `kubectl_version`, `input_sha256`, `workspace_sha256`. |
| `fix` | `repo`, `base`, `base_sha`, `file`, `line`, `digest`, `diff`, `tests`, `status`, `destination`, `branch`, `plan_id`, `commit`, `pull_request`. |

A finding has `id`, `issue`, `action`, `line` (possibly zero), optional `file` or `resource`. Route by [rule ID](evaluations.md), not message text. Steps contain `kind`, `target`, `status` and optional `error`. Advice includes `model`, `text`, `input_tokens`, `output_tokens`. Local outputs and prompts can expose targets, names, paths and diffs. Empty findings mean no matching rules, not proof of health.

| Exit | Meaning |
|---|---|
| `0` | Success, including preview and findings without a gate. Check the status to distinguish preview from execution. |
| `1` | At least one finding with `--fail-on-finding` on a supported report or confirmed `plan`/`team`. |
| `2` | Invalid arguments/input, cancellation, partial collection, tool/API, approval, execution, recovery or audit error. Errors take precedence over the gate. Local results may still be printed if advice fails. |

[Back to contents](#contents) · [Troubleshooting](troubleshooting.md)

## Project inventory preview

Run `opendevops project scan --root .` at a trusted Git root. The command returns schema 1 JSON with counts of recognized file names and environment directory hints. It enumerates up to 10,000 entries at depth 12 with a ten-second cooperative deadline. The scan skips nested Git trees, symbolic links, common dependency and generated directories and private metadata. It never reads file contents or executes repository commands. Names are hints, not validated service dependencies or authorized targets. An incomplete scan returns exit 2 and cannot be saved from the CLI.

Use `--save NEW_FILE` to review and explicitly confirm a new descriptor in a private directory. Existing files are never overwritten. No data is attached to a model or persisted automatically.

### Opt-in dependency graph

Use `opendevops project scan --root . --graph` on a trusted checkout. This explicitly reads recognized Compose files, Chart.yaml and deployment, service and ingress YAML files. For a local view add `--names`. This exposes identifiers that can be sensitive. It cannot be combined with --save. Never share that output without review. Default IDs and origin hashes are pseudonymous, not anonymous.

The optional graph adds nodes and directed edges to the existing descriptor. Compose depends_on is confined to one file. Helm requires uses declared chart dependencies. Ingress routes_to and Service selects use the same directory and namespace, matching all selector labels. An origin is the first 16 hexadecimal characters of the SHA-256 of the slash-separated relative filename, with one-based source lines. Unresolved targets are counted. The graph describes declared links, not runtime traffic or validated availability.

No interpolation, Helm rendering, secret expansion, external includes, anchors, executable plugins or network requests. The scanner uses the YAML node parser already pinned in go.sum to avoid executing custom decoders or interpreting comments as configuration. Limits include 128 selected files, 256 KiB per file, 2 MiB total, 64 documents and 12,000 nodes per file, depth 48, 512 services and 2,048 edges. Invalid or unsupported documents and ambiguous duplicate identities produce a partial report that cannot be saved. Nonstandard file names, overlays and generated manifests may be absent.

## Local project memory

Project memory is opt-in. Run these commands in a trusted Git checkout. Use the same explicit environment for each step. The ID comes from the JSON returned by remember.

~~~sh
opendevops project remember --root . --env staging --graph --incident examples/cloud/ru-release.json --ttl 24h
opendevops project history --root . --env staging
opendevops project history --root . --env staging --id EVENT_ID
opendevops chat --agent --provider offline --regional-project . --regional-env staging --regional-event EVENT_ID --regional-snapshot examples/cloud/ru-release.json "Compare this release"
opendevops project forget --root . --env staging --id EVENT_ID
opendevops project prune --root . --env staging
~~~

A preview on stderr requires yes before saving. By default remember uses metadata. Add --graph for the pseudonymous graph, or use --import FILE to migrate a reviewed schema 1 scan to a new version 2 event without changing the original. The imported descriptor and incident are operator-selected. Their relationship to the project is not verified. Unsupported schemas, incomplete graphs, raw names, unknown fields and out-of-vocabulary statuses are rejected. Remember stores normalized status labels, never incident input, command arguments or credentials.

Events live beneath the OS configuration directory in opendevops/project-HASH. The hash covers the resolved checkout path and explicit environment. Separate worktrees are separate histories. Moving a checkout changes the key. Reusing a path can surface old observations. Environment names use lowercase letters, digits and hyphens and start with a letter. These are partitions for one OS user, not a multi-user authorization mechanism. Keep the configuration directory private, particularly on Windows where directory ACLs apply.

History is chronological. Records expire after seven days by default (1h through 720h). Expired records are hidden until confirmed prune removes them. No background process runs. An unreadable record is listed under invalid_ids and never interpreted. Delete a damaged regular record by its explicit ID with forget, then create a fresh inventory. A SHA-256 checksum detects accidental damage, not malicious local edits. No automatic deletion of damaged records. Each event is below 512 KiB and a full listing is limited to 256 directory entries. Use an explicit ID or prune before listing larger histories.

The chat comparison uses an explicit project, environment and event together. It displays historical counts and matching statuses locally. It never restores permissions, runs historical commands, infers that two targets are identical or includes saved data in model requests. Use independent checks before acting.

Storage decision: immutable JSON events reuse the existing session directory and private file checks. For bounded single-user histories they allow offline inspection and independent corruption recovery without a database driver. Reassess SQLite when concurrent writers, cross-project search or larger indexed histories are required.

## Batch fixes

Run `opendevops fix batch --repo . --base main --commit FULL_SHA < edits.json` in a POSIX shell or pipe `Get-Content -Raw edits.json` to that command without redirection in PowerShell. Example input (replace the placeholder digest with one independently verified for the image):

```json
[{"path":"Dockerfile","line":1,"digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
 {"path":"deployment.yaml","line":12,"port":8080}]
```

Supply 2-8 distinct committed files, one edit per file, up to 16 KiB of JSON. Only literal Dockerfile FROM :latest pins and numeric HTTP readiness ports in a single apps/v1 Deployment named deployment.yaml or deployment.yml are supported. The target port must match the container's sole declared TCP port. Verify the intended endpoint independently. The validator cannot prove registry availability, runtime health or application behavior.

The preview uses the exact local branch SHA and ignores staged and unstaged edits. It runs static checks and Git apply in a new temporary Git worktree without repository hooks, executable project tests, inherited credentials or checkout filters. A failed edit rejects the entire set. The worktree is discarded on return. Review stdout as a zero-context diff before sharing it, as image references and paths can be private. Regenerate against a fresh SHA after conflicts.

### Reviewed batch publication

Preview first. For a deliberate GitHub operation replace input redirection with `--edits '<JSON array>' --publish OWNER/REPO`. Use only non-secret paths, ports and digests in process arguments. stdin is reserved for the exact interactive approval. This uses the GitHub credential configured for single-file fixes. The destination must already have the identical base commit. Review the full diff, repository, branch and expiry before typing `approve PLAN_ID`. One approval covers creating the displayed branch, sending the complete reviewed files (1 MiB total limit) in one expected-head commit and opening a draft. This can trigger repository workflows. There is no automatic merge.

After publication run `opendevops fix checks OWNER/REPO COMMIT_SHA` with the new commit SHA. This is a read-only, one-shot GitHub status rollup. Only SUCCESS exits zero. Missing, pending, unexpected and failed checks do not authorize further action. Inspect required jobs separately, including cancelled runners. A rollup alone cannot prove all required platforms passed.

A local failure discards the scratch tree. For a remote conflict or uncertain request, stop and inspect the displayed branch, commit and draft before retrying. Do not reuse an approval. If the base has moved, regenerate the preview. If abandoning a partial publication, compare the branch tip and ownership with the audit trail, check for other contributors, then have the owner explicitly close any draft and remove only their unchanged proposal branch. No automatic remote deletion or retry is attempted.

## Service evidence

Run `opendevops service-check < examples/cloud/service-check.json` or `Get-Content -Raw examples/cloud/service-check.json | opendevops service-check` on PowerShell. Use the [synthetic pair](../examples/cloud/service-check.json) as the input schema. A zero exit code means analysis completed. Read the observation separately.

Supply after and optionally before (2 MiB total). Match cluster, namespace, service, container and release, with strictly increasing RFC3339 timestamps. Pod UIDs may change between samples. Supply the Pod and scoped EndpointSlice list, Warning events, optional helm history JSON (32 revisions maximum, matched by the pod instance label), kube-dns EndpointSlices, Node, mounted PVC list, Ingress with a matching rule, pods/get SelfSubjectAccessReview and an independently measured service indicator boolean. Only include evidence from the same target and measurement window. This input is operator-attested. Do not share raw inputs or store real logs in the repository.

`opendevops service-check --run --kubeconfig ABS --context NAME --namespace NS --service NAME --pod NAME --container NAME` reads namespace identity, the Pod, selected EndpointSlices and events using a trusted kubeconfig. Add `--previous` only for a specific container's previous logs (one hour, 100 lines, 16 KiB). The command rechecks pod UID and namespace scope, emits only symptom IDs and normalized fields and does not send logs to a model. Add `--helm-release NAME` for read-only Helm history when the pod instance label matches. Helm may require access to namespace Secrets. Only use a trusted context with existing access. Output is capped at 32 revisions and 256 KiB, retaining revision numbers and normalized statuses only. No node, DNS, Helm, RBAC, PVC, Ingress or external indicator reads are implicit. Missing access fails the read.

A positive observation requires a running Ready pod, a ready container, a nonterminating ready endpoint with matching Pod UID and a positive service indicator. An absent indicator cannot prove recovery. The observation concerns one target only. A configured probe does not establish probe correctness. DNS endpoint availability does not prove resolution. History and previous warnings are context, not causal proof. Live mode deliberately leaves the indicator unknown.

## Local chart comparison

With a trusted Helm executable run `opendevops chart-check < examples/cloud/chart-check.json` or `Get-Content -Raw examples/cloud/chart-check.json | opendevops chart-check`. The [fixture](../examples/cloud/chart-check.json) contains two file maps, before and after. Supply trusted local revisions only, up to 2 MiB combined and 64 files each. Allowed files are Chart.yaml, values.yaml and simple templates/*.yaml or templates/*.tpl. Vendor dependencies, archives and nested directories are unsupported.

The command stages text in temporary private directories and runs Helm lint --strict and client-side template with fixed arguments within 40 seconds. No dependency updates, kubeconfig credentials or inherited plugins are used. The temporary directory is not an OS sandbox. Review third-party templates before running them. Only aggregate changes keyed by kind, namespace and name are returned for Deployments, StatefulSets, DaemonSets, Services, Ingresses, PVCs, Jobs and CronJobs. All other documents, including Secrets and ConfigMaps, count as suppressed. Neither values nor diagnostics are echoed. Changes in nondeterministic templates can affect counts. This compares local renders, not deployed manifests or cluster health.

## Runtime checks

Use `opendevops runtime-check --kind compose < examples/cloud/compose-check.json` or pipe `Get-Content -Raw examples/cloud/compose-check.json` to the same command without redirection. Offline stdin is limited to 2 MiB. The [fixture](../examples/cloud/compose-check.json) shows the projected array schema. Do not pipe full docker inspect output or share environment variables. Reports identify rows by zero-based input order. A successful analysis can contain adverse signals.

For an explicit live read use `opendevops runtime-check --kind compose --run --docker-context NAME --ids FULL_ID,FULL_ID` and confirm the displayed targets. Use a trusted Docker context. The CLI calls docker container inspect with a fixed projection for 1-32 immutable IDs. It checks Compose project consistency, health, state, historical restart counts and network attachment without loading a Compose file or requesting environment values in the formatted output. The Docker daemon still requires inspect permission. Missing health checks are unconfigured. Restart history alone does not establish a crash loop. Network membership does not prove reachability.

Linux samples accept raw stdout of one check at a time. For remote use, append `--run --host HOST --user USER --port 22 --known-hosts FILE --identity FILE` and confirm the read. Use a dedicated non-root account, pinned host key and explicit key file. No password prompts, forwarding or arbitrary commands are supported.

| Kind | Offline evidence | Extra live flag |
|---|---|---|
| service | systemctl show LoadState and ActiveState lines | --target web.service |
| disk | df -Pk / | none |
| pressure | CPU, memory and IO PSI some rows with /proc/pressure filenames | none |
| memory | MemTotal and MemAvailable lines from /proc/meminfo in kB | none |
| certificate | openssl x509 -noout -enddate output in GMT | --target demo.crt |

Memory below 10 percent available is flagged. The certificate check accepts only .crt or .pem basenames under /etc/ssl/certs and evaluates the first certificate against the local clock with a 30-day warning window. It does not verify a remote TLS endpoint or chain. Missing PSI, non-systemd hosts, inaccessible files, unsupported /usr/bin paths and nonstandard OpenSSL output can prevent a reading. Astra Linux, ALT and RED OS each require independent test runs before claiming support.

## IaC and Ansible review

Use stdin for these local checks. Limit input to 2 MiB. Exit 0 means no blocking rule matched, 1 means review required and 2 means invalid input or tool failure. No result authorizes apply. Keep original exports private, including show JSON with sensitive values and Ansible results. Only aggregate evidence is printed.

### Saved-plan risk

Run `opendevops iac-check < examples/iac/risk.json` or `Get-Content -Raw examples/iac/risk.json | opendevops iac-check`. Supply Terraform or OpenTofu show JSON from a saved plan (format 1.x) or a [pair](../examples/iac/risk.json) with plan and baseline. The baseline must come from a separately reviewed plan for the same scope. The tool cannot authenticate it or verify state freshness. Use the raw plan without a baseline for a stricter check.

A delete, replacement in either order or forget requires an identical ordered action list for the same resource address and deposed key in the baseline. Every unmatched destructive operation and each reported resource drift entry blocks the check. Module groups are returned in order of first occurrence, without addresses. The check covers resource actions, not field-level changes, output changes or provider behavior. Incomplete, errored, deferred, ambiguous duplicate-key and unknown-action inputs are rejected. Empty resource_changes arrays are allowed. Case-insensitive duplicate detection can reject case-distinct user keys.

For a disposable local tool test use `opendevops iac-check --local-tool ABSOLUTE_PATH --sha256 TRUSTED_LOWERCASE_SHA256 --replicas 2`. Use a trusted Terraform or tofu executable and an independently verified digest. Only a generated terraform_data resource with numeric input is supported. A private copy of the pinned executable runs fmt -check, validate, plan with refresh disabled, then show -json on the saved plan. No project files, external providers, remote state or apply are used. The temporary directory is removed on return. This checks the local toolchain only.

### Inventory and recap

Run `opendevops ansible-check < examples/ansible/recap.json` with an [inventory and check pair](../examples/ansible/recap.json). Provide already exported ansible-inventory --list groups with hosts arrays scoped to the expected targets and ansible.posix.json results under check. Task failures, unreachable results, failed recap counters or missing inventory hosts block the check. Unexpected hosts and incomplete counters invalidate it. Diff records are counted without showing content. Host aliases must match exactly. This does not run inventory plugins or playbooks or establish that a supplied result came from check mode.

## Self-hosted task panel

The optional panel ships inside the Go binary. It runs separately from the static offline WASM site. No public listener, account, cloud API or external asset is needed. Run one process under a dedicated unprivileged user. Use snapshots you have reviewed locally. The result is an assertion by the selected runner, never proof that an environment is safe.

### Access and first run

1. In a secret manager create three independent random 32-byte values encoded as 64 lowercase hex characters. Keep each value with its intended role. Hash the 64 ASCII characters of each token using SHA-256, without a trailing newline. Store only the lowercase digest in an owner-only configuration file outside the checkout. To compute a digest locally with Python, use `python -c "import getpass,hashlib; print(hashlib.sha256(getpass.getpass().encode('ascii')).hexdigest())"` in a private terminal with hidden input.
2. Use one whitespace-delimited line per identity. The fields are project, role and digest. For example, replace the placeholders below with hashes. Projects start with a lowercase letter and contain up to 32 lowercase letters, digits or hyphens. Each project supports one credential per role. Do not reuse tokens.
3. Run `opendevops tasks serve < access.txt` in a POSIX shell or `Get-Content -Raw access.txt | opendevops tasks serve` in PowerShell. Visit the printed origin (default http://127.0.0.1:8787). Sign in with project and operator token. Never enter a runner credential or infrastructure key in the panel. Use a private profile with credential saving disabled. Disconnect clears the panel's in-memory session.
4. Queue a check. On the trusted runner inject its separate OPENDEVOPS_RUNNER_TOKEN through the local secret manager for this process only. Supply the corresponding local evidence on stdin. The outbound runner claims at most one pending job of that type, oldest first. It never listens for incoming connections.

```text
demo operator OPERATOR_SHA256
demo viewer VIEWER_SHA256
demo runner RUNNER_SHA256
```

```sh
opendevops tasks runner --project demo --action iac < examples/iac/risk.json
opendevops tasks runner --project demo --action ansible < examples/ansible/recap.json
echo '["CI002","ANS001"]' | opendevops tasks runner --project demo --action triage --local-url http://127.0.0.1:1234/v1 --model LOCAL_MODEL
```

IaC reports the sum of unexpected destructive actions and drift entries. Ansible counts failures, unreachable results and missing hosts. A blocked task can have zero count when only task-level failures were observed. See [review limitations](#iac-and-ansible-review). An explicit triage invocation authorizes one local AI request using 2-10 catalog IDs chosen on the runner. Only a selected ID may be returned. No remote fallback. The server cannot supply model URLs, files, arguments or commands. Exit 0 on the runner means idle or acknowledged delivery. Inspect the reported state separately.

### Task protocol

GET /epoch returns a public per-process nonce. POST /v1/PROJECT/OP uses Content-Type application/json, Authorization Bearer and a flat JSON array of strings up to 1024 bytes. Use no cookies or query parameters. Mutations require X-Request-ID in the form EPOCH.UNIX_SECONDS.RANDOM_HEX_32. Use a new random value and synchronized clocks within 30 seconds. Repeated IDs and expired requests fail. Never retry uncertain mutations with a fresh ID before inspecting history.

| Operation | Role | Array elements |
|---|---|---|
| history | operator or viewer | empty |
| stream | operator or viewer | task ID, 15-second NDJSON window |
| submit | operator | iac, ansible or triage |
| cancel | operator | active task ID |
| revoke | operator | empty, cancels pending work and disables this project's runner until restart by default, across restarts with the same journal |
| claim | runner | chosen action |
| finish | runner | task ID, one-use lease, state, decimal count or advisory rule ID |

Limits include 60 authenticated requests per minute per identity, three streams per identity and 32 concurrent requests. Tasks expire after two minutes or at most 30 seconds from claim, checked on access. Expired leases are never reassigned automatically. A disconnect may leave work leased until expiry. Cancellation rejects late delivery. It cannot terminate already running local computation. No mutation or approval of infrastructure changes exists in this panel.

### Installation, rollback and trust

Copy the verified binary and separately protected access configuration to an isolated host. No registry is required. Keep the listener on loopback. If intentionally deploying on a private network use a literal host IP and port with --listen, --tls-cert and --tls-key. The server requires TLS 1.3 off loopback and rejects wildcard binds. Use an IP SAN certificate, restrict network access and trust the CA explicitly in the browser. Set --server https://IP:PORT and --ca FILE on the runner. Never disable certificate checks. Do not log request headers or bodies.

Before upgrading, drain tasks and preserve the known-good binary, manifests, CA and protected configuration with their checksums. Back up server keys separately in a secret store. Reconcile revoked credentials before every restart or restore. In-memory revocation is lost on restart. Replace compromised digests in all retained configurations. Task history (64 tasks per project), replay windows and audit (256 events per project) are memory only and cannot be restored. These defaults apply without a journal. See the optional local journal below.

Test the candidate on loopback with isolated credentials first. If startup or authorization fails, stop it and restore the verified previous binary and current reviewed access configuration. Check read-only history and a synthetic task before accepting work. The local smoke test `python scripts/test_task_upgrade.py PATH_TO_TRUSTED_BINARY` simulates a rejected configuration and restore using one build. Real cross-version migration and disconnected image registry delivery remain unverified.

### Scoped alert replay and local monitoring

Run `opendevops alerts < examples/cloud/alert-stream.json` in a shell with stdin redirection. Supply 1–60 ascending UTC observations for one namespace and one cluster (2 MiB total). Each observation embeds the Alertmanager v2 alerts array and optionally Prometheus up matrix, Loki error streams and Grafana annotations for the preceding five minutes. Use one cluster per source. Namespace and pod alone cannot distinguish clusters. Align source clocks. Raw snapshots may contain secrets and must stay private.

For one live batch use `opendevops alerts --run --namespace demo --alertmanager https://alerts.example.org --prometheus https://metrics.example.org --grafana https://grafana.example.org --loki https://logs.example.org`. Remove optional endpoints as needed. Review destinations before typing yes. Use only authorized endpoints. OPENDEVOPS_ALERTMANAGER_TOKEN requires matching OPENDEVOPS_ALERTMANAGER_URL over HTTPS. One GET per configured origin entry, 40 seconds overall, 2 MiB per response, 100 telemetry results per source. At limit, treat evidence as incomplete. No notification or remediation is sent.

For bounded local polling run `opendevops alerts --watch frame.json --every 10s --rounds 6`. Atomically replace the regular file with one observation object and a newer timestamp. Intervals range from 10 seconds to one hour, up to 60 polls. Equal timestamps are skipped. Ctrl-C stops the process. No scheduler is installed. Each process starts a fresh window.

At most 1000 rows per observation and 256 groups per window. Fingerprints deduplicate within observations. Groups use cluster, alert name and service (pod fallback). Quiet marks repeats within ten minutes of the last non-quiet observation. Group IDs are local to the window. Counts support next checks only. Missing or expired alerts never establish recovery.

### Task roles and optional local journal

In addition to viewer, operator and runner, configure advisor for triage submissions only or automation-iac for iac submissions only. Both can read project history and streams. Neither can cancel, revoke or claim. Only offline analysis is available. A signed-in operator request is not independent approval for infrastructure changes.

Use `opendevops tasks serve --journal /absolute/private/audit.log --init-journal` with the normal accounts on stdin once. Use a native absolute path on Windows. On restart omit --init-journal and keep the same protected path and project names. Restrict the directory to the service account. The append-only application log records project, UTC, role, task ID and state. The broker syncs events before acknowledgement, restores the last 256 events per project and preserves runner revocation. Tasks and leases are never resumed. A missing log, invalid record or existing lock prevents startup. After an abrupt exit verify no broker is running and inspect the log before removing a stale .lock sidecar.

At 8 MiB or on write failure stop service, preserve evidence and reconcile revocations before recovery. The broker rejects further task operations after a failed append. Monitor size proactively. Checksums detect accidental changes but cannot prevent privileged rewrites or removal of complete trailing records. Protect backups separately. No automated rotation, immutable storage or HA is provided.

### Independent review for offline tasks

Add a separate account line with role `approver` and a distinct token digest to require review for every submission in that project. Assign the two credentials to different people. The broker enforces separate credentials and a single account per role. Human identity and credential custody remain administrative responsibilities. Without an approver the original read-only queue remains available. Use the protected journal for persistent evidence and runner revocation.

Compute SHA-256 over the exact, non-secret input bytes. In the panel enter the 64 hexadecimal characters, never a credential. The operator submits a pending request valid for two minutes. A second person signs in separately, checks the project, action, submitting role, deadline and hash against the independently obtained file, enters the independently computed fingerprint and then approves or cancels. Refresh to see new submissions. Approval gives one claim within 60 seconds. Use `opendevops tasks runner --project demo --action iac --reviewed < examples/iac/risk.json` in a shell preserving stdin bytes. A different file cannot claim the job. The runner sends its hash and receives a lease of at most 30 seconds. Cancellation invalidates delivery but cannot interrupt an already running offline computation.

Reviewed submit and claim accept [action,inputSHA256]. Approve accepts [taskID,action,inputSHA256,submittingRole]. The project is fixed by the authenticated URL. The journal includes these fields, so protect it against disclosure of low-entropy input hashes. A restart discards pending, approved and leased tasks. History of decisions survives with the journal. Removing an approver while retained reviewed events exist prevents journal loading. This mechanism authorizes offline checks only. It cannot approve infrastructure changes.

### Bound IaC plan checks

For a scoped assessment use four fields per access line, for example project demo, role operator, a protected token digest and principal alice. Assign a different credential and principal to the approver, for example bob. Supply a runner account and enable the journal. Principal names are unique per project, with one account per role. These are local administrative mappings, not proof of distinct humans or federation. Protect configuration and rotate credentials on reassignment.

Both participants independently run the following on trusted copies of the same exported plan. Replace STATE with the lowercase SHA-256 of a trusted state snapshot. Use a stable target alias.

```sh
opendevops tasks fingerprint --project demo --target lab --state-sha256 STATE < plan.json
opendevops tasks runner --reviewed --project demo --action iac-plan --target lab --state-sha256 STATE < plan.json
```

Between commands, choose IaC / scoped fingerprint in the panel. Submit the first command's output. The approver independently reviews the plan, chooses the local input file, specifies the target and state hash and enters their fingerprint. Only the runner executes the second command using its own token. The fingerprint binds project, target, supplied state digest and exact plan bytes. The runner recalculates it before claiming a task. A match grants a single offline analysis. No state backend is queried. The optional local snapshot comparison below cannot certify backend freshness, provider trust, binary plan correspondence or apply authorization. An idle result can indicate mismatched scope. Never submit state content or credentials.

### Independent audit copy

Run `python3 scripts/audit_copy.py /private/source.log /archive/history.log --init` once under a separate collector identity. Use absolute paths in protected directories. Give this identity read access to the source and exclusive write access to the destination. Deny the task broker all access to the archive. Schedule subsequent runs without --init using one writer. On POSIX the collector also locks the destination. It validates the bounded source checksum chain and the entire previously archived prefix, then appends only the suffix and syncs it. A nonzero exit needs investigation. Retry after a concurrent partial record settles. Preserve both files if a mismatch persists.

This is an asynchronous local pull process with append-only application behavior. The collector can miss changes between snapshots. Its own account or root could rewrite history. Shared-account tests verify prefix protection, not OS isolation or WORM. Protect the archive separately, monitor lag and plan rotation before 8 MiB. Never automatically initialize a missing replica.

### Disposable resilience checks

The [monitoring exercise](../scripts/test-observe.py) runs only on its designated kind cluster with an isolated kubeconfig. A non-root HTTP pod has a 1 MiB tmpfs. A capped 2 MiB write must produce ENOSPC. A write-based readiness probe, the live service-check CLI and an in-cluster HTTP request must agree before and after freeing capacity. A separate selector change removes the endpoint while the pod stays ready. Both recoveries require actual HTTP data. This does not simulate node disk pressure, CSI loss or packet filtering.

[Linux CI](../.github/workflows/ci.yml) builds the older journal-capable 3bedb7f revision and a current binary. The [restore test](../scripts/test_revision_restore.py) checks revocation across upgrade, refusal of a partial journal and restoration of the previous binary, access file and journal. These are development revisions. Repeat with signed distribution builds before claiming cross-release compatibility.

The registry exercise prepares an image on a connected disposable runner, stages it via loopback and saves an archive with a checksum. After disconnecting the registry, a client sharing only its loopback interface verifies the config and layer digests. After registry shutdown the runner loads the archive and runs CLI checks with no network and pulls disabled. In a deployment, authenticate the checksum separately and stage the trusted container engine in advance. This exercise does not prove an offline OS or dependency bootstrap.

### Evidence-aware diagnosis

Run `opendevops diagnose --priority --file examples/priority.json --as-of 2026-04-01T02:05:00Z --json` to replay the [example](../examples/priority.json). For a current assessment omit --as-of. An explicit time is a replay reference and does not certify freshness now. Use one trusted immutable scope (cluster, namespace and workload UID), revision and source identifier per observation. Supply UTC collection times and a single event line, or an empty line with an explicit healthy status. Metadata must be attested by the caller. The parser cannot verify its provenance or distinguish negated text in a mislabeled active event.

Only matching observations at most five minutes old compete. Future timestamps, missing attribution, competing causes, unrecognized events and conflicting health request more evidence. A memory termination can explain a restart, and workload blockers take precedence over generic Helm symptoms. Findings are sorted IDs, not a ranked list. Read priority.state and priority.request. Only check names an ID. Neither no_priority nor needs_evidence proves recovery. With --fail-on-finding, unresolved evidence also exits 1. No model calls, live sources or writes in this mode. Limits are 128 observations, 2048 bytes per line and 2 MiB total.

### Local approval evidence

Use only the trusted broker build and origin. In the approver panel select the exact JSON file and supply a separately computed fingerprint. For iac-plan enter the target alias and lowercase state SHA-256. The browser hashes the file again before sending approval. Changing the file or scope clears the preview and disables approval until the match is restored. The panel sends the task ID, action, fingerprint and actor. It never posts the selected file. Files are limited to 2 MiB. Keep raw plans private.

The IaC preview shows ordered operations by array index for candidate changes, drift and baseline. Only small, known integer settings such as replicas are displayed when unmarked. Other changed top-level fields are counted and masked. Names, nested content and arbitrary values are hidden. Review any masked changes in the trusted native tool before approval. Ansible shows aggregate recap evidence and triage shows rule IDs. This is a local preview. The server enforces the actor, project, action, digest, expiry and single use. It cannot prove a human read the preview. Only offline checks are authorized.

For a fresh local byte comparison use `opendevops tasks runner --project demo --action iac-plan --target lab --reviewed --state-sha256 STATE --state-file /absolute/path/sandbox.tfstate < plan.json`. Both hashes must refer to the same snapshot. The runner checks the file before network setup and again before requesting the lease. The file must be regular, nonempty and at most 16 MiB. The state is never uploaded. This cannot prevent a later change, inspect a remote backend or acquire a backend lock.

### Local provider and signature rehearsal

[Linux CI](../.github/workflows/ci.yml) fetches explicit Terraform 1.12.2, OpenTofu 1.10.6 and separate random 3.7.2 archives from [HashiCorp](https://releases.hashicorp.com/terraform-provider-random/3.7.2/) and [OpenTofu](https://github.com/opentofu/terraform-provider-random/releases/tag/v3.7.2). Use the respective registry address in each lockfile. [The fixture](../scripts/test_locked_plan.py) verifies SHA-256 before execution, supplies an isolated filesystem mirror and synthetic local backend and refuses a wrong lock. Installation adds the engine's unpacked checksum to the verified zip checksum. The workflow then requires read-only initialization, validation, a saved plan with refresh disabled and matching prior state identity. No user modules, cloud credentials or apply. Changes in state lineage or serial must change the approval fingerprint.

The signing rehearsal builds the previous and current CLI locally, signs a SHA-256 manifest with a disposable Ed25519 key, removes the private key and checks signature and binary tamper refusals before rollback testing. The trust root is temporary and local. No release certificates, production signatures or artifacts are published. The disconnected registry rehearsal is separate. Do not treat the unsigned container archive as authenticated by the binary signature.

## Signed plan review / Согласование плана со сборкой

Opt in on the broker with `opendevops tasks serve --journal /private/audit --init-journal --build-root /private/reviews < accounts`. Omit --init-journal on subsequent starts. Use named separate operator and approver principals. This option covers **every iac-plan task** on that broker. Other analyses remain unsigned. Without it the existing fingerprint-only path remains available.

For project demo, an independent verifier prepares /private/reviews/demo on trusted local storage. No uploaded path or command is accepted. Keep this directory inaccessible to submitters, model tools and runners. Publish a complete snapshot before submitting. Use regular files and no links.

| Entry | Meaning |
|---|---|
| expected.json, trusted.pem, signed.json | [Build policy and key](regional.md), pinned independently of the CI record |
| artifact | Exact signed manifest bytes, up to 16 MiB |
| commit | Expected full lowercase Git SHA from a trusted checkout |
| target | Reviewed alias such as lab |
| plan.json, plan.sha256 | Exact saved plan input up to 2 MiB and its lowercase SHA-256 hex |
| state, state.sha256 | Deployment JSON up to 2 MiB and its lowercase SHA-256 hex |
| used/ | Existing private persistent directory for one-use run markers |

Use the scoped fingerprint and runner commands above. Compare the repository, run, issuer, key fingerprint and artifact digest against independent records before approving. Only non-secret identifiers belong in the policy. Project members can see these fields. The broker checks at submission, approval and matching claim. Approval commits to actor, task ID, project, target, plan, state and signed build. Drift cancels the task. A successful claim consumes the run even if analysis fails. A new approval needs a fresh run after consumption. Approval is valid for at most 60 seconds. The broker journal records the binding and refusal code. A mismatched runner fingerprint gets no task.

Запустите брокер с --build-root и отдельными именованными ролями. В каталоге проекта подготовьте проверенные файлы из таблицы. Оператор подаёт отпечаток плана. Второй участник самостоятельно сверяет файл, цель, состояние и реквизиты сборки в панели. При подмене данных брокер отменяет задачу. После выдачи запуск считается использованным. Для повторного анализа с подписью нужна новая сборка.

**Trust boundary.** The issuer signs the artifact, not the infrastructure plan. The approver associates the two. The broker checks local bytes at discrete points. It checks the intended image reference, without proving a successful rollout, authenticating Git HEAD or preventing changes between reads. No backend lock, deployment or apply. Подпись относится к артефакту. Связь с планом подтверждает согласующий. Файлы состояния и коммита остаются локальными снимками. Доступа к живой инфраструктуре нет.

Reproduce with the [browser test](../scripts/test_web_cli.mjs) after building the website and setting OPENDEVOPS_TASK_BINARY to the CLI path. It creates a disposable Git commit and ephemeral key, signs a synthetic manifest with the CLI, reviews a masked plan and checks the one-use claim. [API tests](../internal/taskapi/build_test.go) exercise drift, expiry and revocation.

### Deployment verification / Проверка образа

Signed plan review now requires workload.json in the same project directory. A previously accepted generic Terraform plan needs manual review. The broker checks only one apps/v1 Deployment JSON (including a single Helm render converted to JSON) or one complete Terraform update of a managed kubernetes_manifest with before.manifest and after.manifest. Other formats, multiple changes, unresolved manifests, undeclared containers or mounts, init containers and unsupported volumes fail closed. Raw renders remain blocked for manual assessment by the runner. No apply path is added.

~~~json
{"namespace":"demo","name":"api","container":"app","repository":"registry.test/demo","port":18081}
~~~

Use a trusted loopback-only Kubernetes proxy bound to the intended cluster with permission to get the named Deployment. Restrict the proxy to that exact API path. The broker makes one bounded GET at submission, approval and claim without redirects, shell, credentials or external network access. Save the original GET response in state and hash its exact bytes. Each re-read must match the UID, resourceVersion, namespace, workload, container and current image. A rollout or even a status update may require a new review. The planned primary image must equal the configured repository plus @ and the signed manifest digest. This does not check the safety of every other field or authenticate the local proxy. Never expose the proxy or broker to untrusted local processes.

Для подписанного согласования добавьте workload.json из примера. В state сохраните JSON Deployment из доверенного локального прокси и пересчитайте state.sha256. Брокер сравнивает UID, resourceVersion и текущий образ при подаче заявки, согласовании и выдаче. После изменения снимка заново соберите данные. Принимается только указанный контейнер с точной ссылкой на подписанный digest. Дополнительные контейнеры и тома должны соответствовать явной политике ниже. Сам рендер не даёт права на развёртывание.

Before submission run `opendevops tasks preflight --project demo --build-root /private/reviews` on the broker host. It reads the local proxy and prints the fingerprint without consuming the run. The approver should compute an independent fingerprint. Перед подачей заявки выполните preflight на узле брокера. Команда проверит файлы и прокси, выведет отпечаток и сохранит право на однократную выдачу задачи.

### tasks collect / Сбор комплекта

Use a private verifier-owned directory outside the checkout. The operator supplies the original **plan.json** (Deployment render or supported Terraform export), **artifact**, **signed.json** and three independently trusted inputs **expected.json**, **trusted.pem**, **workload.json**. Do not derive trust from the signed record. Keep the original inputs private. The tool never contacts a registry, runs templates or reads Secret resources.

~~~sh
opendevops ru release collect --project demo --build-root /private/reviews --repo /work/app --target lab
opendevops tasks preflight --project demo --build-root /private/reviews
~~~

The first command is also available as `tasks collect`. It checks local HEAD twice, verifies the detached record and exact artifact, reads the Deployment through the pinned loopback proxy, and writes commit, target, plan.sha256, state and state.sha256 exclusively in /private/reviews/demo. It prints fingerprint and state_sha256. Submit the fingerprint for review. Run preflight again to diagnose a prepared bundle without consuming it. No task, approval, apply or post-deployment check is triggered. HEAD does not attest uncommitted files or Git remote ownership. The existing replay directory must be preserved across collections. Archive previous derived files privately before another collection. Never reset used/ to bypass replay protection.

Optional explicit workload.json example. The sidecar digest below is illustrative.
~~~json
{"namespace":"demo","name":"api","container":"app","repository":"registry.test/demo","port":18081,
 "sidecars":{"helper":"registry.test/helper@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
 "scratch":{"scratch":{"app":"/cache","helper":"/work"}}}
~~~

The map lists every extra container and every allowed emptyDir name, consumer and mount path. Up to eight sidecars and eight scratch volumes. All images including the previous deployment require digest pins without tags. Extra fields in sidecars are restricted to ordinary API defaults. Init and ephemeral containers, other volume types, subpaths and volume devices require manual review. The broker compares policy, plan, prior IaC manifest, projected state and fresh GET. The projection omits environment values, arguments and annotations. This check covers topology and image references only. It cannot establish safety of the main process or attest a running sidecar.

В каталоге проекта разместите исходный план, артефакт и подпись. Доверенную политику сборки, публичный ключ и параметры Deployment задайте независимо. Команда сама сверит Git HEAD, сформирует снимок и контрольные суммы. Для подачи заявки используйте fingerprint, для проверки состояния — state_sha256. Команда не перезаписывает предыдущий комплект. Сохраняйте каталог used/ между проверками. В sidecars перечислите дополнительные контейнеры с точными digest, в scratch — имена emptyDir, потребителей и пути. При отсутствии этих полей дополнительные контейнеры и тома запрещены. Данные окружения из Deployment в снимок не попадают. Исходные файлы плана и сборки храните отдельно от публичного репозитория.

### Local change review in the 3.0 development branch

Run `opendevops agent lab-adapter` with this synthetic JSON array on stdin to inspect the scope.

```json
["repair","11111111-1111-4111-8111-111111111111","22222222-2222-4222-8222-222222222222","7","aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","terraform","7","cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"]
```

The CLI only projects the change. Example hashes carry no authority. For terraform or tofu read the two UUIDs as state lineage and resource ID. For ansible they identify a disposable directory and fixture. The serial must match the revision. The remaining hashes bind the state, source and saved plan or check diff. Review the incident, target and port (8081 → 8080) in the local tasks panel. Reject unexplained changes. Rollback reverses those ports and needs a fresh review. Only a trusted CI harness checks the actual bytes. A verified result here covers local state or file contents only.

### Self-hosted operator session in 3.0

The public WASM CLI stays offline. Use the separate tasks broker on loopback. Follow the account hashing and named journal setup above. Provision a private absolute build root with one operator-owned directory per project, without symlinks or untrusted writers. Start with a viewer when only task history is needed. Keep separate operator, approver and runner credentials. On first start only, add --init-journal to the following command.

```sh
opendevops tasks serve --listen 127.0.0.1:8787 --journal /private/audit --build-root /private/reviews < /private/accounts
```

Use the printed origin. For a remote service configure the broker's own TLS and exact host, restrict network access and never forward Authorization into logs. Do not embed the panel. Keep the browser's credential manager disabled for this origin.

Under /private/reviews/demo supply a sanitized incident.log and optional followup.log (combined 64 KiB, up to 1024 line breaks). Use target for the reviewed environment label and workload.json for the independently provisioned namespace, Deployment and container. Display labels do not grant access. Use distinct broker projects for environments requiring isolation. In the operator command field run investigate. The server applies the bounded rule engine and returns catalog evidence and line numbers. Other literal commands are history, incidents, trace and report. No parameters or shell. Trace reads local files. Report can make the configured read-only requests. Incidents requires opt-in investigation memory. Use the dedicated controls to submit a check, review a specific diff, approve, cancel or watch. Watching an existing ID does not submit a new task. After a network error sign in again and inspect history before considering a new submission. The server may have accepted the previous request.

Browser login exchanges a bearer for an in-memory 15-minute credential. Limit eight sessions per account. The panel checks access once per minute and clears results on expiry, rejection or disconnect. Logout is best effort on page close. To revoke all web sessions for one identity send POST /v1/demo/revoke-sessions with the original bearer, matching Origin, a fresh X-Request-ID and [] as JSON. Revoke-sessions does not rotate that bearer. For credential compromise restart with new account digests. The original CLI bearer interface retains its existing lifetime. Never paste a runner secret into the page.

### Compare a pair of incident snapshots

Run `opendevops agent review < pair.log` with one project and target per file. Separate the initial log from a second snapshot with a line containing only `---followup---`. The combined limit is 64 KiB. The only outcomes are catalog with the single repeated rule and abstain. Neither proves root cause or recovery. The operator panel shows this result in investigate. It never invokes inference.

For a trusted offline Ollama server with a locally installed model, explicitly opt in using `opendevops agent review --provider ollama --local http://127.0.0.1:11434/v1 --model NAME --allow-local --max-calls 1 < pair.log`. For an OpenAI-compatible loopback server use local and its own /v1 root. Disable upstream forwarding in that server. Discovery requires an exact advertised model from GET /models. Chat receives only arrays of catalog IDs and a fixed instruction. No credentials, history, prompts from logs or project identifiers. A disagreement or unsupported reply cannot control tools. Calls default to one, zero disables discovery, two permits one retry for unavailability or timeout. The request asks for at most 32 completion tokens. Total timeout is six seconds. No hosted fallback or paid inference in agent review. The existing ru triage command has its own separate hosted consent.

### Team SSO preview and migration from 2.9.0

Use a dedicated TLS origin, OS identity, client registration, journal and build root per tenant and project. One broker accepts exactly one project prefixed with the tenant slug. Never share the broker hostname with other applications, including other ports. Use a certificate valid for the exact listening IP. This constrained profile needs a trusted HTTPS issuer origin with /authorize, /token, /jwks and /introspect. Register the precise https://IP:PORT/oidc/callback and disable request URL and header logging. Authorization Code with S256 PKCE uses a single audience, RS256 signing keys with kid, use=sig and exponent 65537. Require nonce, iat within 120 seconds, exp, issuer and subject. Introspection requires active, sub, iss, client_id and exp. There is no discovery or group auto-enrollment. See [OIDC Core](https://openid.net/specs/openid-connect-core-1_0.html), [PKCE](https://www.rfc-editor.org/rfc/rfc7636) and [introspection](https://www.rfc-editor.org/rfc/rfc7662).

Provision named accounts as in the local broker section, for example org-demo operator HASH alice, org-demo approver HASH bob, org-demo admin HASH carol and org-demo runner HASH ci, each on a separate line with a distinct independent digest. Only the runner uses its original bearer in this mode. Keep independent, unused random hashes for human slots. Adding admin makes the new binary refuse to start without --oidc. Protect all files from project writers. Configure a private membership file, replacing the example issuer and subjects.

```json
{"issuer":"https://id.example.invalid","client":"demo","tenant":"org","project":"org-demo","members":[{"subject":"A","principal":"alice","role":"operator"},{"subject":"B","principal":"bob","role":"approver"},{"subject":"C","principal":"carol","role":"admin"}]}
```

Inject OPENDEVOPS_OIDC_SECRET from a secret manager, at least 16 bytes. Run from a private shell with --init-journal only on initial creation.

```sh
opendevops tasks serve --listen 127.0.0.1:8787 --tls-cert /private/server.crt --tls-key /private/server.key --oidc /private/members.json --journal /private/team-audit --build-root /private/team < /private/accounts
```

The browser receives only opaque Secure HttpOnly cookies. No IdP tokens reach JavaScript. The operator proposes, the approver checks the exact input and the administrator reads audit events and ends all sessions. Optional viewer is read-only. One person per role and one role per subject. The runner rechecks both original sessions before leasing. Keep both sessions active until claim. Lost access requires fresh sign-in and a new task. Changing the membership file blocks matching until a reviewed restart. Revoking a session does not stop an already issued lease or prohibit a new IdP login. To remove a member revoke access at the IdP and replace the mapping. Introspection is synchronous and serialized in this preview. Keep it local and low-volume. No lab writes over SSO.

For migration, stop the broker, drain tasks, back up the exact binary, account configuration, certificates, journal, external anchor, project state and replay markers together. Run an isolated restore with the original v2 configuration first. Verify revoked runners remain blocked. Start SSO with a separate fresh journal and project root, preserve the old journal and do not carry forward active approvals. Roll back by restoring the complete matching v2 set in isolation. Reconcile later revocations and consumed builds before accepting traffic. Never reuse a stale backup to restore permissions.

Run scripts/audit_copy.py under an independent account with read-only journal access and exclusive archive ownership. Seal a copy with `python scripts/audit_export.py /vault/run.odexport --seal-from /vault/copy --days 30`. Retain the SHA-256 receipt separately. Verify with --expect DIGEST instead of --seal-from and --days. Only an expired sealed export with the exact expected digest can be removed using --delete-expired. This never rotates the active journal or the reference copy. Archive before the 8 MiB ceiling. Keep the archive directory private and single-writer. This is not WORM storage or protection against a compromised collector.

## Browser workspace

Open [Investigation](https://app.opsmith.ru/en/) and wait for WASM. Attach sanitized UTF-8 logs in time order, up to 64 KiB combined. Results come from local rules. Check the evidence lines and service health before drawing conclusions. Clear resets the form. For a fresh runtime close the tab.

[File checks](https://app.opsmith.ru/en/#checks) accepts a diff, Ansible JSON, OpenTofu plan JSON or diagnostic text up to 256 KiB. [Incident 502](https://app.opsmith.ru/en/#incident) simulates approvals and recovery. It cannot authorize a change. [Cluster builder](https://app.opsmith.ru/en/#builder) and [terminal](https://app.opsmith.ru/en/cli/) remain available. Load each page online before disconnecting. Never enter credentials here.

## Connected workspace

Start the local broker with the named accounts and journal described above. For example, on first start in a POSIX shell run `opendevops tasks serve --journal /private/audit --init-journal --build-root /private/reviews < access.txt`. Remove `--init-journal` on restart. Open the printed loopback address in a private browser profile. Use the operator login for the exact project. Use a separate profile and identity for approval.

Place a sanitized incident sample in `/private/reviews/PROJECT/incident.log` on the broker. Choose Investigation, add a sanitized `followup.log` beside the sample and recheck. The clock marks the read, not the age of the event. Only structured findings are returned. The browser cannot supply paths. Review SRE status, release trace and reports using existing project exports. Missing inputs do not establish recovery. Check history and pending approvals against the exact task fingerprint. Disconnect before switching projects. The static WASM page runs separately and cannot connect to this broker.

### Project accounts and PostgreSQL (self-hosted preview)

Use one private PostgreSQL database, one HTTPS origin, a single broker and a separate review root per tenant/project/environment. Stop the broker, back up schema 1, create distinct unprivileged login roles odapp and odkeeper without inherited membership or schema creation rights. Execute the migrations as owner. Migration 2 disables existing memberships and clears links. Reauthorize individually. Issue invitations and membership changes as owner. Run the final UPDATE only to revoke.

```sh
# Fresh database only
psql -v tenant=local -v project=demo -v runtime=odapp -f scripts/001_identity.sql
# Fresh database or upgrade from schema 1
psql -v environment=test -v runtime=odapp -v custodian=odkeeper -f scripts/002_platform.sql
```

```sql
INSERT INTO od.invites VALUES ('person@example.invalid', now()+interval '1 day');
-- After verification, choose one of viewer, operator, approver
UPDATE od.users SET membership='operator',allowed=true WHERE email='person@example.invalid';
UPDATE od.users SET allowed=false WHERE email='person@example.invalid';
```

Mount private JSON via OPENDEVOPS_IDENTITY_FILE (absolute path, 0600 or restricted Windows ACL). Supply Tenant, Project, Environment, Database (odapp postgres URL, only option sslmode=verify-full), SMTP (host:465, implicit TLS), From, User and Password for SMTP. Registration defaults to false for invite-only enrollment. Even open registration requires an explicit grant. The 15-minute link lets its recipient set a password of 15+ characters. Resend waits 90 seconds. Reset and membership changes invalidate prior sessions. Purge expired invites, links and old rate buckets regularly.

Use tasks serve with --tls-cert and --tls-key and the existing runner account configuration for one project. Password mode replaces static human access and excludes OIDC. With --build-root set, PROJECT/target must match Environment. Set Memory true only to save structured operator observations (32 per actor, 30 days, pruned on access). Task and audit snapshots retain 64 tasks and 256 events. Old external memory stays separate. Active tasks expire at restart. Keep the independent journal for audit and scoped plans. A stale writer requires broker restart.

Build with `go build ./cmd/od-vault`. Run `od-vault put local demo test registry /private/keeper-uri /private/key` with secret bytes piped from a trusted source. Use check instead of put to verify, or rotate with an additional new key path. Use the odkeeper URL and a random 32-byte hex key in separate protected files. No plaintext export, web access or automatic provider injection. Back up keys outside PostgreSQL by generation. Encrypt pg_dump -Fc and journal backups separately. Restore with pg_restore -e on a fresh isolated instance with matching roles. Clear links and invites, disable memberships, verify scope and vault check with the matching key before readmission. Roll back by restoring the pre-migration backup with the previous binary, accounting for writes after backup.

### Schema 4 and operator boundaries

After migration 2, stop the broker, back up and create a fourth, unprivileged login odworker with no membership in the runtime or custodian roles. Apply each missing migration exactly once in order as database owner.

```sh
psql -v runtime=odapp -f scripts/003_access.sql
psql -v worker=odworker -f scripts/004_worker.sql
```

For initial bootstrap only, invite the intended admin using SQL above. Verify ownership separately, then set membership to admin and allowed to true for that verified account. The admin panel manages 24-hour invitations, viewer/operator/approver access, revocation and pause/resume on the displayed scope. Registration stays invitation-only by default. Keep admin recovery offline. The panel never provisions databases or changes tenant/project/environment IDs. Use one isolated instance per scope, up to 500 members. Pausing invalidates non-admin sessions. Audit access changes in od.access_log. The broker and database owner are trusted. Compare-and-swap fences a competing writer, without HA or replication.

To import, enable Memory and add Legacy to the protected identity config as an explicit mapping from current operator actor ID to former actor ID. Configure OPENDEVOPS_MEMORY_TENANT, OPENDEVOPS_MEMORY_ENV, OPENDEVOPS_MEMORY_DIR and OPENDEVOPS_MEMORY_KEY on the broker. Keep the old HMAC key outside the database. Preview first. Confirmation rechecks scope, HMAC, source and destination. Changed or conflicting records, missing files and capacity above 32 fail closed. Imported evidence is advisory and stale. The dedupe ledger survives pruning. Remove Legacy and the old key after migration.

**Disposable integration only.** Lab defaults off. Lab true requires local/demo/test, TLS, a journal and a runner named lab-runner. Upload a typed lab evidence array generated by a trusted harness. A separate approver reviews each change including reversal. The UI shows the credential reference only. The runner service uses od-vault lease local demo test lab-runner with a private odworker DSN file and external key file. OD_LOCAL_LAB must be disposable-only. OD_LAB_PIN is a private file containing the exact 127.0.0.1:port and absolute PEM path separated by a space. Supply the same pin when provisioning via put. The separate custodian can rotate or revoke. Revocation of the underlying credential also requires replacing the broker's runner hash. A running operation cannot be recalled by deleting a key.

Only a trusted process boundary should hold the worker login, TLS pin, and decryption key. Keep them away from job subprocesses. The helper accepts task ID, approved binding, snapshot, adapter and direction on stdin. Only authorized permits a fixed, drift-checked action. Send the resulting snapshot within ten seconds. Timeout is uncertain, never retry automatically. See internal/taskapi/platform_lab_test.go for the synthetic Ansible localhost example. This is a CI harness, not a production scheduler or an automatic cloud credential injector.

### Schema 5, project switch and typed dispatch

Use separate unprivileged PostgreSQL login roles per scope. Use private pg service settings or a protected password file, never credentials in flags. Back up first. For existing schema 4 apply only A. For new installations the owner creates an empty database and distinct roles, then uses B instead of running migrations individually. The generator emits SQL for psql. Review the script before using it. Activation allows a single confirmed account, once. The broker never receives database owner privileges.

```sh
# As the database owner. Choose exactly one path.
# A. Upgrade an existing schema 4
psql -X -d demodb -v worker=odworker -f scripts/005_dispatch.sql
# B. New EMPTY database, roles already provisioned
python3 scripts/bootstrap_platform.py init demodb local demo test odapp odkeeper odworker admin@example.invalid | psql -X -d demodb
# After the invited administrator has confirmed email
python3 scripts/bootstrap_platform.py activate demodb local demo test odapp odkeeper odworker admin@example.invalid | psql -X -d demodb
```

The identity file may include `"Peers":{"local/second/staging":"https://127.0.0.2:8443"}`. Use a separate TLS certificate, IP address, DB and keys for each scope. Only same-tenant loopback peers on distinct hosts are accepted. Administrators select a peer and sign out before navigation. Access requires login and grants there. No server proxy, shared session, HA or cross-project query.

Select the adapter and upload a single evidence JSON array (up to 1024 bytes). Kubernetes takes [operation, namespace UID, workload UID, resource version, snapshot SHA-256, incident ID]. For helm, compose, terraform, tofu, ansible and ssh append [adapter, revision, source SHA-256, render or plan SHA-256]. SSH only accepts inspect, with revision and version 1. Other adapters accept repair or a separately reviewed rollback. Use a trusted disposable harness to produce the evidence. Never upload credentials or executable content.

Run `od-vault dispatch local demo test lab-runner /private/worker-uri /private/key` from the trusted runner under the same pin and lab opt-in as above. Submit the locally revalidated array as one compact stdin line. Exactly one approved plan must match. Only after authorized, recheck drift and start the fixed action immediately. Return a lowercase SHA-256 line for the observed result within 48 seconds or four seconds before expiry, whichever is earlier. Close input on uncertainty. The runner must bound execution independently. The panel reports the read-back digest supplied by the runner. It does not independently contact a target. See scripts/platform_pipe.py and internal/taskapi/platform_adapters_test.go for the CI contract. No generic command runner is installed.

Lab scope remains local/demo/test. The CI SSH target is a temporary loopback daemon with a fresh test identity, pinned known host and three fixed read-only checks. Infrastructure test credentials stay in their disposable harnesses. The vault protects the broker credential. SSH inspection has no rollback.

## Self-hosted evidence review

Set only allowed Models in the private OPENDEVOPS_IDENTITY_FILE JSON and restart the single project broker. An empty map disables inference. Operators select a profile for one investigation. Rules are the default.

Requests bounds attempts per profile per database over ten minutes (1–60, failures included). One generation, 32 output tokens maximum, six seconds overall. Set monetary limits separately at the provider. Local and ollama use loopback OpenAI-compatible /v1 with /models discovery. For preview gigachat (GigaChat-2) or yandexgpt (latest, requires Folder), replace Endpoint and Model with an absolute TokenFile pointing to a dedicated mode 0600 inference token. Only fixed HTTPS provider URLs, no redirects. Hosted use requires one-time consent. Only rule IDs from incident.log and followup.log and a fixed instruction enter the prompt. History and file contents stay local. Only the unique shared code can be accepted. Rules remain available on refusal. Models cannot execute actions.

Memory enables per-run opt-in. Export or clear your own advisory history in this environment from Investigation history. Backups and original files have separate lifecycles. SRE evaluates sre-frame.json separately from saved events. Supply Alertmanager, Prometheus, Loki and Grafana snapshots through a trusted collector. Release trace compares signed builds with imported snapshots. Inventory and plans cannot prove container execution. Hosted services remain preview.

```json
{"Models":{"pilot":{"Provider":"local","Endpoint":"http://127.0.0.1:8080/v1","Model":"od-pilot","Requests":5}}}
```

## Private Linux Compose installation

Use one dedicated trusted Linux host with Docker Compose v2, Go, Python 3 and OpenSSL. Run from the checkout as a dedicated non-root user. Docker access is privileged. The broker uses host networking, binds 127.0.0.1:8787 and checks the exact Host and Origin. PostgreSQL is published on 127.0.0.1:55436. This local development example uses test mail.

For the release bundle verify SHA256SUMS for both the self-hosted archive and your Linux executable. Extract the archive, copy the executable to its root as opendevops, and skip the go build line.

```bash
export OD_HOME="$HOME/.od-private" OD_UID="$(id -u)" OD_GID="$(id -g)"
export COMPOSE_FILE=scripts/platform.compose.yml
CGO_ENABLED=0 go build -mod=readonly -o opendevops ./cmd/opendevops
python3 scripts/platform_setup.py owner@example.invalid ./opendevops
docker compose --profile dev up -d
curl --cacert "$OD_HOME/config/crt" -i https://127.0.0.1:8787/readyz
```

Trust config/crt only in a dedicated browser profile. After HTTP 204, visit https://127.0.0.1:8787 and register the invited email within a day. Open Mailpit on http://127.0.0.1:8025 and follow the link within 15 minutes. Set a unique password. Activate the verified first administrator once.

```bash
python3 scripts/bootstrap_platform.py activate platform local demo test odapp odkeeper odworker owner@example.invalid | docker compose exec -T db psql -X -U postgres -d platform -v ON_ERROR_STOP=1 -c 'SET ROLE odmigrate' -f -
```

Sign in and invite separate operators and reviewers. Place trusted snapshots under config/reviews/demo. Models, write runners and public signup are disabled. Repeated setup preserves configuration. Migrations 001–005 run under odmigrate on initial empty database creation. Inspect partial failures manually and retain the data directory. /healthz indicates process availability. /readyz also checks the lease session, schema and failure fence. Restore database connectivity and restart the broker after session loss.

Use a dedicated development host. All users with access to Mailpit can see confirmation links. For private mail disable the dev profile, edit SMTP, User, Password and From in private config/identity.json and install a dedicated trusted CA in config/mail.crt. SMTP requires implicit TLS and AUTH PLAIN. Keep ports private. Test certificates last 90 days. Treat OD_HOME as secret. Binary rollback requires a separate compatible data backup.
