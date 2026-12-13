# Using OpenDevOps in chat

English · [Русский](workflows.ru.md) · [Manual](manual.md) · [Local tools](tools.md) · [Home](../README.md)

## Install and try it

Use the [Windows or macOS instructions](support.md), [Linux packages or binaries](linux.md), or Go 1.26+:

```sh
go install github.com/sugarisbad/OpenDevOps/v2/cmd/opendevops@v2.2.0
opendevops version
opendevops chat --provider offline
```

Expect `opendevops 2.2.0`. At `>` type `Show CLI version`, then `/do` to list dialogs. Type `/exit` to leave. If using the Windows binary directly, replace `opendevops` with `.\opendevops-windows-amd64.exe`.

**Offline** means no model. Live checks can still contact services after confirmation. To try the examples below without a cluster or credentials, download the [sample repository](https://github.com/sugarisbad/OpenDevOps/archive/refs/tags/v2.2.0.zip), extract it and open a terminal in the folder containing `examples`. Or use Git:

```sh
git clone --branch v2.2.0 --depth 1 https://github.com/sugarisbad/OpenDevOps.git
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
| `Create a release checklist` | `v2.2.0` → `file` → `examples/deployment.diff` → `yes` | Markdown checklist; no release is published |
| `Run a team investigation` | `pods,events,releases` → `yes` | Aggregate rollout report |
| `Investigate an incident` | `checkout` → `2` → `3` → `pods,events,releases` → `yes` | `diagnosed`: two desired replicas, one below target |

Use `/do ci`, `/do diagnose`, `/do review`, `/do checklist`, `/do team` or `/do incident` if a request is misunderstood. Required fields cancel on blank input. The first request above is a regular investigation, so you can also try `Save this session` → `yes`. The separate dialogs do not append operations or approvals to investigation history.

## Choose a model

For **Ollama**, run your local server, load an instruction model and use its actual ID:

```sh
opendevops models
opendevops setup --provider local --model qwen2.5:7b
opendevops chat --provider local
```

For **LM Studio** or **llama.cpp**, add `--url http://127.0.0.1:1234/v1` or your actual loopback API root to both `models` and `setup`. For **OpenAI**, run `opendevops setup` in a terminal to store the key, then `opendevops chat --provider openai`. Never paste a key into chat. [Provider setup and privacy](chat.md)

Simple phrases open dialogs locally. Other requests may go to the selected model **verbatim**. Keep secrets and private identifiers out of messages. In chat, try `/agent Check the failed GitHub Actions jobs` with a tool-capable model. If the model proposes `ci`, first type `yes` to open the dialog. Then supply the file and approve the read. The model can also reply without running anything. Check the CLI report, not a claim in a reply.

The model may propose a dialog name, never a path, cluster, replica count or approval. Supply these separately at the CLI prompts. With a model enabled, `team` and `incident` additionally offer an optional question to send with each specialist's aggregate findings. Press Enter to skip. `/ask QUESTION` requests advice without starting a workflow.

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

This example stops before contacting Kubernetes. Without the two flags the CLI asks for context and namespace first. The number in the sentence is **not** an argument. Enter the actual desired counts at the prompts. Leave the engine blank for native scaling or use a [built-in template](changes.md#terraform-and-ansible-execution).

For a live review, enter `yes`. Review the UID, version, counts, expiry and rollback terms. Only `approve ` followed by the **full fresh 64-character ID** authorizes the patch. A second `yes` declines. A verified desired count does not establish pod readiness. If the result is uncertain, [inspect the live state before retrying](changes.md#3-verify-or-recover).

Use `/do incident` for diagnosis before the review. Include `pods,events`, leave the mode blank for read-only diagnosis, or enter `remediate` to request separate scale approval and follow-up checks. [Incident guide](incidents.md)

## More tasks

- **Dockerfile:** `Fix the Dockerfile` or `/do fix`. Enter repository root, base branch, relative Dockerfile path, `FROM` line number, and an independently verified `sha256:` digest. Leave the GitHub destination blank for a local test against committed content. A destination `OWNER/REPO` requires `GH_TOKEN` and fresh approval before publishing a [draft PR](fixes.md). No automatic merge.
- **Infrastructure:** `Compare Terraform and OpenTofu`, `Check Ansible` or `Check Argo CD`. Provide files or the workload name separately. Attach [cloud scopes](cloud.md), [SSH credentials and trusted host keys](ssh.md) or [telemetry origins](observability.md) with chat flags before asking about these sources. Example: `opendevops chat --provider offline --cloud-snapshots examples/cloud "Check Yandex, Selectel and VK Cloud"`.
- **Preferences:** `Show settings`, `List local models`, `Check model API`, `Switch provider`. Saving a provider affects future chats. Use a separate terminal for credentials and cloud login.
- **History:** `Show chat history`, `Save this session`, `List saved sessions`, `Show a saved session`, `Resume my session`, `Repeat the last checks`, `Delete a session`, `Prune expired sessions`, `Clear the history`. [What is stored](sessions.md)
- **External clients:** `Show MCP setup example` prints instructions. Launch the [MCP server](team.md#connect-an-mcp-client) separately because the client needs its own stdin/stdout. Use explicit CLI commands for JSON, CI exit gates and stdin files. Chat does not run arbitrary shell commands.
