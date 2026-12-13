# Upgrade to v2.3.0

[Knowledge base](README.md) · [Установка на русском](how-to.ru.md#установка)

From v2.2.0, replace the binary as below. The next bare interactive launch offers [tool detection](tools.md), [selective installation](install-tools.md) and [connections](connections.md) once. Press Enter at each menu to keep existing choices. The Go path stays on `/v2`.

**No configuration migration is required.** v2 preserves existing CLI flags, exit codes and JSON report fields. Use the same OS account and leave your preferences (`config.json`), audit log (`changes.jsonl`) and [session snapshots](sessions.md) (`sessions/`) in their [existing directory](setup.md#cloud-authentication). Saved keys stay in the OS credential store. You can skip the setup wizard.

For Go installs, add `/v2` to the module path. The executable is still named `opendevops`. The new [incident command](incidents.md) extends [report-v1.json](schema/report-v1.json) with another command variant. Existing reports still validate against the same schema.

## Before replacing the CLI

1. Finish any live change or [resolve an uncertain result](troubleshooting.md#deployment-scaling) first.
2. Record `opendevops version` and `opendevops setup --status` locally. Check which executable runs with `type -a opendevops` (Bash/zsh) or `Get-Command opendevops -All` (PowerShell).
3. Keep your previous verified executable or package for rollback. Update version pins in CI and cache keys along with the install command.

Starting with v1.1, a bare terminal launch opens [chat](chat.md); run `opendevops --help` for the previous usage screen. An existing OpenAI key still works for `--ask`. Chat uses offline matching until you select a provider.

## Upgrade using the same installation method

| Current installation | Action |
|---|---|
| Debian / Ubuntu package | Follow the [Linux package instructions](linux.md#debian-and-ubuntu) for `opendevops_2.3.0_ARCH.deb`. Verify against `SHA256SUMS-deb` and install over the existing package with APT. |
| Standalone Linux | Repeat the [standalone install](linux.md#standalone-binary-no-root-required) for v2.3.0 in the original directory. |
| Standalone macOS or Windows | Run the [macOS](support.md#macos) or [Windows](support.md#windows-amd64) block. Adjust the destination if your old copy is elsewhere. Both blocks verify `SHA256SUMS` before replacement. |
| Go | With Go 1.26.0+, run `go install github.com/sugarisbad/OpenDevOps/v2/cmd/opendevops@v2.3.0` using the same `GOBIN`. |

## Verify offline

In a new shell, run these commands in Bash, zsh or PowerShell:

```sh
opendevops version
opendevops setup --status
echo 'Warning: ImagePullBackOff' | opendevops diagnose --file - --json --fail-on-finding
```

Expect `opendevops 2.3.0` and the same configuration path, saved defaults and key source as before. Status does not check the key. The last command deliberately returns **1** with `POD002` in `findings`. Check `$?` in Bash/zsh or `$LASTEXITCODE` in PowerShell immediately afterward. Omit `--fail-on-finding` for exit `0` with the same finding.

To check the new command without credentials, try the [offline incident preview](automation.md#preview-an-incident). Expect `command: incident`, `status: preview` and exit `0`.

For automation, compare a saved sample with the [CLI contract](compatibility.md) and [report schema](schema/report-v1.json). Parse JSON from stdout and keep stderr separate. Treat exit `2` as an error even if stdout contains a report.

## Roll back to v2.2.0

Back up `config.json` before changing preferences with an older CLI. v2.2.0 ignores the new connection fields and may discard them when saving. Remove unwanted stored tokens with `setup --forget NAME` before downgrading. Replace `--saved` with explicit flags and supply `KUBECONFIG` if needed. Downgrading does not remove packages installed by a system package manager.

Use the [v2.2.0 checksums](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.2.0) and the same installation method with `2.2.0` in the tag and package filename. For Debian use `sudo apt install --allow-downgrades "./$file"` after verification. Repeat the offline check and expect `opendevops 2.2.0`.

## Roll back to v1.9.0

Finish any active incident and remove `incident` invocations from automation before downgrading. v1.9.0 supports `team` and `change scale` as separate commands with their own report formats. Keep your preferences, audit log and session files in place.

Restore the previous CI pin and the verified binary or package. To return to [v1.9.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.9.0), use that release's own checksums:

- **Standalone:** repeat the matching install block with `v1.9.0` in the download URL. Replace the same executable.
- **Debian / Ubuntu:** use the Linux package block with `1.9.0` in the tag and filename. After verification, use `sudo apt install --allow-downgrades "./$file"` in place of its install line.
- **Go:** restore the original module path without `/v2`: `go install github.com/sugarisbad/OpenDevOps/cmd/opendevops@v1.9.0`.

Repeat the three offline commands, expecting `opendevops 1.9.0`. If you need an [earlier release](https://github.com/sugarisbad/OpenDevOps/releases), check saved sessions first. Older versions cannot load snapshots with newer check types or rule IDs. Versions before v1.3 ignore snapshots, and versions before v1.9 lack `team` and `mcp`.

Replacing the CLI does not undo a cluster change. For that, inspect live state and follow [Deployment recovery](changes.md#3-verify-or-recover).
