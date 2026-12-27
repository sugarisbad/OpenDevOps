# OpenDevOps v3.1.0: practical guide

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


**English** · [Русский](how-to.ru.md) · [Knowledge base](README.md) · [Command manual](manual.md) · [Features](features.md) · [Tools](tools.md) · [Chat workflows](workflows.md)

Start with a saved deployment failure. You can reproduce the diagnosis without a cluster, cloud account or model. Then use the live example for the system you operate. Replace example targets such as `lab`, `staging` and `checkout` before connecting.

- [Install](#install) · [Set up tools](#set-up-tools) · [Save and use connections](#save-and-use-connections) · [Get the examples](#get-the-examples)
- [Chat and models](#chat-and-models) · [Resume an investigation](#resume-an-investigation)
- [Git, PRs and CI](#git-prs-and-ci) · [Docker](#docker) · [Kubernetes and Helm](#kubernetes-and-helm)
- [Prometheus, Loki and Grafana](#prometheus-loki-and-grafana) · [Terraform, OpenTofu and Ansible](#terraform-opentofu-and-ansible) · [Argo CD and Flux](#argo-cd-and-flux)
- [Cloud VMs](#cloud-vms) · [Linux over SSH](#linux-over-ssh) · [Teams and MCP](#teams-and-mcp)
- [Incidents and scaling](#incidents-and-scaling) · [Recovery](#recovery) · [Troubleshooting](#troubleshooting)

## Install

Choose **one** method. For a native install, download the file for your platform and its checksum list from the [v3.1.0 release](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0). Run the matching block from that download directory. The standalone executables and packages do not require Go.

| Platform | Standalone file (`SHA256SUMS`) | Debian / Ubuntu package (`SHA256SUMS-deb`) |
|---|---|---|
| Linux x86-64 | `opendevops-linux-amd64` | `opendevops_3.1.0_amd64.deb` |
| Linux ARM64 | `opendevops-linux-arm64` | `opendevops_3.1.0_arm64.deb` |
| macOS Intel | `opendevops-darwin-amd64` | — |
| macOS Apple silicon | `opendevops-darwin-arm64` | — |
| Windows x64 | `opendevops-windows-amd64.exe` | — |

**Debian / Ubuntu.** This installs `/usr/bin/opendevops`. To remove the package later, run `sudo apt remove opendevops`.

```sh
file="opendevops_3.1.0_$(dpkg --print-architecture).deb"
awk -v f="$file" '$2 == f' SHA256SUMS-deb | sha256sum --check &&
  sudo apt install "./$file"
```

**Standalone Linux / macOS.** Use Bash or zsh in a native terminal (avoid Rosetta on Apple silicon). The block checks the selected file before installing it for your account.

```sh
(
  set -e
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) exit 1 ;;
  esac
  case "$(uname -s)" in
    Linux) file="opendevops-linux-$arch"; sum=sha256sum ;;
    Darwin) file="opendevops-darwin-$arch"; sum=shasum ;;
    *) exit 1 ;;
  esac
  expected=$(awk -v f="$file" '$2 == f {print $1}' SHA256SUMS)
  if [ "$sum" = shasum ]; then
    actual=$(shasum -a 256 "$file" | awk '{print $1}')
  else
    actual=$(sha256sum "$file" | awk '{print $1}')
  fi
  [ -n "$expected" ] && [ "$actual" = "$expected" ] || { echo "SHA-256 mismatch"; exit 1; }
  mkdir -p "$HOME/.local/bin"
  install -m 755 "$file" "$HOME/.local/bin/opendevops"
)
export PATH="$HOME/.local/bin:$PATH"
```

Add the `export` line to your shell profile for new terminals.

**Windows x64 (PowerShell).** Close any running copy before replacing it.

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $file = 'opendevops-windows-amd64.exe'
    $hash = (Get-FileHash $file -Algorithm SHA256).Hash
    if ((Get-Content SHA256SUMS) -notcontains "$hash  $file") { throw 'SHA-256 mismatch' }
    $bin = "$env:LOCALAPPDATA\OpenDevOps\bin"
    New-Item -ItemType Directory -Force -Path $bin | Out-Null
    Copy-Item $file "$bin\opendevops.exe" -Force
    $env:Path = "$bin;$env:Path"
}
```

Add `%LOCALAPPDATA%\OpenDevOps\bin` to your user `Path` for new terminals.

**Go 1.26+**: put `GOBIN` (normally `GOPATH/bin`) on `PATH` and run:

```sh
go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
```

**Verify any installation** in Bash, zsh or PowerShell:

```sh
opendevops version
echo 'Warning: ImagePullBackOff' | opendevops diagnose --file - --json
```

Expect `opendevops 3.1.0` and `POD002` in `findings`. When upgrading, keep the previous verified package or executable until both checks pass. Use the same install location to avoid shadowing another version.

## Set up tools

Run `opendevops` or `opendevops chat` without arguments in a terminal. Both offer the full first-run wizard, including on upgrade from an older setup. For the saved examples you can press **Enter at each list** and then `/exit` at the chat prompt. `opendevops setup` reopens the wizard without starting chat.

1. **Check paths.** Detection looks for files without running them. At `Tool name to configure`, enter a listed name, then an absolute path without arguments, or `-` to reset it. Press Enter at the tool list to save.
2. **Choose missing clients.** Enter names or numbers separated by commas, e.g. `kubectl,helm` if both are listed. Review the package commands and type exactly `yes` to install, or press Enter to skip. The package manager may request administrator access. For manual options and supported systems see [Install tools](install-tools.md). Repeat just this step with `opendevops setup --install`.
3. **Choose connections** as described below, or press Enter to finish. Exit chat with `/exit`. Run `opendevops setup --tools` to check discovery, opening a new terminal if needed.

If discovery chose the wrong copy, use `opendevops setup --tool NAME --path ABSOLUTE_PATH`. Use the name from the list and the full path to a trusted executable, including its filename. For example, choose **one**:

```sh
opendevops setup --tool kubectl --path /usr/local/bin/kubectl
```

```powershell
opendevops setup --tool kubectl --path "C:\Tools\kubectl.exe"
```

Run `opendevops setup --tools` again. Expect `override` and your path. An `unavailable` override in `tools.json` blocks that tool until corrected or reset. Use `opendevops setup --tool NAME --reset`, for example `opendevops setup --tool kubectl --reset`, to search absolute `PATH` entries and then `standard` locations again. `missing` means neither search found a usable executable. Access still depends on the tool's credentials and permissions.

## Save and use connections

Run `opendevops setup --connections` to open the [access wizard](connections.md). For example, to check a cluster and its metrics:

1. Enter `kubernetes,prometheus`. Supply an optional absolute path to one existing kubeconfig, its context and a namespace. A saved file applies to all `kubectl` and Helm calls unless `KUBECONFIG` is set. Confirm the optional `kubectl auth can-i get pods` check with `y` or skip with Enter. Listing pods and events requires separate `list` permissions.
2. Enter the Prometheus origin, e.g. `https://metrics.example.org`. Use only the hidden prompt for a token. Enter keeps a field or skips an optional value; `-` clears an optional visible field. The optional `[y/N]` test queries the last minute with limit `1` in the saved namespace or `default`. Each connection saves separately before any access check. If sign-in fails, select the connection again.
3. Enter `status` to review settings, then Enter at the menu to finish. `opendevops setup --status` also shows authentication sources. A keyring marker means a credential was stored, not that it still works. `opendevops setup --forget prometheus` removes that connection and its saved token. Environment variables and vendor logins remain active.

Only bare interactive `opendevops` or `opendevops chat` attaches saved live targets automatically. With flags or a request, add `--saved`. Try these examples separately, substituting your Deployment and replica counts:

```sh
opendevops plan --saved "Check Kubernetes and Prometheus"
opendevops team --saved --allow pods,events,prometheus "Check Kubernetes and Prometheus"
opendevops incident --saved --deployment checkout --from 2 --to 3 --allow pods,events "Check Kubernetes"
opendevops chat --saved --provider offline "Check Kubernetes"
```

The first three preview only. To collect, add `--run` before the request and confirm with `yes`. Chat asks directly. `incident` attaches only cluster and telemetry settings. Explicit options override saved values: supply both flags for a cloud scope, a complete SSH connection when changing hosts, and a namespace when changing cluster context. Never combine `--saved` with `--snapshots`, `--cloud-snapshots` or `--linux-snapshots`. `--save` records chat history instead.

## Get the examples

Extract the [v3.1.0 source ZIP](https://github.com/sugarisbad/OpenDevOps/archive/refs/tags/v3.1.0.zip) and open the directory containing `examples/`, or use Git:

```sh
git clone --branch v3.1.0 --depth 1 https://github.com/sugarisbad/OpenDevOps.git
cd OpenDevOps
opendevops diagnose --file examples/rollout.log
opendevops plan --snapshots examples/rollout --namespace staging "Check the rollout"
opendevops plan --snapshots examples/rollout --namespace staging --run "Check the rollout"
```

The **log** shows `POD002` on line 2 before `HELM001` on line 4. Check the image tag, registry and pull permissions first. The **snapshot directory** is a separate example. The preview lists `pods`, `events` and `releases`. On the last command, check the paths, type `yes` and press Enter. Look for:

```text
Pod checkout-76bc6
  api waiting: CrashLoopBackOff
  api previous exit: OOMKilled (137)
  Warnings: BackOff
  Helm: checkout revision 12 (failed)
```

Compare peak memory with the container limit before blaming the Helm revision.

**Choose how to run a task:**

| Goal | How it works |
|---|---|
| Read a report immediately | `review`, `diagnose`, `ci`, `terraform`, `opentofu`, `ansible` and `gitops` accept `--file FILE` or `--file -` for stdin. Direct live commands read immediately too. |
| Review the scope first | `plan`, `team` and `incident` preview without reading the targets. Put all flags **before one quoted request**. Add `--run` and type `yes` to collect. Any other reply cancels. Use filenames because stdin is reserved for confirmation. |
| Ask interactively | `opendevops chat` or a single request such as `opendevops "Check Docker"`. Supply paths, names and scopes as flags or local answers. Offline matching recognizes English and Russian keywords and can miss negation. |
| Automate | Choose a direct report, add `--json` and optionally `--fail-on-finding`. Keep stderr separate from stdout. See the [report schema](schema/report-v1.json). |

To run a single saved check in a container from the source directory (Bash):

```sh
docker build -t opendevops:local .
docker run --rm -i opendevops:local diagnose --file - < examples/rollout.log
```

The minimal image contains the CLI and CA certificates. Use a native installation for live tools. To build directly from source with Go, run `go build -o bin/ ./cmd/opendevops` and use `./bin/opendevops` or `.\bin\opendevops.exe`.

## Chat and models

**Without a model**, start here:

```sh
opendevops chat --provider offline --snapshots examples/rollout --namespace staging
```

At `>`, enter `Why did my deployment fail?`, then `yes`. Try `/history`. Next, enter `/do ci`, supply `examples/ci/failed.json` and confirm with `yes`. Expect two failed or timed-out jobs and one cancellation. `/do` lists dialogs, `/help` shows commands and `/exit` closes chat. Guided dialogs collect their own fields and do not append approvals to investigation history.

`offline` disables model requests. **Live checks can still connect.** Use saved inputs for a disconnected investigation. A snapshot chat disables `/do fix` and `/do scale`; start a fresh chat without snapshot flags for those tasks.

**With a local model**, start Ollama and download an instruction model, or use one already installed:

```sh
ollama pull qwen2.5:7b
opendevops models --url http://127.0.0.1:11434/v1
opendevops setup --provider local --url http://127.0.0.1:11434/v1 --model qwen2.5:7b
opendevops check-api
opendevops diagnose --file examples/rollout.log --ask "Which symptom should I verify first?"
```

Use the exact ID returned by `models`. For LM Studio use `http://127.0.0.1:1234/v1`, for llama.cpp `http://127.0.0.1:8080/v1`, or for vLLM `http://127.0.0.1:8000/v1` in **both** commands. Load the model and start the OpenAI-compatible server first. Use a loopback HTTP address, explicit port and `/v1`. Local failures do not switch to OpenAI.

**With OpenAI**, run `opendevops setup --connections`, select `openai`, optionally specify a model ID and decide whether to use OpenAI by default for chat and advice. Then enter the key at the hidden prompt. It goes to Windows Credential Manager, macOS Keychain or Linux Secret Service. For a headless process inject `OPENAI_API_KEY` from a secret manager. It takes precedence even after `opendevops setup --remove-key`.

The following example makes OpenAI the default. Skip the first command if you already chose `y` in the wizard.

```sh
opendevops setup --provider openai
opendevops check-api
opendevops chat --snapshots examples/rollout --namespace staging
```

`check-api` checks model metadata. Generation, credits and tool support require separate verification. A key alone does not enable cloud chat. `chat --provider` overrides `OPENDEVOPS_PROVIDER`, then saved settings. Use `OPENDEVOPS_MODEL` for OpenAI and `OPENDEVOPS_LOCAL_MODEL` / `OPENDEVOPS_LOCAL_URL` for local overrides. To disable model requests by default, run `opendevops setup --provider offline`.

**Ask follow-ups** in model-enabled chat. Try `Check the rollout`, confirm, then `/ask What evidence would distinguish a bad limit from a leak?`. With a tool-capable model, try `/agent Inspect Helm first, then check pods and events if necessary` or:

```sh
opendevops chat --agent --snapshots examples/rollout --namespace staging "Inspect Helm first. If a release failed, check pods and events."
```

The model may answer directly, propose a local dialog or request checks. Each batch needs a fresh `yes` (up to three batches, four model calls, five minutes). Verify `[ok]` steps. A model suggestion cannot supply command arguments or approve a write.

**What leaves your terminal:** model routing can send your message verbatim before a preview. Advice uses your question and aggregate rule counts with titles; agents also receive check names. OpenDevOps excludes raw evidence and target identifiers from the generated summary. Keep secrets and identifiers out of messages. Model replies are displayed as text.

## Resume an investigation

```sh
opendevops chat --provider offline --save --ttl 24h --snapshots examples/rollout --namespace staging "Check the rollout"
opendevops sessions list
opendevops sessions show ID
opendevops chat --provider offline --resume ID --snapshots examples/rollout --namespace staging
```

Confirm the first collection. Replace `ID` with the printed 16-character ID. Type `/history`, then `/rerun` and confirm. With identical inputs expect `POD003: 1 -> 1`. This compares rule counts. Supply targets again and check they are comparable.

Chat keeps 20 completed investigations in memory. `/save` writes a snapshot; `/clear` clears memory. Saved sessions contain check types, times and counts, without transcripts, raw inputs, targets or approvals. Default expiry is seven days. Use `opendevops sessions delete ID` for one copy or `opendevops sessions prune` for expired copies.

## Git, PRs and CI

**Review a patch.** From the examples directory's parent:

```sh
opendevops review --file examples/deployment.diff
opendevops review --file examples/deployment.diff --github
opendevops checklist --version v3.1.0 --file examples/deployment.diff
```

Expect `K8S001` for zero replicas and `IMG001` for `:latest`. The second command prints GitHub Actions warnings. The third generates a Markdown checklist with rule-specific tasks, tests, release steps and rollback preparation.

**In your own repository**, fetch the base and head history. Choose the appropriate comparison:

```sh
opendevops review
opendevops review --staged
opendevops review --base origin/main
git diff HEAD -- deploy/ | opendevops review --file - --json
opendevops checklist --version v3.1.0 --base v3.0.0 > release.md
```

The default checks tracked changes against `HEAD`; `--staged` checks the index; `--base` checks committed changes from the merge base. Review scans added lines in Dockerfiles, Containerfiles and YAML. Supply your actual release tags for the checklist. It creates tasks; you run the tests and publish separately.

**Gate a PR.** For example, save this as `.github/workflows/review.yml` in your project:

```yaml
name: Deployment review
on: pull_request
permissions:
  contents: read
jobs:
  review:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: actions/setup-go@v6
        with:
          go-version: '1.26.x'
          cache: false
      - run: go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
      - env:
          BASE_SHA: ${{ github.event.pull_request.base.sha }}
        run: opendevops review --base "$BASE_SHA" --github --fail-on-finding
```

Remove `--fail-on-finding` for warnings only. A clean `--github` review is silent. Use a separate run for `--json` or `--ask`.

**Find the failing job.** Try the saved runs first. For your own run, authenticate `gh` with Actions read access, open the repository and replace `RUN_ID` with the numeric ID from its URL (`/actions/runs/…`).

```sh
opendevops ci --file examples/ci/failed.json
opendevops ci --file examples/ci/healthy.json --fail-on-finding
gh run view RUN_ID --json jobs | opendevops ci --file - --json --fail-on-finding
```

The failed sample has four jobs. Start with `Run unit tests` and the timed-out `Wait for readiness`; the browser job was cancelled. Supply a complete job list. A `total_count` mismatch is an input error.

**Interpret exit codes:** `0` means success, including findings without a gate; `1` means `--fail-on-finding` matched; `2` means an error, cancellation or incomplete collection, even when a report was printed. Check `$?` in Bash/zsh or `$LASTEXITCODE` in PowerShell immediately after the command. Do not combine stderr and JSON with `2>&1`.

## Docker

**Replay** a container status, then check your current Docker context **live**:

```sh
echo 'api Restarting (1) 3 seconds ago' | opendevops diagnose --file -
docker context show
opendevops diagnose --source docker
opendevops plan --run "Check Git and Docker"
```

Expect `CTR001` for a restart or nonzero exit, `CTR002` for an unhealthy container. Inspect its startup logs and health probe. The combined plan uses the current repository and Docker daemon. Snapshot plans exclude live Git and Docker; replay saved diffs and status text with `--file` instead.

To pin the engine, pick a name from `docker context ls`, then preview `opendevops plan --docker-context lab "Check Docker"`. `chat` and `team` accept the same flag. Alternatively, save `docker` in the wizard and use `--saved`. The wizard offers a separate `docker info` check.

**Pin a Dockerfile image and open a draft PR.** In your own repository select a committed, literal `FROM …:latest` on local branch `main`. Set `DIGEST` to a registry-verified `sha256:` plus 64 lowercase hex digits. Adjust the path and one-based line number.

```sh
opendevops fix --repo . --base main --file Dockerfile --line 1 --digest "$DIGEST"
opendevops fix --repo . --base main --file Dockerfile --line 1 --digest "$DIGEST" --publish OWNER/REPO
```

Run the first command locally. `tested` means the patch applied to a private copy and resolved `IMG001` there. Build and test the image separately. Use `--patch` for just the local diff. See the [disposable Git example](fixes.md#try-it-locally) to practice.

Only run the second command to publish. Match the GitHub.com and local base commits. Save a token for `github` in `setup --connections` or inject `GH_TOKEN` (takes precedence). The optional GitHub check reads only the GraphQL viewer ID. Grant write access to contents and pull requests separately. Verify the destination, SHA, branch and diff. Type `approve ` followed by the exact fresh ID within five minutes. Expect `draft_created`, a new branch, a commit and a draft PR. Merge remains a separate decision.

## Kubernetes and Helm

**Replay** the three-step [rollout example](#get-the-examples). **Live**, check your active context before using the direct reports. If you saved a kubeconfig in setup, point your shell's `KUBECONFIG` at the same file so the standalone `kubectl` command checks the same configuration:

```sh
kubectl config current-context
opendevops diagnose --source kubernetes --namespace staging
opendevops diagnose --source helm --namespace staging
opendevops plan --context lab --namespace staging --run "Check the rollout"
```

The direct commands read pod statuses or failed/pending releases in the current context. The plan pins `lab`, lists pods and warning events with `kubectl` and reads the first page of deployed, failed and pending Helm releases. Ask for `Check Kubernetes` for just pods and events. Check namespace read permissions for each tool.

**Capture your own replay** in a private directory (Bash). Run the final line only after all three exports succeed:

```sh
snap=$(mktemp -d)
kubectl --context lab -n staging get pods -o json > "$snap/pods.json"
kubectl --context lab -n staging get events --field-selector=involvedObject.kind=Pod,type=Warning -o json > "$snap/events.json"
helm list --kube-context lab -n staging --deployed --failed --pending -o json > "$snap/releases.json"
opendevops plan --snapshots "$snap" --namespace staging --run "Check the rollout"
```

Events match by pod UID and namespace. Helm links use `app.kubernetes.io/instance`. A missing link can mean missing labels. Treat exports as private: they can contain workload configuration.

## Prometheus, Loki and Grafana

**Replay** the same 15-minute window with the outage and quiet data:

```sh
opendevops plan --snapshots examples/rollout --namespace staging --until 2026-01-15T12:15:00Z --run "Check rollout, Prometheus, Loki and Grafana"
opendevops plan --snapshots examples/quiet --namespace staging --until 2026-01-15T12:15:00Z --run "Check Prometheus, Loki and Grafana"
```

The first report associates one failed scrape, two error-pattern log lines and one annotation with the symptomatic pod (`OBS003`). The second shows a recovered target and empty logs and annotations. Save native responses as `prometheus.json`, `loki.json`, `grafana.json`. Replay requires an RFC3339 `--until`.

**Live**, choose origins for one cluster. Save read-only tokens under `prometheus`, `loki` and `grafana` in `setup --connections`. Stored tokens match the service and exact origin even when supplied via a URL flag without `--saved`. `OPENDEVOPS_PROMETHEUS_TOKEN`, `OPENDEVOPS_LOKI_TOKEN` and `OPENDEVOPS_GRAFANA_TOKEN` take precedence and follow the selected destination. Check it before confirming. Use HTTPS origins without paths or credentials; HTTP works only on literal loopback IPs.

```sh
opendevops plan --context lab --namespace staging --window 10m --limit 25 --prometheus https://metrics.example.org --loki https://logs.example.org --grafana https://grafana.example.org --run "Check rollout, Prometheus, Loki and Grafana"
```

For telemetry alone omit `--context lab` and `rollout`. To correlate, request all sources in one batch. Prometheus and Loki need `namespace` and `pod` labels; Grafana uses `namespace:staging` and `pod:NAME` tags. Matches by name can span reused pods. Check timestamps. For `at_limit` narrow the window (1–60 minutes) or adjust the per-source limit (1–100). For `no matching data`, verify labels and time range.

## Terraform, OpenTofu and Ansible

**Replay** saved inputs:

```sh
opendevops terraform --file examples/iac/terraform.json --compare examples/iac/opentofu.json
opendevops opentofu --file examples/iac/opentofu-drift.json
opendevops ansible --file examples/ansible/failed.json
opendevops plan --terraform examples/iac/terraform.json --opentofu examples/iac/opentofu-drift.json --ansible examples/ansible/failed.json --run "Compare Terraform and OpenTofu and check Ansible"
```

All five resources match in the first comparison. The last report shows `IAC001`: one match, three different ordered action sequences and one resource unique to each plan, despite identical totals. Ansible reports one changed task, one failed (`ANS001`) and one unreachable (`ANS002`). Changes alone are informational.

**Use current project data.** Generate saved plans in the respective initialized projects using the same state and inputs. Export them in a private workspace. For Ansible use your trusted inventory and playbook with the `ansible.posix.json` callback installed. These producer commands run outside OpenDevOps (Bash):

```sh
terraform show -json saved.tfplan > tf.json
tofu show -json saved.tofuplan > tofu.json
opendevops terraform --file tf.json --compare tofu.json
ANSIBLE_STDOUT_CALLBACK=ansible.posix.json ansible-playbook -i inventory site.yml --check > check.json
opendevops ansible --file check.json
```

Inspect producer errors as well as the reports. Plans need `format_version` 1.x and `resource_changes`; Ansible needs named tasks in `plays[].tasks[].hosts`. Matching actions do not guarantee matching values. Report commands read the JSON and never apply the supplied plans or run playbooks.

## Argo CD and Flux

**Replay** three controller resources:

```sh
opendevops gitops --kind argocd --namespace staging --name checkout --file examples/gitops/argocd-drift.json
opendevops gitops --kind flux --namespace staging --name checkout --file examples/gitops/flux-healthy.json
opendevops gitops --kind helmrelease --namespace staging --name checkout --file examples/gitops/helmrelease-stale.json
```

Expect `GITOPS001` for the out-of-sync Argo CD Application and stale Flux HelmRelease. The Kustomization is ready. Argo CD needs `Synced` and `Healthy`; Flux needs current-generation readiness without blockers.

**Live**, use `kubectl` credentials with `get` access to the named object. Select the controller object's namespace, which can differ from the application destination:

```sh
opendevops gitops --kind argocd --context lab --namespace argocd --name checkout
opendevops gitops --kind flux --context lab --namespace flux-system --name checkout
opendevops gitops --kind helmrelease --context lab --namespace staging --name checkout
```

For `plan --snapshots DIR`, name the files `argocd.json`, `flux.json`, `helmrelease.json`. A combined plan shares one `--name` and namespace. Mention both `Kustomization` and `HelmRelease` to select both Flux resources.

## Cloud VMs

**Replay all six providers**, then select three in chat:

```sh
opendevops plan --cloud-snapshots examples/cloud --run --json "Check VMs"
opendevops chat --provider offline --cloud-snapshots examples/cloud "Check Yandex Cloud, Selectel and VK Cloud"
```

After `yes`, look in `inventory` for totals by lifecycle state. AWS, Azure, Yandex Cloud and Selectel have failed or impaired VMs (`CLOUD001`). VK Cloud has an unknown state (`CLOUD002`). Stopped or provisioning VMs alone do not trigger findings in GCP. Compare VM counts as well as rule counts: each rule fires at most once per provider.

**Live**, sign in as the same user who runs OpenDevOps. In `setup --connections`, choose `aws`, `gcp`, `azure`, `yandex`, `selectel` or `vk`. Confirm the offered CLI sign-in or named OpenStack check separately. For AWS choose `configure` for SSO setup or `login` to sign in. A profile or project without the AWS region or GCP zone supplies only a cluster authentication default. Save both values for inventory and try `opendevops plan --saved "Check VMs"`, or supply both flags as below. The last column names the file for your own [inventory replay](../examples/cloud).

| Provider | Prepare read access | Snapshot |
|---|---|---|
| AWS | AWS CLI v2: `aws configure sso --profile inventory`, then `aws sso login --profile inventory`. Allow `ec2:DescribeInstanceStatus` in the region. | `aws.json` |
| Google Cloud | `gcloud auth login`; grant `compute.instances.list` on the project. Choose a zone. | `gcp.json` |
| Azure | `az login --tenant TENANT_ID`; supply a subscription UUID and resource group. Reader access must cover VMs, instance views and linked network resources. | `azure.json` |
| Yandex Cloud | `yc init`; select a named profile with `compute.auditor` on the folder. Use the 20-character folder ID, not its name. | `yandex.json` |
| Selectel | Use the project service user's RC settings, `compute.server.viewer` and the pool as region. | `selectel.json` |
| VK Cloud | Use the project's OpenRC v3 settings from API access, `nova_view` and the region from that file. | `vk.json` |

For **Selectel and VK Cloud**, install OpenStackClient 10.1+ and create distinct project profiles under `clouds:` in your user `clouds.yaml`. Set each endpoint, user domain, project ID and region from the provider. Keep secrets in protected `secure.yaml` or equivalent. Verify noninteractive access: OpenDevOps runs `openstack` from your home directory and filters out `OS_*` variables.

```sh
opendevops plan --aws-profile inventory --aws-region us-east-1 --run "Check AWS"
opendevops plan --gcp-project example-lab --gcp-zone us-central1-a --run "Check GCP"
opendevops plan --azure-subscription 11111111-2222-3333-4444-555555555555 --azure-group staging --run "Check Azure"
opendevops plan --yandex-profile lab --yandex-folder b1g0123456789abcdef0 --run "Check Yandex Cloud"
opendevops plan --selectel-cloud selectel-read --selectel-region ru-3 --run "Check Selectel"
opendevops plan --vk-cloud vk-read --vk-region RegionOne --run "Check VK Cloud"
```

Combine scope pairs in one command and ask `Check VMs` for all attached providers. Keep live scopes separate from snapshot mode. Each provider supports one scope and up to 100 VMs per check. Narrow oversized scopes. An inventory error is different from zero VMs. A running VM still needs application checks.

## Linux over SSH

**Replay** the incident and healthy baseline:

```sh
opendevops plan --linux-snapshots examples/linux/incident --run "Check Linux"
opendevops plan --linux-snapshots examples/linux/healthy --run "Check Linux"
```

The first shows a failed unit (`LNX001`), `/` at 95% (`LNX002`) and elevated pressure (`LNX003`). The second has no matching rules. For custom replay save `service.txt`, `disk.txt` and `pressure.txt` using the [fixed command formats](ssh.md#interpret-results).

**Live**, use OpenSSH and a non-root account that can read systemd, GNU `df` and `/proc/pressure` without `sudo`. Verify the server fingerprint independently. Put its trusted entry in a dedicated `known_hosts` file using the exact hostname or `[host]:port` for a nonstandard port. Load a passphrase-protected identity into your agent first.

```sh
opendevops plan --ssh-host app.example.org --ssh-user monitor --ssh-port 22 --known-hosts "$HOME/.ssh/monitor_hosts" --identity "$HOME/.ssh/monitor" --service nginx.service --run "Check Linux"
```

Use an actual host or IP and expanded file paths. SSH configuration aliases are bypassed. Without `--service`, a general live Linux request checks disk and pressure. PSI `some avg60` measures time tasks stalled over 60 seconds. Investigate CPU at 50% or memory/I/O at 10%; the root filesystem threshold is 90%. Each SSH command has 15 seconds. A missing PSI file fails that check.

## Teams and MCP

**Split an investigation** across specialists:

```sh
opendevops team --allow pods,events,releases,disk --budget 4 --snapshots examples/rollout --namespace staging --linux-snapshots examples/linux/incident --run "Check the rollout and disk"
```

Review four checks and type `yes`. The rollout role reports `POD001`, `POD003`, `HELM001`; Linux reports `LNX002`. The coordinator preserves conflicting signals. The other roles cover telemetry, infrastructure, clouds and the workspace. Use `plan` for detailed evidence. For live checks replace snapshot flags with the corresponding scopes.

Every selected check must be in `--allow` and fit the shared `--budget` (default 12, range 1–32). To request separate explanations, add `--provider local --ask "What should I verify?"` before the request with a configured model. Each specialist receives its own aggregate findings.

**Connect an MCP client.** Configure a stdio server with the absolute path to the executable and these arguments, replacing the example directory:

```json
{
  "command": "/usr/local/bin/opendevops",
  "args": ["mcp", "--serve", "--allow", "disk,pressure", "--linux-snapshots", "/path/to/OpenDevOps/examples/linux/incident", "--budget", "2"]
}
```

Starting the process authorizes the listed snapshot reads. Call `inspect_linux` with `{"checks":["disk"]}`. Expect `{"role":"linux","checks":["disk"],"rules":{"LNX002":1}}`. One check remains in the budget. The server reads local files only and does not accept `--saved`. See the [MCP guide](mcp.md) for client configuration and a two-role example.

## Incidents and scaling

**Replay a capacity incident** with the sample `scale.json`:

```sh
opendevops incident --snapshots examples/rollout --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events,releases,prometheus,loki --until 2026-01-15T12:15:00Z --run "Check rollout, Prometheus and Loki"
```

Confirm the read. Expect `diagnosed`: two desired replicas, one below target. The pod also ran out of memory. Adding a replica does not address the memory limit. Replay cannot remediate.

**Diagnose live** with `get` on the named `deployments/scale` and permission to list pods and events in the namespace:

```sh
opendevops incident --context lab --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events --run "Check Kubernetes"
```

`yes` authorizes reads only. `--from` is the expected `spec.replicas`, independent of ready pods. Use distinct counts from 1 to 100. Check whether an autoscaler or GitOps controller owns this value. A write also needs `patch` on that Scale.

**Choose one path** if a change is appropriate:

1. For a direct scale preview, run `opendevops change scale --context lab --namespace staging --name checkout --from 2 --to 3`. Add `--run` to read live state and open a review. The default engine builds the patch internally. Optional `--engine terraform` (Terraform 1.x) or `--engine ansible` (ansible-core 2.20+ on Unix) uses a built-in local template. Only `kubectl` submits the checked patch.
2. For diagnosis, separate approval and repeat checks, use:

```sh
opendevops incident --context lab --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events --budget 4 --run --remediate "Check Kubernetes"
```

Two checks across two passes cost four. After `yes`, inspect the observations. For either path review the exact target, UID, resource version, counts, expiry and recovery policy. **Only `approve ` plus the full fresh 64-character ID within five minutes authorizes the change.** A second `yes` declines. The server tests UID, version and old count before replacing `spec.replicas`.

`verified` confirms the desired count. For an incident compare `before`, `after` and `rule_delta` in `--json` output. Check readiness separately:

```sh
kubectl --context lab -n staging rollout status deployment/checkout --timeout=2m
```

## Recovery

Check the exit code and `changes.jsonl` beside the `config.json` shown by `opendevops setup --status`. Match the plan ID to your local report. For an `incomplete` incident inspect `change.status` as well: the follow-up can fail after a successful change.

**Interrupted or uncertain scale:** first read the exact target:

```sh
kubectl --context lab -n staging get deployments.apps checkout --subresource=scale -o json
```

- `stale` or `expired`: compare UID, version and `spec.replicas`, check controller activity and start a fresh review.
- `rolled_back`: after a confirmed write and failed verification read, a conditional reverse patch tested the exact post-write UID, version and count. A new read confirmed restoration. The command still exits `2`.
- `write_uncertain`, `rollback_skipped`, `rollback_uncertain` or an unfinished `write_started` / `rollback_started`: compare current state with the report and cluster audit before acting. Avoid blind retries. A process crash cannot trigger recovery.
- To undo a verified change later, if the same Deployment still requests three replicas and the intended count is two, preview `opendevops change scale --context lab --namespace staging --name checkout --from 3 --to 2`. Obtain fresh approval with `--run`. See [scale recovery](changes.md#3-verify-or-recover).

**Interrupted draft PR:** for `branch_uncertain`, `commit_uncertain`, `draft_uncertain` or an unfinished publication stage, inspect the proposed GitHub branch, commit and open PRs against the reviewed base SHA. Check for later work before closing a draft or removing a branch. Publication has no automatic retry or undo.

**CLI upgrade failed:** restore the previous verified executable or reinstall the previous verified package (`sudo apt install --allow-downgrades ./PREVIOUS.deb`). Restore CI version pins and repeat the offline check. Keep settings, sessions and the audit log in place.

## Troubleshooting

| Symptom | Next step |
|---|---|
| Wrong version or missing executable | Run `type -a opendevops` or `Get-Command opendevops -All`. Check the OS/CPU and `PATH`. On checksum mismatch, download the asset and matching checksum list from the same release again. |
| Missing tool or wrong copy | Run `opendevops setup --tools`, test the executable as the same OS user, then set or reset its path. Run `opendevops setup` in a terminal; CI, pipes and JSON skip automatic setup. |
| Invalid config or unavailable key store | Back up and restore `config.json`, or move just that file aside and rerun setup. Unlock the OS credential store or inject `OPENAI_API_KEY` for headless use. |
| Model error | Check `setup --status`, local server URL and exact ID. For OpenAI 401/403 check key source and model access; for 429 check quota and rate limits. Retry a report without `--ask` for local results. |
| Empty diff, invalid JSON or input over 2 MiB | Check `git status --short` and `git merge-base origin/main HEAD`. Fetch history. Reduce the scope at the source; keep complete diff hunks and JSON documents. |
| `Forbidden` or partial report | Check `kubectl --context lab auth can-i list pods -n staging` and repeat for `events`. Inspect `steps` for `failed` or `skipped`. Check credentials, scopes and network access. Most CLI reads time out after 30 seconds; telemetry GETs after 10 seconds. |
| SSH trust error | Check the exact host, port, verified entry and identity permissions. Confirm key rotation independently before updating the trust file. |
| `engine_failed` | Check `kubectl version --client -o json`, `terraform version -json` or `ansible-playbook --version` and private temporary directory access. Review again after correcting the failure. |

For a reproducible support request include the CLI version, OS, CPU, exit code and synthetic inputs. Remove credentials, private paths and resource names. See [troubleshooting](troubleshooting.md) and the [rule catalog](evaluations.md).
