# First-run setup

For standalone use, no project account is required. For PostgreSQL, invitations and SMTP follow [private setup](manual.md#private-linux-compose-installation).


[Knowledge base](README.md) · [Мастер настройки на русском](manual.ru.md#setup) · [Подключения](connections.ru.md)

Run `opendevops` or `opendevops chat` in a terminal. The first interactive `review`, `diagnose`, `ci`, `terraform`, `opentofu`, `ansible`, `gitops` or `check-api` also offers setup. Plans, checklists, help, version, CI jobs, `--github`, `--json`, `--fail-on-finding`, chat with arguments and redirected streams skip automatic setup.

1. [Review detected tools](tools.md). Choose a name and absolute executable path if needed. Press Enter to save explicit overrides in `tools.json`.
2. [Select missing clients](install-tools.md) by name or number. Review the commands. Only `yes` runs the package manager. Press Enter to skip.
3. [Choose connections](connections.md), for example `kubernetes,prometheus,loki,grafana`. Enter keeps a field or skips an optional check. Press Enter at the menu to finish. First launch after upgrading from v2.2 offers these steps once.

| Command | Effect |
|---|---|
| `opendevops setup` | Run the wizard again. |
| `opendevops setup --tools` | Show paths and missing clients without changing settings. |
| `opendevops setup --install` | Repeat only the package selection step. |
| `opendevops setup --connections` | Configure models, GitHub, Docker, Kubernetes, telemetry, SSH or cloud access. |
| `opendevops setup --forget NAME` | Remove a connection and its token without logging out of vendor CLIs. |
| `opendevops setup --tool NAME --path ABSOLUTE_PATH` | Use a specific executable for this tool. |
| `opendevops setup --tool NAME --reset` | Restore automatic discovery for this tool. |
| `opendevops setup --status` | Show saved settings and the OpenAI key source without displaying the key. |
| `opendevops setup --remove-key` | Delete only the OpenAI key from the OS credential store. |
| `opendevops setup --provider local --model ID [--url URL]` | Select a loopback model for chat, `check-api` and `--ask`. |
| `opendevops setup --provider openai` | Enable OpenAI for chat as well as reports. |
| `opendevops setup --provider offline` | Use local keywords and disable model requests. |

Bare terminal launches open [chat](chat.md) with saved live targets. With arguments use `chat --saved`, `plan --saved`, `team --saved` or `incident --saved`. Skip this flag for snapshots. An existing OpenAI key alone does not enable cloud chat.

## OpenAI

The wizard hides key input and uses `go-keyring` to save the key in Windows Credential Manager, macOS Keychain or Linux Secret Service. `OPENAI_API_KEY` takes priority over the saved key and still applies after `--remove-key`.

To replace a saved key, unset `OPENAI_API_KEY` in the current shell, run `opendevops setup --connections`, select `openai` and enter the new key at the hidden prompt. If the credential store is unavailable, skip this prompt and use the environment variable. There is no plaintext fallback.

Run `opendevops check-api` to verify access to model metadata. It sends no prompt, generates no tokens and **does not test credits** or permission to generate responses.

## Cloud authentication

Choose `aws`, `gcp`, `azure` or `yandex` for vendor-managed login. Select `selectel` or `vk` to use a named OpenStack profile. See [connection fields and checks](connections.md#connection-menu) and [VM inventory permissions](cloud.md#live-access-and-permissions). Never enter cloud keys in profile fields.

For `kubectl` and Helm, `KUBECONFIG`, `AWS_PROFILE` or `AWS_DEFAULT_PROFILE` and `CLOUDSDK_CORE_PROJECT` override the saved client defaults. For VM inventory, use complete scope pairs via flags or `--saved`.

OpenDevOps saves non-secret settings in `opendevops/config.json` under Go's `os.UserConfigDir()`:

| Platform | Configuration file |
|---|---|
| Windows | `%AppData%\opendevops\config.json` |
| macOS | `~/Library/Application Support/opendevops/config.json` |
| Linux | `$XDG_CONFIG_HOME/opendevops/config.json` or `~/.config/opendevops/config.json` |

## Headless and CI

Skip `setup`. For example, from a checkout, run `opendevops diagnose --file examples/rollout.log --json` without credentials. For `--ask` or `check-api`, inject `OPENAI_API_KEY` from your secret manager. For live cluster checks, configure the runner's Kubernetes context and provider credentials in advance and set the profile or project variables above as needed.
