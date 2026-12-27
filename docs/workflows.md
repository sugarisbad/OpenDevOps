# Using OpenDevOps in chat · v3.1.0

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


**English** · [Русский](workflows.ru.md) · [Knowledge base](README.md) · [Manual](manual.md) · [Local tools](tools.md) · [Home](../README.md)

## Install and try it

Download the [v3.1.0 release](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0) and follow the [installation and checksum instructions](how-to.md#install), or use Go 1.26+:

```sh
go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
opendevops version
opendevops chat
```

Expect `opendevops 3.1.0`. If using the Windows binary directly, replace `opendevops` with `.\opendevops-windows-amd64.exe`.

On first use, including upgrades from older settings, `opendevops` and `opendevops chat` without arguments open the full wizard in a terminal:

1. Review executable paths. Press Enter at the tool list to save.
2. Select missing clients by name or number, separated by commas. Review the package commands and type exactly `yes` to install, or press Enter to skip. Reopen this step with [`opendevops setup --install`](install-tools.md).
3. Choose [connections](connections.md) by name, e.g. `docker,kubernetes`, or press Enter to finish. Each connection saves before the optional login or access check. Review the destination at `[y/N]`; Enter skips the check. To disable model requests, select `offline` and check for `OPENDEVOPS_PROVIDER` overrides.

At `>` type `Show CLI version`, then `/do` to list dialogs. Type `/exit` to leave. `opendevops chat --provider offline` skips the wizard and starts without a model or saved targets.

## Start with an empty cloud project

Start `opendevops chat --provider offline` without snapshots. Each request below starts a new dialog. Enter identifiers at the prompts and review each operation separately.

| Request | What to expect |
|---|---|
| `Create a cluster in Yandex Cloud` | [Provision a managed cluster or K3s](provision.md), verify it or resume an interrupted operation. |
| `Create cloud infrastructure` | [Prepare Terraform for five other clouds](infra.md). Choose `managed` or `k3s`; export approval only creates files. Apply separately. |
| `Verify cluster readiness` | Check the expected server version, worker count and DNS endpoints after deployment. |
| `Deploy an application` | [Create a workload](platform.md) in an existing namespace with an optional database. |
| `Set up CI/CD` | [Export build, pipeline and GitOps files](delivery.md). Use `Update deployment image` for a direct, reviewed rollout. |
| `Set up monitoring` | [Install a monitoring stack](observe.md) in an isolated namespace. `Plan cluster maintenance` reads version and node capacity. |

**Try a cost preview without an AWS account.** Ask `Create cloud infrastructure`. Enter one answer at a time:

1. Cloud, account, region and cluster name: `aws` → `123456789012` → `us-east-1` → `lab-eks`.
2. Mode, workers, admin address and version: `managed` → `2` → `203.0.113.10/32` → `1.34`.
3. Example hourly rates in US cents: `5` per worker → `10` for the control plane. Enter an absolute output path such as `/home/alex/lab-eks` or `C:\Users\Alex\lab-eks`.

Look for `USD 146.00/month`: 730 hours × (2 × $0.05 + $0.10), excluding disks, addresses, traffic, load balancers and taxes. Answer `no` at `Type yes to continue:` to cancel before the path check. No files or cloud resources are created. For a real project, replace the example values and [review the export](infra.md#2-approve-the-local-export).

## Try it without a cluster, model or credentials

**Offline** means no model. Live checks can still contact services after confirmation. To try the examples below without a cluster or credentials, download the [sample repository](https://github.com/sugarisbad/OpenDevOps/archive/refs/tags/v3.1.0.zip), extract it and open a terminal in the folder containing `examples`. Or use Git:

```sh
git clone --branch v3.1.0 --depth 1 https://github.com/sugarisbad/OpenDevOps.git
cd OpenDevOps
opendevops chat --provider offline --snapshots examples/rollout --namespace staging
```

Try each request at `>`. Enter each answer on its own line **when prompted**:

| Request | Answers, in order | Expected result |
|---|---|---|
| `Why did my deployment fail?` | `yes` | Kubernetes pods, events and Helm; look for `POD003` and `HELM001` |
| `Check CI` | `examples/ci/failed.json` → `yes` | Two failed or timed-out jobs, one cancelled |
| `Diagnose a saved log` | `examples/rollout.log` → `yes` | `POD002` image pull failure |
| `Review a saved patch` | `file` → `examples/deployment.diff` → `yes` | Findings for the patch |
| `Create a release checklist` | `v3.1.0` → `file` → `examples/deployment.diff` → `yes` | Markdown checklist; no release is published |
| `Run a team investigation` | `pods,events,releases` → `yes` | Aggregate rollout report |
| `Investigate an incident` | `checkout` → `2` → `3` → `pods,events,releases` → `yes` | `diagnosed`: two desired replicas, one below target |

Use `/do ci`, `/do diagnose`, `/do review`, `/do checklist`, `/do team` or `/do incident` if a request is misunderstood. Required fields cancel on blank input. The first request above is a regular investigation, so you can also try `Save this session` → `yes`. The separate dialogs do not append operations or approvals to investigation history.

## Use saved live targets

Run `opendevops setup --connections` outside chat. For example, choose `docker`, enter an existing context from `docker context ls`, and optionally allow `docker info`. Press Enter at the menu to finish. Restart chat to reload targets.

```sh
opendevops setup --status
opendevops chat --saved --provider offline "Check Docker"
```

Check the context in the preview. Type `yes` to list containers or `no` to cancel. To use a different context just once, try `opendevops chat --docker-context lab "Check Docker"` with your own context. `opendevops setup --forget docker` removes the saved choice.

Only bare interactive `opendevops` and `opendevops chat` attach saved targets automatically. Add `--saved` with any chat flags or request, or with `plan`, `team` or `incident` (cluster and telemetry only). `--saved` excludes all snapshot directories. `--save` records investigation history; resuming a session does not restore targets or approvals.

## Choose a model

For **Ollama**, run your local server, load an instruction model and use its actual ID:

```sh
opendevops models
opendevops setup --provider local --model qwen2.5:7b
opendevops chat --provider local
```

For **LM Studio** or **llama.cpp**, add `--url http://127.0.0.1:1234/v1` or your actual loopback API root to both `models` and `setup`. For **OpenAI**, select `openai` in `opendevops setup --connections`. Enter an optional model ID and decide whether to make OpenAI the default before entering the key at the hidden prompt. `OPENAI_API_KEY` takes precedence. For one chat, run `opendevops chat --provider openai`. Never paste a key into chat. [Provider setup and privacy](chat.md)

Simple phrases open dialogs locally. Other requests may go to the selected model **verbatim**. Keep secrets and private identifiers out of messages. In chat, try `/agent Check the failed GitHub Actions jobs` with a tool-capable model. If the model proposes `ci`, first type `yes` to open the dialog. Then supply the file and approve the read. The model can also reply without running anything. Check the CLI report, not a claim in a reply.

The model may propose a dialog name, never a path, cluster, replica count or approval. Supply these separately at the CLI prompts. With a model enabled, `team` and `incident` additionally offer an optional question to send with each specialist's aggregate findings. Press Enter to skip. `/ask QUESTION` requests advice without starting a workflow.

## Create a cluster

Ask `Create a Kubernetes cluster` or enter `/do provision`. Supply the Yandex Cloud scope, select `managed` or `k3s`, then review the resources and costs. Answer `no` at the first confirmation to stop before cloud access. For the live flow, recovery and `/do destroy`, follow the [provisioning guide](provision.md). Both dialogs require a chat without snapshots.

On an existing cluster, ask `Deploy an application` or use `/do platform`. Have the kubeconfig path, context, namespace, image digest and port ready. [Choose optional data and network services](platform.md) and review their costs before approval.

Ask `Set up CI/CD` or use `/do delivery` to export build, CI and GitOps files. Review the generated files, commit them separately and promote a tested image by digest. `Update deployment image` (`/do rollout`) is for direct Kubernetes changes. [Follow the delivery guide](delivery.md) to choose one promotion path.

## Change the desired replica count

Start a fresh chat **without snapshots**. This example uses a sample target. For a live run use your own context, namespace, Deployment and expected count. Check autoscaler and GitOps ownership first.

```sh
opendevops chat --context lab --namespace staging
```

```text
> Scale the deployment to three replicas
Deployment name (blank cancels): checkout
Expected current desired replicas (1-100) (blank cancels): 2
New desired replicas (1-100) (blank cancels): 3
Patch engine (blank for native, terraform or ansible):
Offline preview | Context "lab" | Deployment staging/checkout | desired replicas: 2 -> 3
Read live state and prepare a separate approval?
Type yes to continue: no
```

This example stops before contacting Kubernetes. The dialog asks for a missing context and prompts for the namespace unless you passed `--namespace`. The number in the sentence is **not** an argument. Enter the actual desired counts at the prompts. Leave the engine blank for native scaling or use a [built-in template](changes.md#terraform-and-ansible-execution).

For a live review, enter `yes`. Review the UID, version, counts, expiry and rollback terms. Only `approve ` followed by the **full fresh 64-character ID** authorizes the patch. A second `yes` declines. A verified desired count does not establish pod readiness. If the result is uncertain, [inspect the live state before retrying](changes.md#3-verify-or-recover).

Use `/do incident` for diagnosis before the review. Include `pods,events`, leave the mode blank for read-only diagnosis, or enter `remediate` to request separate scale approval and follow-up checks. [Incident guide](incidents.md)

## More tasks

- **Dockerfile:** `Fix the Dockerfile` or `/do fix`. Enter repository root, base branch, relative Dockerfile path, `FROM` line number, and an independently verified `sha256:` digest. Leave the GitHub destination blank for a local test against committed content. Publishing a [draft PR](fixes.md) to `OWNER/REPO` requires `GH_TOKEN` or the saved `github` token and fresh approval. The optional GitHub viewer ID check does not verify repository permissions. No automatic merge.
- **Infrastructure:** `Compare Terraform and OpenTofu`, `Check Ansible` or `Check Argo CD`. Provide files or the workload name separately. Attach [cloud scopes](cloud.md), [SSH settings](ssh.md) or [telemetry origins](observability.md) with `--saved` or explicit chat flags. Replay example: `opendevops chat --provider offline --cloud-snapshots examples/cloud "Check Yandex, Selectel and VK Cloud"`.
- **Preferences:** `Show settings`, `List local models`, `Check model API`, `Switch provider`. Saving a provider affects future chats. Use a separate terminal for credentials and cloud login.
- **History:** `Show chat history`, `Save this session`, `List saved sessions`, `Show a saved session`, `Resume my session`, `Repeat the last checks`, `Delete a session`, `Prune expired sessions`, `Clear the history`. [What is stored](sessions.md)
- **External clients:** `Show MCP setup example` or `/do mcp` prints instructions. Follow the [MCP guide](mcp.md) to let your client launch `opendevops mcp --serve` as a separate stdio process. Launch authorizes the listed local snapshot reads within the check budget. No live targets or `--saved`. Use explicit CLI commands for JSON, CI exit gates and stdin files. Chat does not run arbitrary shell commands.
