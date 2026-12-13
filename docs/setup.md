# First-run setup

Run `opendevops` in a terminal to start the wizard. It also opens on your first interactive `review`, `diagnose`, `ci`, `terraform`, `opentofu`, `ansible`, `gitops` or `check-api` command. Plans, checklists, help, version, CI jobs, `--github`, `--json`, `--fail-on-finding` and pipes skip automatic setup.

Local checks need no API key. Press **Enter** to skip an optional prompt or keep its current value. Enter `-` at a cloud prompt to clear that saved default.

The first step checks [local CLI tools](tools.md) without running them. Enter a tool name and absolute executable path, or press Enter to continue. Only explicit overrides are saved in `tools.json` next to `config.json`. Existing installations get this step once without repeating completed provider setup.

| Command | Effect |
|---|---|
| `opendevops setup` | Run the wizard again. |
| `opendevops setup --tools` | Show paths and missing clients without changing settings. |
| `opendevops setup --tool NAME --path ABSOLUTE_PATH` | Use a specific executable for this tool. |
| `opendevops setup --tool NAME --reset` | Restore automatic discovery for this tool. |
| `opendevops setup --status` | Show saved settings and the OpenAI key source without displaying the key. |
| `opendevops setup --remove-key` | Delete only the OpenAI key from the OS credential store. |
| `opendevops setup --provider local --model ID [--url URL]` | Select a loopback model for chat, `check-api` and `--ask`. |
| `opendevops setup --provider openai` | Enable OpenAI for chat as well as reports. |
| `opendevops setup --provider offline` | Use local keywords and disable model requests. |

After setup, a bare terminal launch opens [chat](chat.md). `opendevops chat` without arguments offers only the first tool check. Chat with flags or a request skips the wizard. An existing OpenAI key alone does not enable cloud chat.

## OpenAI

The wizard hides key input and uses `go-keyring` to save the key in Windows Credential Manager, macOS Keychain or Linux Secret Service. `OPENAI_API_KEY` takes priority over the saved key and still applies after `--remove-key`.

To replace a saved key, unset `OPENAI_API_KEY` in the current shell, run `opendevops setup` and enter the new key at the hidden prompt. If the credential store is unavailable, skip this prompt and use the environment variable. There is no plaintext fallback.

Run `opendevops check-api` to verify access to model metadata. It sends no prompt, generates no tokens and **does not test credits** or permission to generate responses.

## Cloud authentication

Optionally enter an AWS profile name or Google Cloud project ID. Never enter cloud keys. Setup uses your existing provider credentials unless you request a login. If requested, it runs the corresponding provider CLI, which handles authentication:

- AWS: `aws configure sso --profile NAME`
- Google Cloud: `gcloud auth login --project=ID`

AWS SSO setup can create or update an AWS CLI profile. If your profile already exists, decline configuration. To renew an expired SSO session, run `aws sso login --profile NAME`. For other AWS credential types, configure the profile in the AWS CLI first and select its name here. Google Cloud sign-in opens the provider's normal login flow and may change your active gcloud account.

Saved defaults apply only to authentication plugins used by `kubectl` and Helm. `AWS_PROFILE` or `AWS_DEFAULT_PROFILE` overrides the saved AWS profile; `CLOUDSDK_CORE_PROJECT` overrides the saved Google Cloud project. [VM inventory](cloud.md) requires its own explicit scope flags, including for AWS and Google Cloud.

OpenDevOps saves non-secret settings in `opendevops/config.json` under Go's `os.UserConfigDir()`:

| Platform | Configuration file |
|---|---|
| Windows | `%AppData%\opendevops\config.json` |
| macOS | `~/Library/Application Support/opendevops/config.json` |
| Linux | `$XDG_CONFIG_HOME/opendevops/config.json` or `~/.config/opendevops/config.json` |

## Headless and CI

Skip `setup`. For example, from a checkout, run `opendevops diagnose --file examples/rollout.log --json` without credentials. For `--ask` or `check-api`, inject `OPENAI_API_KEY` from your secret manager. For live cluster checks, configure the runner's Kubernetes context and provider credentials in advance and set the profile or project variables above as needed.
