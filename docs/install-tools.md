# Install missing CLI tools

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [Русский](install-tools.ru.md) · [Discovery and paths](tools.md) · [Next: connections](connections.md)

OpenDevOps 2.3.0 offers optional client installation **after you save tool paths** in the terminal wizard. To repeat just the installation step, run:

```sh
opendevops setup --install
```

1. Only `missing` tools get numbers. If there are none, there is no question. An `unavailable` override still takes priority: correct its path or run `opendevops setup --tool NAME --reset` before trying again. `opendevops setup --tools` only checks files.
2. At `Install missing tools (names or numbers, comma-separated; Enter to skip):` enter, for example, `git, kubectl` or `1, 3` using **this** list. Enter or `skip` skips installation. An invalid item rejects the entire selection. Duplicates run once, in first-selection order.
3. Check each command, including the executable path and package ID. A manual-only choice prints instructions instead. Type **`yes`** to run the displayed commands. Any other answer skips them. OpenDevOps runs no package manager, download or elevation request before confirmation.
4. Respond to the manager's prompts in the terminal or installer window. It may install dependencies, update metadata, change system files or ask for administrator approval. Some packages have no additional prompts. OpenDevOps does not invoke a shell, accept agreements for you, add repositories or install a package manager.

## Package matrix

The first column links to manual instructions. **—** means manual installation. A package name is a request to an existing manager, not a guarantee of availability or a compatible version. Check your configured sources and local policies before confirming.

| Tool | Windows x64 · WinGet | macOS · Homebrew | Linux · APT | Linux · DNF |
|---|---|---|---|---|
| [git](https://git-scm.com/downloads) | `Git.Git` | `git` | `git` | `git` |
| [docker](https://docs.docker.com/get-started/get-docker/) | `Docker.DockerCLI` | `docker` | `docker-cli` | `docker-cli` |
| [kubectl](https://kubernetes.io/docs/tasks/tools/) | `Kubernetes.kubectl` | `kubernetes-cli` | `kubectl` | `kubectl` |
| [helm](https://helm.sh/docs/intro/install/) | `Helm.Helm` | `helm` | — | `helm` |
| [ssh](https://www.openssh.com/portable.html) | — | `openssh` | `openssh-client` | `openssh-clients` |
| [terraform](https://developer.hashicorp.com/terraform/install) | `Hashicorp.Terraform` | — | `terraform` | `terraform` |
| [ansible-playbook](https://docs.ansible.com/projects/ansible/latest/installation_guide/intro_installation.html) | — | `ansible` | `ansible-core` | `ansible-core` |
| [aws](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html) | `Amazon.AWSCLI` | `awscli` | `awscli` | `awscli2` |
| [gcloud](https://cloud.google.com/sdk/docs/install) | `Google.CloudSDK` | `gcloud-cli` (cask) | `google-cloud-cli` | `google-cloud-cli` |
| [az](https://learn.microsoft.com/cli/azure/install-azure-cli) | `Microsoft.AzureCLI` | `azure-cli` (cask) | `azure-cli` | `azure-cli` |
| [yc](https://yandex.cloud/en/docs/cli/quickstart) | — | — | — | — |
| [openstack](https://docs.openstack.org/python-openstackclient/latest/) | — | `openstackclient` | `python3-openstackclient` | `python3-openstackclient` |

### Managers and limits

- **Windows x64:** `%LOCALAPPDATA%\Microsoft\WindowsApps\winget.exe install --id ID --exact --source winget --interactive --no-upgrade`. Check [App Installer](https://learn.microsoft.com/windows/package-manager/winget/) and its execution alias if missing. The [WinGet catalog](https://github.com/microsoft/winget-pkgs/tree/master/manifests) includes community manifests. For SSH enable **OpenSSH Client** in Windows Optional Features. For Ansible use the Linux build of OpenDevOps inside WSL.
- **macOS:** `/opt/homebrew/bin/brew` on Apple silicon, `/usr/local/bin/brew` on Intel. The command is `brew install --formula NAME` or `brew install --cask NAME` as marked in the table. See the [Homebrew catalog](https://formulae.brew.sh/). Terraform requires a separate HashiCorp tap or binary; follow the vendor guide. For `yc` use Yandex Cloud's manual instructions; the Homebrew cask downloads a script without a fixed checksum.
- **Linux:** `/usr/bin/apt-get install --no-remove --no-upgrade --no-install-recommends NAME` takes priority over `/usr/bin/dnf install NAME`. Non-root users need `/usr/bin/sudo`, shown in the preview. If unavailable, ask an administrator to install the client. Check [Debian](https://packages.debian.org/stable/), [Ubuntu](https://packages.ubuntu.com/) or [Fedora](https://packages.fedoraproject.org/) for your release. `docker-cli` is available on [Debian 13](https://packages.debian.org/trixie/docker-cli) and [recent Fedora](https://packages.fedoraproject.org/pkgs/moby-engine/docker-cli/); Docker's own repository uses `docker-ce-cli`. Kubernetes, HashiCorp, Google or Microsoft repositories may be required. OpenDevOps skips APT `helm` to avoid unrelated packages; [Fedora's `helm`](https://packages.fedoraproject.org/pkgs/helm/helm/) is the Kubernetes client.
- **Other platforms, nonstandard manager paths or package unavailable:** use the links above or your organization's approved distribution. OpenDevOps does not fall back to another source or a download script. Docker still needs a reachable engine; `kubectl` needs cluster access. Check [client requirements](tools.md#which-client-does-each-task-use), especially AWS CLI v2, Terraform 1.x, ansible-core 2.20+ and OpenStackClient 10.1+. Distribution packages can be older.

## Verify or recover

The wizard checks each tool again before starting its command and after it finishes, without executing the client. A command error, interruption or 15-minute per-command timeout stops the sequence. Earlier installs are not rolled back; an external installer can still be running. Check its state and messages before retrying.

If the manager succeeded but discovery still reports `missing`, open a new terminal to pick up `PATH` changes. Verify the file or set its full path, including the filename:

```sh
opendevops setup --tools
opendevops setup --tool kubectl --path "/opt/team tools/kubectl"
```

Installation does not save discovered paths or verify versions, logins or permissions. See [tool discovery](tools.md) for Windows examples and troubleshooting.
