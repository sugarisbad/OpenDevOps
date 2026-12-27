# Connect OpenDevOps to an MCP client

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [Русский](mcp.ru.md) · [Specialist teams](team.md) · [CLI reference](manual.md#mcp)

Use your own assistant to check snapshots of a rollout and a Linux host. The example uses **two tools, five permitted checks and a budget of six**. It works with the sample files on Windows, macOS or Linux, without cluster access.

Choose a client: [OpenCode V2](#opencode-v2) · [VS Code](#vs-code-with-github-copilot) · [Claude Desktop](#claude-desktop) · [Codex](#codex-cli-or-ide-extension) · [Your own client](#6-verify-offline-or-build-your-own-client)

**Model Context Protocol (MCP)** lets an application discover tools, see their arguments and call them. Your application is the client. It starts `opendevops mcp --serve` as a **separate process** and exchanges JSON over the process's standard input and output (stdio). There is no port, URL or daemon to start first. Asking OpenDevOps chat about MCP shows instructions; chat cannot host this connection.

OpenDevOps v3.1.0 reads **local snapshots only** and returns rule counts. It needs no model, API key, SSH connection or provider CLI for replay. Your client may send your prompt and tool results to its own model. Other tools it has, such as a shell, have separate permissions. Disable them in the client if you want to restrict the investigation to MCP.

## 1. Prepare the executable and sample files

Use the [installed CLI](../README.md) and a checkout or unpacked source archive of the same version. From the repository root, check the following paths. If you have only source, first build with Go 1.26+ using `go build -o ./opendevops ./cmd/opendevops` (Windows: `go build -o .\opendevops.exe ./cmd/opendevops`), then use that file instead of the installed command.

**macOS / Linux**

```sh
command -v opendevops
opendevops version
opendevops mcp --help
pwd -P
ls examples/rollout examples/linux/incident
```

**Windows PowerShell**

```powershell
(Get-Command opendevops.exe).Source
opendevops.exe version
opendevops.exe mcp --help
Resolve-Path .\examples\rollout, .\examples\linux\incident
```

Expect `opendevops 3.1.0`, help mentioning `--serve` and `--allow`, and these inputs:

| Directory | Files used in the example |
|---|---|
| [examples/rollout](../examples/rollout) | `pods.json`, `events.json`, `releases.json` for `staging` |
| [examples/linux/incident](../examples/linux/incident) | `disk.txt`, `pressure.txt` |

Replace **all three paths** in your chosen example. Use absolute paths on the machine where the client launches processes, including inside WSL, a remote workspace or a container. A GUI may have a different `PATH` and working directory from your terminal.

- Unix examples use `/usr/local/bin/opendevops` and `/home/alex/OpenDevOps`. On macOS your checkout might be `/Users/alex/OpenDevOps`.
- Windows JSON uses `"C:\\Tools\\opendevops.exe"` and `"C:\\Work\\OpenDevOps\\examples\\rollout"`. In PowerShell and single-quoted TOML use single backslashes: `'C:\Tools\opendevops.exe'`. In PowerShell, invoke a quoted executable with `& 'C:\Program Files\OpenDevOps\opendevops.exe' version`.
- Keep each argument in its own array element, even a path containing spaces. Don't embed shell quotes in a path or rely on expansion of `~` or `$HOME`.

## 2. Configure one client

Merge the `opendevops` entry into your existing settings. **Starting the process authorizes the listed reads** without further OpenDevOps prompts. The client may still ask for approval. Each process lasts at most five minutes, so try step 3 as soon as it connects.

### OpenCode V2

1. Open the project's `opencode.jsonc` or, for all projects, `~/.config/opencode/opencode.jsonc`. Use `mcp.servers` and one `command` array containing the executable and every argument.
2. Save this entry. `protocol: "legacy"` selects the classic MCP handshake supported by OpenDevOps. `codemode: false` makes the tools appear directly.

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "opendevops": {
        "type": "local",
        "protocol": "legacy",
        "codemode": false,
        "command": [
          "/usr/local/bin/opendevops", "mcp", "--serve",
          "--allow", "pods,events,releases,disk,pressure",
          "--snapshots", "/home/alex/OpenDevOps/examples/rollout",
          "--namespace", "staging",
          "--linux-snapshots", "/home/alex/OpenDevOps/examples/linux/incident",
          "--budget", "6"
        ]
      }
    }
  }
}
```

3. OpenCode reloads on save. Run `opencode mcp list` from the project or open `/mcps` and check for `opendevops` → `connected`. The direct names are `opendevops_inspect_linux` and `opendevops_inspect_rollout`. With the default Code Mode, look for `tools.opendevops.inspect_linux` and `tools.opendevops.inspect_rollout`.

[OpenCode configuration](https://opencode.ai/docs/config) · [MCP servers and protocol selection](https://opencode.ai/docs/mcp-servers)

### VS Code with GitHub Copilot

1. Select the **Copilot** harness in chat. Open **Chat: Open Customizations → MCP Servers** to manage servers for that session.
2. For personal use, edit `~/.copilot/mcp-config.json` (`$COPILOT_HOME/mcp-config.json` if set). For a single workspace use `.mcp.json` at its root. Both use `mcpServers`.

```json
{
  "mcpServers": {
    "opendevops": {
      "type": "stdio",
      "command": "/usr/local/bin/opendevops",
      "args": [
        "mcp", "--serve", "--allow", "pods,events,releases,disk,pressure",
        "--snapshots", "/home/alex/OpenDevOps/examples/rollout",
        "--namespace", "staging",
        "--linux-snapshots", "/home/alex/OpenDevOps/examples/linux/incident",
        "--budget", "6"
      ],
      "tools": ["inspect_rollout", "inspect_linux"]
    }
  }
}
```

3. Start a new Copilot session, review any trust prompt, then use **MCP: List Servers** and check the tools available in that session. If you later enable another role, update `tools` too.

Maintaining an older **Local** harness configuration in `.vscode/mcp.json`? Use `servers` instead of `mcpServers`, keep `type`, `command` and `args`, and omit `tools`. Avoid registering the same server twice. [VS Code configuration reference](https://code.visualstudio.com/docs/agents/reference/mcp-configuration)

### Claude Desktop

1. In the desktop app menu open **Settings → Developer → Edit Config**. This opens `claude_desktop_config.json` in `%APPDATA%\Claude` on Windows, `~/Library/Application Support/Claude` on macOS or `~/.config/Claude` on Linux.
2. Add the entry below. This example uses Windows paths; on Unix substitute the three paths from step 1.

```json
{
  "mcpServers": {
    "opendevops": {
      "command": "C:\\Tools\\opendevops.exe",
      "args": [
        "mcp", "--serve", "--allow", "pods,events,releases,disk,pressure",
        "--snapshots", "C:\\Work\\OpenDevOps\\examples\\rollout",
        "--namespace", "staging",
        "--linux-snapshots", "C:\\Work\\OpenDevOps\\examples\\linux\\incident",
        "--budget", "6"
      ]
    }
  }
}
```

3. Fully quit and reopen Claude Desktop. In a conversation open **Connectors → Manage connectors → opendevops** and inspect the two tools. [Official local server walkthrough](https://modelcontextprotocol.io/docs/develop/connect-local-servers)

### Codex CLI or IDE extension

1. Edit `~/.codex/config.toml` on the Codex host, or `.codex/config.toml` in a trusted project.
2. Add one TOML table. On Windows, use literal strings such as `command = 'C:\Tools\opendevops.exe'` and `'C:\Work\OpenDevOps\examples\rollout'` in `args`.

```toml
[mcp_servers.opendevops]
command = "/usr/local/bin/opendevops"
args = [
  "mcp", "--serve", "--allow", "pods,events,releases,disk,pressure",
  "--snapshots", "/home/alex/OpenDevOps/examples/rollout",
  "--namespace", "staging",
  "--linux-snapshots", "/home/alex/OpenDevOps/examples/linux/incident",
  "--budget", "6"
]
```

3. Start a new Codex session and check `/mcp`. A cached tool list can appear before the process starts; verify a real call below. [Codex MCP configuration](https://developers.openai.com/codex/extend/mcp)

## 3. Make the first calls

Look for exactly **`inspect_linux` and `inspect_rollout`** on this server. A client may prefix their names. Send the prompts **one at a time** and check the tool invocation, not just the prose answer.

> Use only OpenDevOps MCP. Call `inspect_linux` once with `{"checks":["disk"]}`. Show the returned JSON. Do not run shell commands.

The tool returns one text item containing JSON:

```json
{"role":"linux","checks":["disk"],"rules":{"LNX002":1}}
```

`LNX002` means usage on the filesystem containing `/` reached at least 90%. The `1` counts findings, not a percentage. Five checks remain.

> Call `inspect_rollout` once with `{"checks":["pods","events","releases"]}`. List the counts and tell me what I should verify before blaming the rollout.

```json
{"role":"rollout","checks":["pods","events","releases"],"rules":{"HELM001":1,"POD001":1,"POD003":1}}
```

> Now call `inspect_linux` once with `{"checks":["disk","pressure"]}`. Compare the signals with the previous results. What can we conclude about cause?

```json
{"role":"linux","checks":["disk","pressure"],"rules":{"LNX002":1,"LNX003":1}}
```

The examples show a failed Helm release, container restarts or a crash loop, an out-of-memory exit and Linux disk and pressure warnings. They do not establish that the pod was on that host or that one issue caused another. See the [rule catalog](evaluations.md). Empty `rules` means no matches in the selected data, not proof of health.

**Budget:** `1 + 3 + 2 = 6`. Repeating `disk` costs another check. The next check fails even if the server still answers `ping`. Reconnect to start a new process with a fresh budget.

## 4. Choose what the client can inspect

At startup supply `--serve`, one `--allow` list of unique check names separated by commas without spaces, and inputs for every permitted check. Only roles with an allowed check appear. Within one tool call, `checks` is the **only** argument: a nonempty array of distinct allowed names for that role. The client cannot choose paths, namespaces, queries, accounts or endpoints.

| Tool | Possible checks | Startup inputs |
|---|---|---|
| `inspect_rollout` | `pods`, `events`, `releases`, `argocd`, `flux`, `helmrelease` | `--snapshots DIR --namespace NS` (default `default`); add `--name NAME` for [GitOps](infrastructure.md). Include `pods` with `events` both in `--allow` and in the call. |
| `inspect_telemetry` | `prometheus`, `loki`, `grafana` | `--snapshots DIR --namespace NS --until RFC3339`. For [the sample](observability.md) use `staging` and `2026-01-15T12:15:00Z`. `--window` defaults to `15m` (1–60 whole minutes), `--limit` to 50 per source (1–100). |
| `inspect_infrastructure` | `terraform`, `opentofu`, `ansible` | Corresponding [JSON files](infrastructure.md): `--terraform FILE`, `--opentofu FILE`, `--ansible FILE`. Request both plans together to compare. |
| `inspect_cloud` | `aws`, `gcp`, `azure`, `yandex`, `selectel`, `vk` | `--cloud-snapshots DIR` with [provider inventories](cloud.md), e.g. `aws.json`. |
| `inspect_linux` | `service`, `disk`, `pressure` | `--linux-snapshots DIR` with [command output](ssh.md#interpret-results), e.g. `disk.txt`. |

Directory inputs use `<check>.json` or, for Linux, `<check>.txt`. There are no live reads, Git or Docker workspace checks, shell commands, fixes, deployments, MCP resources or prompts. Results omit raw inputs and resource identifiers. Calls share no observations or cross-role correlations. Use [team](team.md) for a coordinated investigation or [plan](planning.md) for detailed local evidence.

- `--budget` is shared across tools in one process (default 12, range 1–32). Invalid or over-budget calls reserve nothing. Admitted checks cost their full count even if reading fails or is cancelled. Failures return no partial results.
- One active call at a time, at most 16 admitted calls, 30 seconds per call, five minutes per process, 256 incoming messages and 16 KiB per message. These are process limits; a client can start another process. Remove or disable the entry and disconnect when done.

## 5. Capture fresh snapshots

Capture data yourself **outside MCP**. A snapshot here is a file of source output, not a saved [chat session](sessions.md). Work in a private directory outside the repository and synced folders. Exports can contain workload settings, secrets, log text or identifiers. Use only the checks you need. Keep each file regular, local, at most 2 MiB and unchanged for the session; reads happen on demand.

**Linux disk only.** On the Linux host, run this in Bash with GNU `df`. It prints the new directory on success:

```bash
(
  set -e
  umask 077
  snap=$(mktemp -d)
  LC_ALL=C /usr/bin/df -Pk / > "$snap/disk.txt"
  printf '%s\n' "$snap"
)
```

If needed, transfer only `disk.txt` securely to a private directory on the client host. Replace the previous arguments after the executable with `mcp --serve --allow disk --linux-snapshots /absolute/private/directory --budget 1`, still one string per argument. Reconnect and request `disk`. Only `inspect_linux` should appear. The result now depends on your capture.

**Kubernetes and Helm.** With authorized read access, replace `lab` and `staging` with the intended context and namespace. These export commands contact the cluster. Run in Bash:

```bash
(
  set -e
  umask 077
  snap=$(mktemp -d)
  kubectl --context lab -n staging get pods -o json > "$snap/pods.json"
  kubectl --context lab -n staging get events --field-selector=involvedObject.kind=Pod,type=Warning -o json > "$snap/events.json"
  helm list --kube-context lab -n staging --deployed --failed --pending -o json > "$snap/releases.json"
  printf '%s\n' "$snap"
)
```

Use only a complete successful export. Check the sizes, namespace and capture time locally. For just this rollout, use `--allow pods,events,releases --snapshots /absolute/new/directory --namespace staging --budget 3` after `mcp --serve`. Drop the Linux arguments and adjust any client tool filter. Reconnect, repeat the rollout prompt, then disconnect and remove private copies when no longer needed. For a later capture, create a new directory rather than replacing files under a running server.

## 6. Verify offline or build your own client

This test bypasses the assistant. From the repository root use the executable from step 1:

```sh
opendevops mcp --serve --allow pods,events,releases,disk,pressure --snapshots examples/rollout --namespace staging --linux-snapshots examples/linux/incident --budget 6
```

A silent terminal is expected. Send each line below to stdin as **one UTF-8 JSON-RPC 2.0 object**, pressing Enter after each. Wait for the response to ID 1 before the notification. The notification has no reply. Wait for ID 2 before calling the tool.

```jsonl
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"check","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"inspect_linux","arguments":{"checks":["disk"]}}}
```

Expect `serverInfo.name` = `opendevops`, `capabilities.tools`, the two schemas in `result.tools`, then `result.isError: false`. Parse `result.content[0].text` as JSON to get the first result from step 3. Close stdin to finish (Ctrl+D on Unix; Ctrl+Z then Enter on Windows).

For your own client, launch the executable with piped stdin/stdout, drain stderr separately and use unique string or integer request IDs. Supported revisions: `2025-11-25`, `2025-06-18`, `2025-03-26`, `2024-11-05`. `ping` and `notifications/cancelled` are also supported; a cancelled call may not receive a reply. See the [official Python SDK integration example](../scripts/test-mcp.py). With Python 3.11+ and the [CI SDK dependency](../.github/workflows/mcp-integration.yml) already installed, run `python scripts/test-mcp.py /absolute/path/to/opendevops` to test discovery, results, denials and budget exhaustion offline.

## Troubleshooting

| Symptom | What to check |
|---|---|
| Server missing or `ENOENT` | Check the selected client's configuration file, nesting and execution host. Run the exact executable with `mcp --help` there. Check path escaping, permissions and `.exe` on Windows. |
| Immediate exit or no handshake | Check the client's server logs (stderr). Require `--serve`, one `--allow`, and matching snapshot flags. Use stdio, keep stdout free of banners and use the classic `initialize` handshake. |
| Connected but a tool is missing | Check `--allow`, client filters, permissions and cached tools. Discovery checks the scope; it does not read the files. Reconnect after changing the command. |
| `Invalid parameters` or `Tool call in progress` | Use only `checks` with unique names from that tool's schema. Wait for the previous call to finish. |
| `Tool call failed` | Check remaining budget, the 16-call cap, `pods` with `events`, filenames, formats, sizes and permissions. Replay the same files locally with `plan --run` to inspect errors. Missing files never trigger a live fallback. |
| `MCP session stopped` or disconnect | Check the five-minute lifetime, message count and line size. Start a new server process from the client after reviewing its arguments. |
