# 3.1.0 self-hosted preview

Keep v3.0.0 binaries and original state offline. Stop writers and back up the audit journal, memory, configuration and encryption keys separately. Use a new dedicated database for migrations 001–005. The 3.0.0 CLI did not have this platform database. Verify a clean restore before enabling logins. Legacy memory requires a scoped authenticated import. Roll back by stopping 3.1.0 and restoring matching binaries and pre-upgrade files. No automatic database downgrade is provided.

## 3.0.0 migration

The Go module moves to `github.com/sugarisbad/OpenDevOps/v3`. Existing pinned /v2 installs stay on v2. The repository exposes commands and internal packages only. Do not import internal packages. Build from a verified v3.0.0 checkout with Go 1.26+ using `go build -trimpath -o ./opendevops ./cmd/opendevops`. Alternatively run `go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.0.0`. Check `./opendevops version` and use the commit SHA to identify the build.

CLI name and v1 report schema remain stable. Accept additive fields and commands. Update scripts that compare the exact version or module path. Test offline first with a separate home. Stop the broker, drain leases, back up its binary, configuration, journal and audit anchors together with restricted permissions. Keep SSO disabled during the initial upgrade. Validate revocations and a read-only report before enabling [team access](manual.md#team-sso-preview-and-migration-from-290). For rollback stop the new broker, restore the complete previous set, reconcile intervening revocations before reconnecting and keep newer audit records separately. Never reuse pending approvals. No production writes are enabled.

# Upgrade to v2.9.0

[Knowledge base](README.md) · [Установка на русском](how-to.ru.md#установка)

Replace the previous v2 binary as below. The Go path stays on `/v2`. Live [cluster provisioning](provision.md), [application deployment](platform.md) and [monitoring setup](observe.md) use `stacks/`, `platforms/` and `observability/` respectively. Protect these journals and any kubeconfigs when backing up the configuration.

**No configuration migration is required.** v2 preserves existing CLI flags, exit codes and JSON report fields. Use the same OS account and leave your preferences (`config.json`), audit log (`changes.jsonl`) and [session snapshots](sessions.md) (`sessions/`) in their [existing directory](setup.md#cloud-authentication). Saved keys stay in the OS credential store. You can skip the setup wizard.

For Go installs, add `/v2` to the module path. The executable is still named `opendevops`. [Cloud projects](infra.md) add the `infra` command to [report-v1.json](schema/report-v1.json). Its `files` map can contain cloud account IDs and network settings. Keep the report private. `exported` means the project files were written and verified locally. To check a deployed cluster, use `ops` with both `--expect-workers` and `--expect-version` and inspect `report.cluster_check`.

## Before replacing the CLI

Upgrading from v2.8.0? The `ops` readiness check now reports `not_ready` for an empty node list and recognizes the legacy control-plane label and taints. Check any automation that previously treated `read_failed` as a signal to wait for registration. Cloud credential plugins can use `AWS_CONFIG_FILE`, `AWS_SHARED_CREDENTIALS_FILE`, `AWS_CA_BUNDLE`, `CLOUDSDK_CONFIG`, `CLOUDSDK_PYTHON` and `AZURE_CONFIG_DIR`. Check the identity selected by your kubeconfig before confirming live reads.

1. Finish any live change or [resolve an uncertain result](troubleshooting.md#deployment-scaling) first.
2. Record `opendevops version` and `opendevops setup --status` locally. Check which executable runs with `type -a opendevops` (Bash/zsh) or `Get-Command opendevops -All` (PowerShell).
3. Keep your previous verified executable or package for rollback. Update version pins in CI and cache keys along with the install command.

Starting with v1.1, a bare terminal launch opens [chat](chat.md); run `opendevops --help` for the previous usage screen. An existing OpenAI key still works for `--ask`. Chat uses offline matching until you select a provider.

## Upgrade using the same installation method

| Current installation | Action |
|---|---|
| Debian / Ubuntu package | Follow the [Linux package instructions](linux.md#debian-and-ubuntu) for `opendevops_2.9.0_ARCH.deb`. Verify against `SHA256SUMS-deb` and install over the existing package with APT. |
| Standalone Linux | Repeat the [standalone install](linux.md#standalone-binary-no-root-required) for v2.9.0 in the original directory. |
| Standalone macOS or Windows | Run the [macOS](support.md#macos) or [Windows](support.md#windows-amd64) block. Adjust the destination if your old copy is elsewhere. Both blocks verify `SHA256SUMS` before replacement. |
| Go | With Go 1.26.0+, run `go install github.com/sugarisbad/OpenDevOps/v2/cmd/opendevops@v2.9.0` using the same `GOBIN`. |

## Verify offline

In a new shell, run these commands in Bash, zsh or PowerShell:

```sh
opendevops version
opendevops setup --status
echo 'Warning: ImagePullBackOff' | opendevops diagnose --file - --json --fail-on-finding
```

Expect `opendevops 2.9.0` and the same configuration path, saved defaults and key source as before. Status does not check the key. The last command deliberately returns **1** with `POD002` in `findings`. Check `$?` in Bash/zsh or `$LASTEXITCODE` in PowerShell immediately afterward. Omit `--fail-on-finding` for exit `0` with the same finding.

To check the new command without credentials, try an [offline cloud preview](infra.md#1-preview-a-project) with `--json`. Expect `"command":"infra"`, `"status":"preview"`, a `files` map containing `main.tf` and exit `0`. No project directory is created.

For automation, compare a saved sample with the [CLI contract](compatibility.md) and [report schema](schema/report-v1.json). Parse JSON from stdout and keep stderr separate. Treat exit `2` as an error even if stdout contains a report.

## Roll back to a previous v2 release

Finish any active infrastructure change first. Downgrading does not remove cloud resources or stop charges. Keep a verified copy of the newer executable and your private stack files for recovery or teardown. Versions before v2.4 cannot resume cluster provisioning; versions before v2.5 cannot resume application deployment; versions before v2.7 cannot resume monitoring setup. For an applied Terraform project, preserve the original directory, lock file and state. Use [a separate destroy plan](infra.md#6-review-a-separate-destroy-plan) for teardown.

Use the [checksums for the previous release](https://github.com/sugarisbad/OpenDevOps/releases) and the same installation method with its version in the tag and package filename. For Debian use `sudo apt install --allow-downgrades "./$file"` after verification. Repeat the offline check and confirm that the previous version is active.

## Roll back to v1.9.0

Finish any active incident and remove `incident` invocations from automation before downgrading. v1.9.0 supports `team` and `change scale` as separate commands with their own report formats. Keep your preferences, audit log and session files in place.

Restore the previous CI pin and the verified binary or package. To return to [v1.9.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.9.0), use that release's own checksums:

- **Standalone:** repeat the matching install block with `v1.9.0` in the download URL. Replace the same executable.
- **Debian / Ubuntu:** use the Linux package block with `1.9.0` in the tag and filename. After verification, use `sudo apt install --allow-downgrades "./$file"` in place of its install line.
- **Go:** restore the original module path without `/v2`: `go install github.com/sugarisbad/OpenDevOps/cmd/opendevops@v1.9.0`.

Repeat the three offline commands, expecting `opendevops 1.9.0`. If you need an [earlier release](https://github.com/sugarisbad/OpenDevOps/releases), check saved sessions first. Older versions cannot load snapshots with newer check types or rule IDs. Versions before v1.3 ignore snapshots, and versions before v1.9 lack `team` and `mcp`.

Replacing the CLI does not undo a cluster change. For that, inspect live state and follow [Deployment recovery](changes.md#3-verify-or-recover).
