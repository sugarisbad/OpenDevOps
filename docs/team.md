# Specialist teams and MCP

For password-based projects use the [3.1.0 operator guide](operations.md). OIDC and static tokens are separate modes. Do not send credentials to the public WASM site.


[Knowledge base](README.md) · [Команда специалистов на русском](how-to.ru.md#команда-специалистов-и-mcp) · [Подключение MCP](mcp.ru.md)

Use `team` for one read-only investigation spanning several systems. Use `mcp` to let a local client call selected snapshot checks. Neither command can publish fixes, change infrastructure or execute a model's instructions.

## Run a team

For a live investigation, `team --saved` can load [configured targets](connections.md). You still choose `--allow` explicitly. MCP cannot use saved connections.

From the repository root, preview a rollout and Linux disk check:

```sh
opendevops team --allow pods,events,releases,disk --budget 4 \
  --snapshots examples/rollout --namespace staging \
  --linux-snapshots examples/linux/incident "Check the rollout and disk"
```

Add `--run` **before** the quoted request. Review the two assignments and all four targets, then type `yes`. The rollout specialist reports `POD001`, `POD003` and `HELM001`; the Linux specialist reports `LNX002`. The data does not establish that the disk caused the rollout failure.

The same keyword matcher as `plan` accepts English and Russian. As with `plan`, review the preview for unintended matches. A request can select checks, never paths, resource names or arguments. The required `--allow` list limits the whole request: a single unapproved check stops the batch before confirmation. For example, a rollout selects `pods,events,releases`; allowing `pods` alone is insufficient.

| Specialist | Checks | Snapshot inputs for team or MCP |
|---|---|---|
| `rollout` | `pods`, `events`, `releases`, `argocd`, `flux`, `helmrelease` | `--snapshots DIR --namespace NS`; add `--name NAME` for [GitOps](infrastructure.md). Include `pods` with `events`. |
| `telemetry` | `prometheus`, `loki`, `grafana` | `--snapshots DIR --namespace NS --until RFC3339`; [window and limit](observability.md) apply. |
| `infrastructure` | `terraform`, `opentofu`, `ansible` | `--terraform FILE`, `--opentofu FILE`, `--ansible FILE`. Select both plans together for comparison. |
| `cloud` | `aws`, `gcp`, `azure`, `yandex`, `selectel`, `vk` | `--cloud-snapshots DIR` with [provider JSON files](cloud.md). |
| `linux` | `service`, `disk`, `pressure` | `--linux-snapshots DIR` with [Linux text snapshots](ssh.md). |
| `workspace` | `git`, `docker` | Team only, live working directory or Docker context. |

`team` also supports the [live scopes](support.md#provider-requirements) of `plan`. Use matching snapshot directories for all participating services when replaying. `--budget` is a shared count of checks, default 12, range 1–32. Each selected check runs once. Roles run concurrently within one process, each with a separate planner scope. The five-minute deadline includes confirmation and optional model calls. Ctrl+C cancels the shared context.

### Interpret the result

The local coordinator preserves both sides of conflicting evidence. `deployed_with_symptoms` counts pod evidence rows with warnings or container symptoms linked by the Helm instance label to a `deployed` release. Check readiness, recent exits and timestamps separately: a prior failure can coexist with a successful deployment. `correlated_pods` counts [OBS003](evaluations.md) matches between rollout, Prometheus and Loki within the same batch. A name match alone cannot establish identity or causation.

`--json` returns role assignments, per-role rule counts and coordination counts. Target details appear in the confirmation prompt on stderr. Use `plan` for the detailed local evidence. `--fail-on-finding` returns 1 for matching rules. Errors take precedence (exit 2); check `status` and each result's `failed` checks before interpreting partial counts. An empty set of rules does not establish health.

### Optional model explanations

```sh
opendevops team --allow pods,events,releases,disk --run \
  --snapshots examples/rollout --namespace staging \
  --linux-snapshots examples/linux/incident \
  --provider local --ask "What should I verify first in your area?" \
  "Check the rollout and disk"
```

By default the specialists use deterministic rules, even if a model is configured. For explanations, select `--provider local` with a [configured loopback model](chat.md) or explicitly use `--provider openai` with a key. Each selected specialist gets one independent request after successful collection, in role order (at most six calls). The model sees the **explicit `--ask` question**, the role, check names and its own aggregate rule counts with catalog titles. Keep the question free of secrets. No original investigation request, raw data, resource identifiers or other agents' replies are forwarded automatically. A failed call stops further requests. Advice is displayed separately and cannot change the findings.

## Connect an MCP client

Follow the [step-by-step MCP guide](mcp.md) ([на русском](mcp.ru.md)) for OpenCode, VS Code, Claude Desktop and Codex, including Windows paths, fresh snapshots and an offline connection test. The client starts `opendevops mcp --serve` in a separate process with its own stdin and stdout.

For clients using `mcpServers`, replace the three paths below with absolute paths on the host:

```json
{
  "mcpServers": {
    "opendevops": {
      "command": "/usr/local/bin/opendevops",
      "args": [
        "mcp", "--serve", "--allow", "pods,events,releases,disk,pressure",
        "--snapshots", "/path/to/OpenDevOps/examples/rollout",
        "--namespace", "staging",
        "--linux-snapshots", "/path/to/OpenDevOps/examples/linux/incident",
        "--budget", "6"
      ]
    }
  }
}
```

Starting the process with `--serve` authorizes these reads for the session. Use trusted, stable directories and regular local files up to 2 MiB each. Reads happen on demand; keep inputs fixed for consistent results. The client sees `inspect_rollout` and `inspect_linux` only. It can choose a nonempty array of unique allowed checks per call, never a path, query, account or endpoint. No other arguments are accepted.

For example, call `inspect_linux` with `{"checks":["disk"]}`. The single text item contains JSON:

```json
{"role":"linux","checks":["disk"],"rules":{"LNX002":1}}
```

MCP calls do not share observations or produce cross-role correlations. Invalid calls return protocol errors or a tool error. A failed collection returns no partial data. No provider, network listener, live tool, API key or model is needed by the server.

### Protocol and limits

- Newline-delimited JSON-RPC 2.0 over stdin/stdout, one object per line. Supports `initialize`, `notifications/initialized`, `ping`, `tools/list`, `tools/call` and `notifications/cancelled`. Protocol versions: `2025-11-25`, `2025-06-18`, `2025-03-26`, `2024-11-05`.
- Use distinct string or integer request IDs. One active call at a time; wait for its response before sending another. A cancelled call can be discarded without a reply.
- At most 16 KiB per message, 256 incoming messages, 16 admitted calls, 30 seconds per call and five minutes per server process. All roles draw from `--budget`; a two-check call costs two. Invalid or over-budget requests reserve nothing. Failed or cancelled reads retain their reservation.
- An oversized input or exceeded session limit stops the server. Restart explicitly to authorize a fresh session. The [official Python SDK integration](../scripts/test-mcp.py) exercises discovery, calls, refusals and budget exhaustion.
