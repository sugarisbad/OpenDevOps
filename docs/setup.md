# First-run setup

Run `opendevops` in a terminal to start the wizard. It also opens on your first interactive `review`, `diagnose`, `terraform` or `check-api` command. Plan previews, help, version, CI jobs, `--json` and pipes skip automatic setup.

Local checks need no API key. Press **Enter** to skip an optional prompt or keep its current value. Enter `-` at a cloud prompt to clear that saved default.

| Command | Effect |
|---|---|
| `opendevops setup` | Run the wizard again. |
| `opendevops setup --status` | Show saved settings and the OpenAI key source without displaying the key. |
| `opendevops setup --remove-key` | Delete only the OpenAI key from the OS credential store. |

## OpenAI

The wizard hides key input and uses `go-keyring` to save the key in Windows Credential Manager, macOS Keychain or Linux Secret Service. `OPENAI_API_KEY` takes priority over the saved key and still applies after `--remove-key`.

Run `opendevops check-api` to verify access to model metadata. It sends no prompt, generates no tokens and **does not test credits** or permission to generate responses.

## Cloud authentication

Optionally enter an AWS profile name or Google Cloud project ID. Never enter cloud keys. Setup uses your existing provider credentials unless you request a login. If requested, it runs the corresponding provider CLI, which handles authentication:

- AWS: `aws configure sso --profile NAME`
- Google Cloud: `gcloud auth login --project=ID`

Saved defaults apply only to authentication plugins used by `kubectl` and Helm. `AWS_PROFILE` or `AWS_DEFAULT_PROFILE` overrides the saved AWS profile; `CLOUDSDK_CORE_PROJECT` overrides the saved Google Cloud project. OpenDevOps adds no cloud management commands.

OpenDevOps saves non-secret settings in `opendevops/config.json` under Go's `os.UserConfigDir()`:

| Platform | Configuration file |
|---|---|
| Windows | `%AppData%\opendevops\config.json` |
| macOS | `~/Library/Application Support/opendevops/config.json` |
| Linux | `$XDG_CONFIG_HOME/opendevops/config.json` or `~/.config/opendevops/config.json` |

## Headless and CI

Skip `setup`. For example, from a checkout, run `opendevops diagnose --file examples/rollout.log --json` without credentials. For `--ask` or `check-api`, inject `OPENAI_API_KEY` from your secret manager. For live cluster checks, configure the runner's Kubernetes context and provider credentials in advance and set the profile or project variables above as needed.
