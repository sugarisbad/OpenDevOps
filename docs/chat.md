# Terminal chat and local models

Run `opendevops` in a terminal to start chat after optional first-run setup. `opendevops chat` goes straight to the prompt. With no arguments, CI and redirected streams still get help. For a single turn, quote the request as one argument:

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

1. Simple requests such as `Check Docker` use local matching. In model mode, other messages go to the provider **before** the plan appears. The model returns an array of built-in check names. Unknown names, arguments and malformed responses cannot run. An empty selection asks for advice only.
2. Provide scope with `--context`, `--namespace` (default `default`), `--snapshots`, `--name`, `--terraform`, `--opentofu` and `--ansible`. Missing required targets are requested separately. Paths, names and flags never come from the model or the prose. Check the preview and type `yes` to proceed.
3. After successful collection, the CLI prints local evidence and asks the model to explain the question using counts by rule ID and issue title. A normal turn can make two generation calls. Usage printed with an answer is for that answer only. Failed checks still print the local report.
4. `/ask QUESTION` skips selection and uses the latest successful counts. `/clear` forgets them. The CLI keeps no transcript, and a new collection clears old counts even if it fails.

Keep secrets and identifiers out of messages; typed questions are sent verbatim. Tool output, paths, scope inputs and raw evidence stay outside the generated summary. Advice is displayed as text, never executed. For infrastructure writes use the separate [change command](changes.md). For deterministic automation and JSON use [plan](planning.md).
