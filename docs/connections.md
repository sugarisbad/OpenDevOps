# Connect your infrastructure

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [Русский](connections.ru.md) · [Install clients](install-tools.md) · [CLI reference](manual.md#setup)

Use `opendevops setup --connections` in a terminal to change access without repeating discovery. The same menu appears after the optional package installation on first launch. Every integration is optional. For an offline trial, press Enter and [replay the example](../README.md).

## Example: Kubernetes and Grafana

1. Prepare a trusted kubeconfig, a context such as `lab` and a read-only Grafana service account token. Check that `opendevops setup --tools` finds `kubectl`. Grafana itself needs no local CLI.
2. Run `opendevops setup --connections`. Type `kubernetes,grafana`. Enter an absolute kubeconfig filename or leave the field blank for the client default, then the context and namespace, for example `lab` and `staging`. Check the optional permission probe before answering `y`.
3. Enter the Grafana **origin**, for example `https://grafana.example.org:3000`. Paste the token only at the hidden prompt or press Enter for anonymous access. The optional test reads one minute of annotations in `staging`. If you skip it, saving the URL does not contact Grafana.
4. Enter `status` to review the saved settings and press Enter at the menu to finish. Preview the actual targets before collecting:

```sh
opendevops setup --status
opendevops plan --saved "Check Kubernetes and Grafana"
opendevops plan --saved --run "Check Kubernetes and Grafana"
```

Check the context, namespace, origin and time window. Type `yes` to collect. A successful response with no matching annotations is possible. Add `rollout` to include Helm; add `prometheus,loki` in setup for [metrics and log correlation](observability.md).

## Connection menu

Type one name or a comma-separated list. `help` repeats the menu. Enter retains a field; `-` clears an optional **visible** field. Each valid selection is saved before its optional access check. A failed check leaves the settings available for correction. After a validation error, reselect the failed entry and any remaining names.

| Name | What to provide | Optional action after saving |
|---|---|---|
| `offline` | No provider details | Disable model calls. Live data sources still use the network. |
| `local` | Loopback API root such as `http://127.0.0.1:11434/v1` and exact model ID from `opendevops models` | List models and check the ID. No key or cloud fallback. |
| `openai` | Optional model ID and hidden API key. Opt into cloud chat explicitly. | Read model metadata; no generation or billing check. |
| `github` | GitHub.com token for [draft PRs](fixes.md), scoped to the intended repository with contents and pull requests write access | Read the viewer ID via GraphQL. This does not test repository permissions. |
| `docker` | Existing engine context from `docker context ls` | `docker info` for that context. Registry login is not needed to list containers. |
| `kubernetes` | Optional kubeconfig file, context and namespace | `kubectl auth can-i get pods`. Listing pods, events, releases, GitOps resources and patching scale have separate permissions. |
| `prometheus` | Origin and optional bearer token | Read `up` samples via `/api/v1/query_range`. |
| `loki` | Origin and optional bearer token | Query error-pattern lines via `/loki/api/v1/query_range`. |
| `grafana` | Origin and optional bearer token | Read `/api/annotations` tagged `namespace:NAME`. |
| `ssh` | Host, non-root user, port, absolute paths to verified `known_hosts` and identity, optional `NAME.service` | Read root disk usage with [OpenSSH](ssh.md). Load encrypted keys in your agent first. |
| `aws` | Profile and region, e.g. `inventory`, `us-east-1` | Type `configure` for `aws configure sso --profile NAME`, `login` for `aws sso login --profile NAME`, or Enter to skip. |
| `gcp` | Project ID and zone, e.g. `sample-project`, `us-central1-a` | `gcloud auth login --project=ID` |
| `azure` | Subscription UUID and resource group | `az login --output none`. The VM query selects the subscription. |
| `yandex` | Profile and 20-character folder ID | `yc init --profile NAME` |
| `selectel`, `vk` | Distinct project profiles from `clouds.yaml` and the corresponding pool or region | Authenticate via OpenStackClient and read VM statuses with `openstack server list`. |

Sign in through the vendor CLI or browser. A login can change the active account. Never paste cloud credentials into profile fields. For Selectel and VK Cloud, prepare the [project profiles and protected credentials](cloud.md#selectel-and-vk-cloud) first. Use the [minimum read permissions](cloud.md#live-access-and-permissions). AWS and GCP allow a blank region or zone for cluster authentication alone; VM inventory needs both fields.

Telemetry accepts HTTPS origins without a user, path, query or fragment. HTTP is allowed only on `127.0.0.1` and `[::1]`. Tests request the last minute with limit 1, using the saved cluster namespace or `default`. Supply `--namespace` for a different namespace. Check the [gateway requirements](observability.md#connection-and-access) for tenant headers or path prefixes.

## What is reused

- Bare interactive `opendevops` and `opendevops chat` attach saved targets. Use `chat --saved=false` to omit them. For requests or flags, add `--saved` to `chat`, `plan`, `team` or `incident`. A plan only selects requested checks. `incident` uses cluster and telemetry settings only. Review each plan; credentials do not approve operations.
- `--docker-context`, telemetry URLs and `--namespace` override the corresponding defaults. An explicit `--context` needs its own namespace to avoid inheriting one from another cluster. For SSH, changing any connection flag replaces the whole host group; `--service` alone can override the unit. Changing a cloud field requires both flags for that provider.
- `--saved` cannot be combined with any snapshot directory. [MCP](mcp.md) uses snapshots only. Local Git, saved CI jobs and Terraform, OpenTofu and Ansible reports do not need service sign-in. Argo CD, Flux, Helm and scale engines use Kubernetes credentials. `change scale` still needs its own explicit target and approval.
- The saved **kubeconfig file** and AWS/GCP authentication defaults apply to all `kubectl` and Helm invocations, including direct commands. `KUBECONFIG`, `AWS_PROFILE` / `AWS_DEFAULT_PROFILE` and `CLOUDSDK_CORE_PROJECT` take precedence. Check the active context before using `diagnose --source kubernetes` or `helm`. For a named context use `plan` instead.

```sh
opendevops chat --saved --provider offline
opendevops plan --saved --namespace staging "Check Loki"
opendevops plan --saved "Check AWS and Azure"
opendevops plan --saved "Check Linux disk"
opendevops setup --forget grafana
```

## Credentials and removal

`setup --status` shows settings and credential sources without testing them. [config.json](setup.md#cloud-authentication) contains identifiers, paths, origins and storage markers. Protect it like your infrastructure inventory. Hidden inputs use Windows Credential Manager, macOS Keychain or Linux Secret Service. If unavailable, unlock it or supply environment variables from a secret manager.

| Service | Environment override |
|---|---|
| OpenAI | `OPENAI_API_KEY`, `OPENDEVOPS_MODEL` |
| GitHub.com | `GH_TOKEN` |
| Prometheus | `OPENDEVOPS_PROMETHEUS_TOKEN` |
| Loki | `OPENDEVOPS_LOKI_TOKEN` |
| Grafana | `OPENDEVOPS_GRAFANA_TOKEN` |

Stored tokens match the service and exact origin, ignoring a trailing slash. They work with a matching explicit URL too. An environment token takes precedence and follows that service's selected URL, including an override. Check the destination. Unset the variable to replace a stored token. Changing the origin requires a new token. For model overrides see [chat settings](chat.md).

`setup --forget NAME` removes that connection and its stored token. For OpenAI, `setup --remove-key` removes just the key. Neither command revokes remote tokens, ends vendor sessions, deletes key files or unsets variables. Restart existing chat sessions to reload targets.
