# OpenDevOps troubleshooting

For a private installation check /healthz and /readyz separately. If the latter returns 503, verify PostgreSQL TLS, the exclusive broker lease, schema version and journal integrity. [Recovery procedure](operations.md#vault-and-recovery).


[Knowledge base](README.md) · [Решение проблем на русском](how-to.ru.md#решение-проблем)

Start with `opendevops version`, then run the [offline diagnostic](migration.md#verify-offline). If it finds `POD002`, the CLI can read stdin and run local rules. Check the failing command's input or provider next.

## Installation

| Symptom | Next step |
|---|---|
| `command not found`, “not recognized” or an old version | Run `type -a opendevops` (Bash/zsh) or `Get-Command opendevops -All` (PowerShell). Put the intended directory first on `PATH`, open a new shell and check `opendevops version` again. A user copy can shadow `/usr/bin/opendevops`. |
| `Exec format error` or `Bad CPU type in executable` | Compare `uname -m` with the [asset table](support.md). Use `darwin` on macOS, `linux` on Linux and the `.exe` on Windows. Use a native shell on Apple silicon. |
| `SHA-256 check failed`, missing checksum or HTTP 404 | Stop the install. Check the release tag and exact filename. Download both files again from the [same release](https://github.com/sugarisbad/OpenDevOps/releases). Use `SHA256SUMS-deb` for `.deb` files and `SHA256SUMS` for binaries. If verification still fails, keep the previous version and report the asset name and tag. |

## Setup and OpenAI

- **A package is unavailable:** check the [package matrix](install-tools.md#package-matrix) and your configured repositories. Run `opendevops setup --install` to retry only missing clients.
- **Saved address missing or authentication failed:** check `setup --status`, environment overrides and `--saved`. Run [`setup --connections`](connections.md) to correct one entry. Storage and successful login are separate. Restart chat after updating targets.

- **A client is missing or the wrong version runs:** check `opendevops setup --tools`. Set the full path with `opendevops setup --tool NAME --path ABSOLUTE_PATH`. An `unavailable` override blocks fallback until replaced or cleared with `opendevops setup --tool NAME --reset`. [Discovery and troubleshooting](tools.md)

- **No wizard or `setup requires an interactive terminal`:** run `opendevops setup` directly in a terminal with no pipes or redirects. CI, piped input and `--json` skip automatic setup. In CI, skip the wizard and use [environment overrides](setup.md#headless-and-ci).
- **`invalid OpenDevOps config.json`:** locate the [preferences file](setup.md#cloud-authentication), back it up and restore a valid copy. If none exists, move only `config.json` aside and rerun setup. Leave `changes.jsonl` in place.
- **`cannot read the saved OpenAI key` or `cannot save the key`:** unlock the current user's credential store. On Linux, check for a Secret Service session. Otherwise inject `OPENAI_API_KEY`. `opendevops setup --status` reports the source without reading the key. An environment key takes precedence even after `setup --remove-key`.
- **`OpenAI returned HTTP 401`, `403` or `429`:** check the key source, project and `OPENDEVOPS_MODEL` access for 401/403. For 429, check quota and rate limits before retrying. `opendevops check-api` tests metadata access only. If `--ask` fails, rerun without it to use the local report.

## Reports and CI

| Symptom | Next step |
|---|---|
| Findings but exit `0`, or exit `1` | Findings fail a job only with `--fail-on-finding`. Exit `1` means the gate matched. Inspect the rule IDs before changing the gate. |
| Exit `2` with JSON, or a JSON parse error | Inspect stderr separately. Keep prompts and errors out of the parser; avoid `2>&1`. A failed check or API call can leave a partial report. See [exit codes and JSON](compatibility.md). |
| `input exceeds 2 MiB` or `incomplete diff hunk` | Narrow the log window or generate a complete, smaller patch, e.g. `git diff HEAD -- deploy/ \| opendevops review --file -`. Avoid truncating a hunk or JSON document. |
| `expected a unified Git diff` or no review findings | Use `diagnose` for logs. Review checks added lines in supported files. Run `git status --short` for untracked files and check `git merge-base origin/main HEAD` before using `--base origin/main`. Fetch missing history in shallow CI checkouts. |
| `jobs do not match total_count` or invalid plan JSON | Collect [all jobs](automation.md#find-failed-jobs) for the run. For infrastructure plans, export `terraform show -json` or `tofu show -json` with `format_version` 1.x and `resource_changes`. See [input formats](infrastructure.md). |

## Live checks and plans

1. **`executable file not found` or `context deadline exceeded`:** run the [required tool](support.md#provider-requirements) as the same user in the same shell. Try `docker ps --all`, `kubectl get pods -n staging` or `helm list --failed --pending -n staging` as appropriate. Resolve daemon access, authentication or connectivity first. Each collection call has 30 seconds.
2. **`Forbidden`, missing resources or the wrong cluster:** check `setup --status` for the effective kubeconfig and inspect that file's current context for `diagnose`. For plans, verify `--saved` or specify `--context` and `--namespace`. Run `kubectl --context lab auth can-i list pods -n staging` with the same kubeconfig and repeat for `events`. For GitOps use the [controller object's namespace](infrastructure.md#inspect-a-gitops-resource). Renew expired AWS SSO with `aws sso login --profile NAME` or check the active account with `gcloud auth list`.
3. **`cancelled before collection` or `report is incomplete`:** put flags before one quoted request. Review the [plan](planning.md), then type `yes` and press Enter for `--run`. Use filenames for inputs; stdin is for confirmation. Check `steps` for `failed` or `skipped` entries. A rollout requests both Kubernetes and Helm; ask for pods alone if that's all you need.

## Deployment scaling

For `engine_failed`, check `kubectl version --client -o json` and either `terraform version -json` or `ansible-playbook --version`. Use trusted installations on absolute `PATH` entries. Install Ansible in a dedicated virtual environment on Linux or macOS; user-site Python packages and inherited Ansible configuration are disabled. Verify that private temporary storage is writable. A failed engine run never falls back to direct scaling.

For `stale` or `expired`, read the current desired count, check for autoscalers or reconcilers and review a fresh plan. Approval IDs expire after five minutes and cannot be reused.

For `write_uncertain`, `rollback_skipped`, `rollback_uncertain` or an interrupted write, **inspect before retrying**. Substitute your exact target:

```sh
kubectl --context lab --namespace staging get deployments.apps checkout --subresource=scale -o json
```

Compare the UID, resource version and `spec.replicas` with the reviewed operation. Check `changes.jsonl` beside `config.json` for the plan ID. If the audit log failed, check directory permissions and free space. `rolled_back` still exits `2`; `verified` confirms desired count only. Follow the [recovery procedure](changes.md#3-verify-or-recover) before any further change.

Still stuck? Include the version, OS, CPU, exit code and a synthetic reproducer in a [bug report](https://github.com/sugarisbad/OpenDevOps/issues/new). Remove credentials, private paths and resource names. Report security issues [privately](../SECURITY.md).
