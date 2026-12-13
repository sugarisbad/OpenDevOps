# Check a Linux host over SSH

[Knowledge base](README.md) · [Linux по SSH на русском](how-to.ru.md#linux-по-ssh)

Use one explicit host per invocation. OpenDevOps can check a named systemd service, root filesystem space and Linux resource pressure. It runs one fixed read-only command per selected check, after you confirm the batch. It cannot run free-form commands, restart a service or remove files.

## Try a saved incident

Run this from a checkout. No SSH installation, server, credentials or model is required.

```sh
opendevops chat --provider offline --linux-snapshots examples/linux/incident "Check Linux"
```

Review the three files and type `yes`. The [incident](../examples/linux/incident) has a failed unit, 95% disk usage and high stall times:

```text
systemd | load: loaded | active: failed
disk | / used: 95%
pressure | PSI some avg60 | CPU: 63.20% | memory: 12.50% | I/O: 15.30%
```

Repeat with `examples/linux/healthy` for a clean comparison. `--linux-snapshots DIR` reads `service.txt`, `disk.txt` and `pressure.txt` for the requested checks. Each file holds the standard output of the corresponding command below. Keep real snapshots private. Do not mix SSH flags with replay. To combine with saved cloud or cluster data, supply `--cloud-snapshots` or `--snapshots` as well.

## Connect to a host

To reuse these settings, select `ssh` in [`opendevops setup --connections`](connections.md). The optional access check reads root disk usage. Preview `opendevops plan --saved "Check Linux disk"` afterward.

1. Install the OpenSSH client on the machine running OpenDevOps. Use a dedicated, non-root Linux account with public-key access and permission to read the selected information without `sudo`.
2. Obtain the server's public host key from a trusted source, such as your provisioning system or server administrator. Verify the fingerprint through an independent channel. Put the verified entry in a dedicated OpenSSH `known_hosts` file outside the checkout. Use the exact host name or IP and, for nonstandard ports, `[host]:port`. A key observed on the network alone does not establish trust.
3. Use `--identity` for the **file path** of your SSH identity. Authentication must work without interactive prompts. For a passphrase-protected key, load it in your local agent first. Protect the file and use an identity dedicated to this account. OpenSSH can refuse keys with overly broad file permissions, including on Windows. Never paste key contents into chat.

Replace the sample values. Start with a preview:

```sh
opendevops plan --ssh-host app.example.org --ssh-user monitor --ssh-port 22 \
  --identity "$HOME/.ssh/monitor" --known-hosts "$HOME/.ssh/monitor_hosts" \
  --service nginx.service "Check Linux"
```

The preview validates the arguments without opening files or connecting. Add `--run` **before** the quoted request to collect. Check the user, host, port, trust file and selected checks before typing `yes`. `--ssh-port` defaults to 22. Supply the actual DNS name or IP address, not an SSH configuration alias. Use literal local paths, with no `~` or OpenSSH expansion tokens. On Windows, use Windows paths and a single line in PowerShell.

The client bypasses local SSH configuration, requires strict host-key verification against the supplied file and does not enroll or update keys. If authentication fails, check the exact host and port, file permissions and identity. For a changed host key, verify the rotation independently before updating your trust file.

## Select checks in chat

```sh
opendevops chat --provider offline --ssh-host app.example.org --ssh-user monitor \
  --identity "$HOME/.ssh/monitor" --known-hosts "$HOME/.ssh/monitor_hosts" \
  --service nginx.service
```

Try `Check disk`, `Check service and pressure` or `Check Linux`. With no unit attached, a general live Linux check selects disk and pressure. An explicit service request requires `--service NAME.service`. Use a simple unit name of up to 128 characters with letters, digits, underscores, dots or hyphens. Templates and wildcards are unsupported. A unit mentioned in the question never overrides the flag. Offline mode disables model calls; confirmed SSH checks still connect to the host.

In [agent mode](chat.md#multi-step-investigations), a model can request attached checks by name only. The CLI asks for approval before each batch. [Session history](sessions.md) saves check names and finding counts, not targets or measurements. Supply the flags again before `/rerun` in a new process.

## Interpret results

The remote account needs a shell compatible with the commands below. Each runs with `LC_ALL=C`. The service check requires systemd; the disk check expects GNU `df` format. Pressure requires a Linux kernel with [pressure stall information (PSI)](https://docs.kernel.org/accounting/psi.html) enabled.

| Check | Remote command | Finding |
|---|---|---|
| `service` | `/usr/bin/systemctl show --no-pager --property=LoadState,ActiveState -- NAME.service` | `LNX001` unless the unit is both `loaded` and `active`. Use for services expected to stay active; a one-shot unit may be inactive by design. |
| `disk` | `/usr/bin/df -Pk /` | `LNX002` when reported capacity usage reaches 90%. Only the filesystem containing `/` is covered. |
| `pressure` | `/usr/bin/grep -H '^some ' /proc/pressure/cpu /proc/pressure/memory /proc/pressure/io` | `LNX003` once if CPU `avg60` reaches 50%, or memory or I/O `avg60` reaches 10%. |

PSI `some` measures the share of time at least one task was stalled on a resource. It is not CPU utilization or the percentage of RAM in use. These thresholds are investigation cues. A single sample cannot establish why a service failed.

`plan --run --json` adds `linux` rows for successful checks. Local `steps` expose target details. Raw device names, command output and SSH diagnostics are excluded. Each SSH command has a 15-second deadline, a 5-second connection timeout and a 2 MiB output limit. Missing PSI data, unexpected output or connection errors fail the check. Independent checks can still complete; the plan exits `2` and skips advice. A complete report with findings exits `1` only with `--fail-on-finding`.

The [integration workflow](../.github/workflows/ssh-integration.yml) runs a temporary loopback SSH server on a disposable Ubuntu runner, tests trust failures and executes all three checks with a verified host key. The cross-platform release tests use the saved fixtures.
