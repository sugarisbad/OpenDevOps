# Finding local CLI tools · OpenDevOps v3.1.0

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


**English** · [Русский](tools.ru.md) · [Knowledge base](README.md) · [Feature inventory](features.md) · [Manual](manual.md) · [How-to](how-to.md)

**Install only the clients you need.** To analyze a saved diff, log, plan, job list or snapshot you only need OpenDevOps and the files. A live Kubernetes check needs access to a cluster, which can be remote. You do not need to install Kubernetes locally.

## First launch

Run `opendevops` or `opendevops chat` without arguments in a terminal. Both offer the full wizard on first use, including after an upgrade from an older setup. The first step checks files without running them. Example:

```text
  git               PATH         /usr/bin/git
  kubectl           standard     /opt/homebrew/bin/kubectl
  helm              missing
Tool name to configure (Enter to continue): helm
Absolute path to helm (without quotes, - to reset, Enter to skip): /opt/team tools/helm
Updated helm. Press Enter at the tool list to save.
Tool name to configure (Enter to continue):
```

1. If all the tools you plan to use are available, press **Enter** at the tool list. Ignore missing tools you don't need.
2. To select a different installation, type its name from the left column. At the next prompt enter an absolute path **including the filename**. Spaces are fine. Do not enter a command line, flags, aliases, `~` or environment variable names. An invalid path gives you another try.
3. Configure additional tools if needed. Press **Enter at the tool list** to save. The path prompt also accepts Enter to skip that tool or `-` to clear its override.

4. If clients are missing, select **names or numbers separated by commas** from the new list, e.g. `kubectl,helm` if both are listed. Press Enter to skip. Review the package manager commands and type exactly `yes` to install. The manager may request privileges or install dependencies. Follow the manual instructions for clients without a supported command.
5. In the connections menu choose **service names**, e.g. `kubernetes` for both `kubectl` and Helm, or `gcp` for `gcloud`. Confirm optional logins and access checks separately. Press Enter at the menu to finish. For [MCP snapshot replay](mcp.md), skip installation and connections.

`opendevops setup` reopens the wizard. To repeat one step, use [`opendevops setup --install`](install-tools.md) or [`opendevops setup --connections`](connections.md). Chat with options or a request, plans, CI and redirected streams skip automatic setup. Saved paths also apply to noninteractive commands under the same OS account.

After installation, run `opendevops setup --tools` in a new terminal if needed. An `unavailable` override is excluded from installation: correct or reset it first. `opendevops setup --status` lists connection settings and credential sources without testing access. `opendevops setup --forget docker`, for example, clears the saved context; `opendevops setup --tool docker --reset` clears the executable override.

## Inspect, set or reset a path

```sh
opendevops setup --tools
opendevops setup --tool kubectl --path "/opt/team tools/kubectl"
opendevops setup --tools
opendevops setup --tool kubectl --reset
```

PowerShell example:

```powershell
Get-Command helm -All -CommandType Application
opendevops setup --tool helm --path 'D:\Dev Tools\Helm\helm.exe'
opendevops setup --tools
```

Use your own paths. On Linux and macOS, `type -a helm` in Bash or zsh can help locate other copies. `--tools` reads files only. It does not install or run clients, request credentials, contact a cluster or save search results. A missing optional tool is a valid status, so the listing can exit `0` with missing entries.

| Status | Meaning |
|---|---|
| `override` | An explicit file takes precedence, even over `PATH`. |
| `PATH` | Found in an absolute directory on the current process's search path, in order. Relative entries and implicit current-directory search are skipped. |
| `standard` | Found in a known installation directory after checking `PATH`. |
| `missing` | No usable candidate. Install the relevant client or set its full path. |
| `unavailable` | The saved file is gone or no longer usable. Set a new path or use `--reset`. OpenDevOps does not silently run another copy. |

Search includes common Unix binary directories, Homebrew, MacPorts, Snap, `~/.local/bin`, `~/bin`, asdf shims and selected SDK directories. On Windows it includes Chocolatey, WinGet links, Scoop shims, OpenSSH, Git, Docker Desktop and common cloud SDK directories. It also checks `~/yandex-cloud/bin`, `~/.azure-kubectl` and the active virtual environment for OpenStack and Ansible as applicable. It does not scan entire disks. Use a trusted local executable file; Windows accepts `.exe` and supported `.cmd`/`.bat` launchers, with `.exe` required for SSH.

## Which client does each task use?

| Name to enter | Live use | Also required |
|---|---|---|
| `git` | Review, checklist, Dockerfile fix | Repository with appropriate history. A saved diff can replace Git for review and checklist. |
| `docker` | List containers, optionally check access with `docker info` | Engine access in the current or selected context. `chat`, `plan` and `team` accept `--docker-context NAME`. |
| `kubectl` | Pods, events, GitOps, incident scale reads, Deployment scaling | Kubeconfig, authentication plugins and RBAC. Scaling requires the `scale` subresource. No Argo CD or Flux CLI is needed. |
| `helm` | List Helm releases | Kubeconfig and read permission. A full rollout investigation also needs `kubectl`. |
| `ssh` | Linux service, disk and pressure checks | OpenSSH, a trusted host key, identity file and non-root account. |
| `terraform` | Optional Terraform scale engine | Terraform 1.x and `kubectl`. |
| `ansible-playbook` | Optional Ansible scale engine | ansible-core 2.20+ on Unix and `kubectl`. On Windows use the Linux CLI inside WSL for this engine. |
| `aws` | EC2 inventory, optional SSO setup | AWS CLI v2, named profile and region for inventory. |
| `gcloud` | Compute Engine inventory, optional login | Google Cloud CLI, project and zone for inventory. |
| `az` | Azure VM inventory, optional `az login` | Azure CLI, subscription UUID and resource group. |
| `yc` | Yandex Cloud VM inventory, optional `yc init` | Yandex Cloud CLI, profile and folder ID. |
| `openstack` | Selectel and VK Cloud VM inventory and access checks | OpenStackClient 10.1+, separate project profiles in `clouds.yaml` and regions. |

OpenTofu, Terraform and Ansible **report analysis** reads JSON. The tools that generated it can run on a different machine. Prometheus, Loki, Grafana, GitHub draft publication, local model servers and OpenAI use HTTP APIs directly. `gh`, `curl` and model launchers in examples are not direct dependencies.

## A client is listed but the operation fails

Discovery verifies the file, not its identity, version, login, network or permissions. Check the exact file shown by `--tools`. For example, run `"/opt/team tools/kubectl" version --client` or PowerShell `& 'D:\Dev Tools\Helm\helm.exe' version`. Then verify the target context and access. A tool override applies only to OpenDevOps: it does not change your shell, `PATH`, or how a kubeconfig credential plugin finds its dependencies.

Only bare interactive chat attaches saved live targets automatically. Use `--saved` with `chat` options or a request, `plan`, `team` or `incident` (cluster and telemetry only). Omit it for snapshot directories. A saved kubeconfig can still affect all `kubectl` and Helm calls; `KUBECONFIG` takes precedence.

Only explicit overrides are saved in `tools.json` next to [config.json](manual.md#files-and-environment). `{}` means automatic discovery. Protect this file like your shell configuration. If it is malformed, back it up and move it aside, then run `opendevops setup` to recreate it. [Troubleshooting](troubleshooting.md) · [Permissions](support.md#provider-requirements)
