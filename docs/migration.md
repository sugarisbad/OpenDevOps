# Upgrade to v1.5.0

**No configuration migration is required.** Use the same OS account and keep your saved defaults (`config.json`) and audit log (`changes.jsonl`) in their [existing directory](setup.md#cloud-authentication). Saved keys stay in the OS credential store. You can skip the setup wizard.

Versions before v1.3 saved no chat history, so there is nothing to import. Since v1.3, [session snapshots](sessions.md) have been opt-in. OpenDevOps stores them in `sessions/` next to `config.json`.

## Before replacing the CLI

1. Finish any live change or [resolve an uncertain result](troubleshooting.md#deployment-scaling) first.
2. Record `opendevops version` and `opendevops setup --status` locally. Check which executable runs with `type -a opendevops` (Bash/zsh) or `Get-Command opendevops -All` (PowerShell).
3. Keep your previous verified executable or package for rollback. Update version pins in CI and cache keys along with the install command.

Starting with v1.1, a bare terminal launch opens [chat](chat.md); run `opendevops --help` for the previous usage screen. An existing OpenAI key still works for `--ask`. Chat uses offline matching until you select a provider.

## Upgrade using the same installation method

| Current installation | Action |
|---|---|
| Debian / Ubuntu package | Follow the [Linux package instructions](linux.md#debian-and-ubuntu) for `opendevops_1.5.0_ARCH.deb`. Verify against `SHA256SUMS-deb` and install over the existing package with APT. |
| Standalone Linux | Repeat the [standalone install](linux.md#standalone-binary-no-root-required) for v1.5.0 in the original directory. |
| Standalone macOS or Windows | Run the [macOS](support.md#macos) or [Windows](support.md#windows-amd64) block. Adjust the destination if your old copy is elsewhere. Both blocks verify `SHA256SUMS` before replacement. |
| Go | With Go 1.26.0+, run `go install github.com/sugarisbad/OpenDevOps/cmd/opendevops@v1.5.0` using the same `GOBIN`. |

## Verify offline

In a new shell, run these commands in Bash, zsh or PowerShell:

```sh
opendevops version
opendevops setup --status
echo 'Warning: ImagePullBackOff' | opendevops diagnose --file - --json --fail-on-finding
```

Expect `opendevops 1.5.0` and the same configuration path, saved defaults and key source as before. Status does not check the key. The last command deliberately returns **1** with `POD002` in `findings`. Check `$?` in Bash/zsh or `$LASTEXITCODE` in PowerShell immediately afterward. Omit `--fail-on-finding` for exit `0` with the same finding.

From a v1.5.0 checkout, try the [six-provider VM inventory](cloud.md#try-it-offline) without installing any cloud CLI. For live checks, pass each provider's scope explicitly, even if you saved defaults during setup.

For automation, compare a saved sample with the [v1 CLI contract](compatibility.md) and [report schema](schema/report-v1.json). Parse JSON from stdout and keep stderr separate. Treat exit `2` as an error even if stdout contains a report.

## Roll back to an earlier release

**Check saved sessions first.** v1.4 cannot load snapshots containing v1.5 cloud check types or the `CLOUD001` and `CLOUD002` rule IDs. Likewise, v1.3 cannot load snapshots containing v1.4 telemetry checks or new rule IDs. Versions before v1.3 ignore all snapshots. Keep the v1.5 CLI available to read newer snapshots. To discard one before downgrading, use `opendevops sessions list` and `opendevops sessions delete ID` with v1.5.

Restore the previous CI pin and the verified binary or package. To return to [v1.4.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.4.0), use that release's own checksums:

- **Standalone:** repeat the matching install block with `v1.4.0` in the download URL. Replace the same executable.
- **Debian / Ubuntu:** use the Linux package block with `1.4.0` in the tag and filename. After verification, use `sudo apt install --allow-downgrades "./$file"` in place of its install line.
- **Go:** run `go install github.com/sugarisbad/OpenDevOps/cmd/opendevops@v1.4.0`.

Repeat the three offline commands, expecting `opendevops 1.4.0`. For [v1.3.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.3.0), [v1.2.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.2.0), [v1.1.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.1.0), [v1.0.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.0.0) or [v0.5.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v0.5.0), substitute the target version throughout. Versions before v1.1 do not support local models: `--ask` uses OpenAI if a key is available.

Replacing the CLI does not undo a cluster change. For that, inspect live state and follow [Deployment recovery](changes.md#3-verify-or-recover).
