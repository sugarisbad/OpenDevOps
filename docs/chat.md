# Terminal chat and local models

This guide describes terminal conversations. The [private panel](operations.md) uses a narrower evidence review that receives rule IDs. Browser WASM has no remote inference.


[Knowledge base](README.md) · [Сценарии чата на русском](workflows.ru.md)

**Guided dialogs in v2.1:** [English examples](workflows.md) · [Примеры на русском](workflows.ru.md). Type `/do` to list dialogs or `/do NAME` to open one directly. For example, `/do scale` requests the target, expected count and new count locally, then offers a live review. The separate exact approval still applies.

Run `opendevops` or `opendevops chat` in a terminal to start chat after [first-run setup](setup.md). Both attach [saved connections](connections.md); use `chat --saved=false` to omit the targets. With flags or a request, add `--saved` to attach them. `opendevops` without arguments prints help in CI or with redirected streams. For a single turn, quote the request as one argument:

```sh
opendevops "Check my containers"
opendevops chat --context dev --namespace staging "Check Kubernetes and Helm"
```

## Try it without credentials

From a checkout, run `opendevops chat --provider offline --snapshots examples/rollout --namespace staging`. At the prompt:

```text
> Why did my deployment fail?
OpenDevOps | read-only plan
  1. [planned] pods: examples/rollout/pods.json (namespace: staging)
  2. [planned] events: examples/rollout/events.json (namespace: staging)
  3. [planned] releases: examples/rollout/releases.json (namespace: staging)
Run these checks? Type yes to continue: yes
```

Look for `OOMKilled`, `BackOff` and a failed Helm revision. Type `/help` for commands and `/exit` to leave. Any response other than `yes` cancels collection. Offline mode recognizes English and Russian keywords; it cannot interpret negation or answer general questions. [Supported checks and scopes](planning.md) also apply to chat.

## Investigation history

Type `/history` to see the last 20 completed investigations. Chat keeps them in memory by default. Use `/save` to write a local snapshot, `/sessions` to list snapshots and `/resume ID` to load one. `/rerun` proposes the latest checks with current targets and compares rule counts after confirmation. See [sessions, expiry and deletion](sessions.md).

## Use your own model

Start a local **OpenAI-compatible** server and load a chat/instruction model. OpenDevOps uses `GET /v1/models` for discovery and non-streaming `POST /v1/chat/completions` for messages. It does not install model weights. Use an alias if your server returns a file path instead of a model ID.

| Server | API root | Preparation |
|---|---|---|
| Ollama | `http://127.0.0.1:11434/v1` (default) | Start Ollama and pull a model, e.g. `ollama pull qwen2.5:7b`. |
| LM Studio | `http://127.0.0.1:1234/v1` | Load a model and start the local server. |
| llama.cpp | `http://127.0.0.1:8080/v1` | Run `llama-server -m model.gguf --alias my-model --host 127.0.0.1 --port 8080`. |
| vLLM | `http://127.0.0.1:8000/v1` | Serve a chat model on loopback with a short model alias. |

For example, with LM Studio:

```sh
opendevops models --url http://127.0.0.1:1234/v1
opendevops setup --provider local --url http://127.0.0.1:1234/v1 --model MODEL_ID
opendevops check-api
opendevops chat
```

Replace `MODEL_ID` with an exact listed ID. `check-api` checks the list without generating text. Discovery is optional if you know the ID and the server only implements chat completions. A complete answer needs `finish_reason: "stop"` and text content. Missing usage counts appear as zero. For small models that struggle to return a selection, use `/ask QUESTION` directly, or combine offline checks with `--ask`:

```sh
opendevops diagnose --file examples/rollout.log --ask "What should I check first?"
```

Local URLs accept HTTP on `127.0.0.1`, `localhost` or `[::1]` with an explicit port and `/v1`. The client bypasses proxies, rejects redirects and sends no credentials. It never switches to OpenAI on failure. Choose a server and model you trust to process prompts locally; the CLI cannot control server-side forwarding or logging.

## Switch providers

`opendevops setup --provider offline` disables model requests. `opendevops setup --provider openai` opts chat and reports into OpenAI. Configure the key using `opendevops setup` or `OPENAI_API_KEY`. Without an explicit provider, chat defaults to offline even with an existing key. As in v1.0, `--ask` and `check-api` can use that key automatically when no provider is selected.

`opendevops setup --status` shows effective settings. `chat --provider` overrides `OPENDEVOPS_PROVIDER`, which overrides the saved provider. `OPENDEVOPS_LOCAL_URL` and `OPENDEVOPS_LOCAL_MODEL` override local settings. `OPENDEVOPS_MODEL` selects the OpenAI model only. Configuration saves no prompt history or model credentials.

## What goes to the model

1. Simple requests such as `Check Docker` or `Check CI` use local matching. In model mode, other messages go to the provider **before** the plan appears. Normal routing accepts an array of built-in check names or a single `workflow:NAME` selection. Model-proposed dialogs need confirmation to open. Unknown names, extra arguments and malformed responses cannot run. An empty selection asks for advice only.
2. Provide scope with `--context`, `--namespace` (default `default`), `--snapshots`, `--name`, `--terraform`, `--opentofu` and `--ansible`. Missing required targets are requested separately. Paths, names and flags never come from the model or the prose. Check the preview and type `yes` to proceed.
3. After successful collection, the CLI prints local evidence and asks the model to explain the question using counts by rule ID and issue title. A normal turn can make two generation calls. Usage printed with an answer is for that answer only. Failed checks still print the local report.
4. `/ask QUESTION` skips selection and uses the latest successful counts. After resume, advice and `/agent` can use the latest saved counts labeled as historical. A new collection clears the previous advice context even if it fails. `/clear` forgets all in-memory history. No transcript is saved.

Keep secrets and identifiers out of messages; questions sent to a provider are sent verbatim. Tool output, paths, scope inputs and raw evidence stay outside the generated summary. Advice is displayed as text, never executed. The guided dialogs reuse the [change runner](changes.md) and [draft PR review](fixes.md). For deterministic automation and JSON use [plan](planning.md).

## Multi-step investigations

Use `/agent QUESTION` to ask the model directly, or `opendevops chat --agent` for tool calling on requests that do not match a local dialog. Choose OpenAI or a local server **and model** that support function calling. `check-api` alone cannot verify this capability. Use normal chat if your model cannot reliably produce tool calls.

On the first decision only, the model can propose `start_workflow` with a single catalog name instead of `inspect`. Accepting the suggestion leaves the investigation loop for a local dialog. The model cannot fill fields, run a dialog after inspecting findings, or approve a change. The optional specialist question in `team` or `incident` starts separate advice calls outside the investigation loop.

Try a saved incident without a live cluster:

```sh
opendevops chat --agent --snapshots examples/rollout --namespace staging \
  "Inspect Helm releases first. If one failed, check pods and events. What should I verify?"
```

An example investigation:

1. The model requests `inspect` with `{"checks":["releases"]}`. The CLI shows the target and asks for `yes`. The local report identifies a failed release.
2. The model sees `HELM001` and its count. It can ask for `pods` and `events`. This requires a **new confirmation**. The report now shows `POD001` and `POD003`.
3. The next request includes both aggregate observations. The model can suggest comparing memory usage with limits. Neither the failed release nor an out-of-memory event alone establishes causality.

Models can answer immediately or group checks differently. Only a printed `[ok]` step indicates successful collection. The model cannot specify arguments, approve its own checks or issue a write. Each decision is a fresh generation with the original question and the accumulated check names and rule counts. `/ask` after a successful investigation uses combined counts.

### Scope and limits

- Snapshot directories exclude saved live targets, Git and Docker. Otherwise you can select a Docker engine with `--docker-context NAME`. Cluster access needs a saved context, `--context` or a response to the context prompt. Check the namespace before confirming.
- Attach infrastructure files with `--terraform`, `--opentofu` and `--ansible`. GitOps checks require `--name`. The available function schema names the attached check types, never their paths or targets. Request Terraform and OpenTofu together for a comparison. Request events with pods so they can be correlated within a batch.
- Attach [telemetry](observability.md) with `--prometheus URL`, `--loki URL` and `--grafana URL`, or use `--snapshots DIR --until RFC3339` for offline replay. To match metrics, logs and annotations to symptomatic pods, request them together. Only the CLI supplies queries, time windows and result limits.
- Attach [VM inventories](cloud.md) with the provider's two scope flags or `--cloud-snapshots DIR`. In offline chat, `Check VMs` selects attached providers. `Check Yandex Cloud and VK Cloud` selects just those two. When resuming a session, supply the scope again before `/rerun`.
- For [Linux checks](ssh.md), supply `--ssh-host`, `--ssh-user`, `--known-hosts` and `--identity`. Add `--service NAME.service` to offer the systemd check. Replay `--linux-snapshots DIR` instead of connecting. The model can select checks, never the host, key files, service name or command.
- Each question allows up to three approved batches, four model calls, five minutes including confirmation, and a requested maximum of 900 output tokens per call. The final answer shows summed reported usage. The last call after three batches, or after all available checks have run, offers no tools.
- Cancellation, failed collection, out-of-scope requests, repeated checks, parallel tool calls and invalid arguments stop the investigation. There are no automatic retries. Local results already printed remain visible.

See the [offline orchestration evaluation](evaluations.md#investigation-loop) for the scripted comparison and its limitations.

## Regional agent

Use [regional snapshots](regional.md#investigate-a-regional-release-from-chat) for a one-shot investigation without saved targets or live infrastructure.

An explicit [historical project event](manual.md#local-project-memory) can be compared locally. The model receives only the selected current evidence.
