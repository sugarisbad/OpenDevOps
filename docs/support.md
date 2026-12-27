# OpenDevOps v3.1.0 support matrix

The following targets concern native binaries. [Linux Compose](manual.md#private-linux-compose-installation) is a separate single-host preview. ALT and Astra tests use container userspace only, not a full OS certification.


[Knowledge base](README.md) · [Установка на русском](how-to.ru.md#установка)

Choose the release for your **operating system and CPU**. The standalone binaries and Debian packages need no Go installation. The runners below are targets for native clean-install and v2.8.1 upgrade checks. See the [changelog](../CHANGELOG.md) for release results.

| Platform | Standalone asset | Native check target | Optional key storage |
|---|---|---|---|
| Linux x86-64 | `opendevops-linux-amd64` | `ubuntu-24.04` | Secret Service |
| Linux ARM64 | `opendevops-linux-arm64` | `ubuntu-24.04-arm` | Secret Service |
| macOS Intel | `opendevops-darwin-amd64` | `macos-15-intel` | Keychain |
| macOS Apple silicon | `opendevops-darwin-arm64` | `macos-26` (previously `macos-15`) | Keychain |
| Windows x64 | `opendevops-windows-amd64.exe` | `windows-2025` | Credential Manager |

The [Linux guide](linux.md) covers standalone binaries and `amd64` / `arm64` Debian packages. Native `.deb` checks target both Ubuntu runners. Other distributions and OS versions are outside this matrix. There is no native Windows ARM64 or 32-bit release.

## macOS

Run in a native Terminal session (not under Rosetta) so `uname -m` selects the right binary. This works in the default zsh and in Bash.

```sh
(
  set -euo pipefail
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64) arch=arm64 ;;
    *) echo "Unsupported CPU: $(uname -m)" >&2; exit 1 ;;
  esac
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  url=https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0
  file="opendevops-darwin-$arch"
  curl -fsSLo "$file" "$url/$file"
  curl -fsSLo SHA256SUMS "$url/SHA256SUMS"
  expected=$(awk -v file="$file" '$2 == file { print $1 }' SHA256SUMS)
  actual=$(shasum -a 256 "$file" | awk '{ print $1 }')
  [ "$actual" = "$expected" ] || { echo "SHA-256 check failed" >&2; exit 1; }
  mkdir -p "$HOME/.local/bin"
  install -m 755 "$file" "$HOME/.local/bin/opendevops"
  "$HOME/.local/bin/opendevops" version
)
export PATH="$HOME/.local/bin:$PATH"
```

Add the `export` line to `~/.zshrc` or your Bash profile for future sessions.

## Windows AMD64

Close running OpenDevOps processes before upgrading. Run in PowerShell as your usual user:

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $url = 'https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0'
    $file = 'opendevops-windows-amd64.exe'
    $bin = "$env:LOCALAPPDATA\OpenDevOps\bin"
    $tmp = New-Item -ItemType Directory -Path "$env:TEMP\$([guid]::NewGuid())"
    try {
        Invoke-WebRequest -UseBasicParsing "$url/$file" -OutFile "$tmp\$file"
        Invoke-WebRequest -UseBasicParsing "$url/SHA256SUMS" -OutFile "$tmp\SHA256SUMS"
        $hash = (Get-FileHash "$tmp\$file" -Algorithm SHA256).Hash
        if ((Get-Content "$tmp\SHA256SUMS") -notcontains "$hash  $file") {
            throw 'SHA-256 check failed'
        }
        New-Item -ItemType Directory -Force -Path $bin | Out-Null
        Copy-Item "$tmp\$file" "$bin\opendevops.exe" -Force
        $env:Path = "$bin;$env:Path"
        & "$bin\opendevops.exe" version
    } finally {
        Remove-Item -LiteralPath $tmp.FullName -Recurse -Force
    }
}
```

For future sessions, add `%LOCALAPPDATA%\OpenDevOps\bin` to your **user** `Path` in Environment Variables, then open a new terminal.

## Verify or upgrade

Run `opendevops version` and expect `opendevops 3.1.0`. To upgrade a standalone install, rerun the matching block with the new release tag. Keep the same install directory so an older copy cannot take precedence. See [migration and rollback](migration.md) for an offline check.

For a source install, use **Go 1.26.0 or newer** and put `GOBIN` (by default `GOPATH/bin`) on `PATH`:

```sh
go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
```

## Provider requirements

Saved inputs and offline previews need no provider CLI or API key. Run `opendevops setup --tools` to check [local clients and paths](tools.md). Each input is limited to 2 MiB. Git, Docker, kubectl, Helm and cloud inventory calls time out after 30 seconds each.

| Task | What you need |
|---|---|
| Git review or checklist | `git` and a repository with the relevant history, or a saved unified diff. |
| [Team and MCP](team.md) | Explicit `--allow` list. Teams use the selected checks' normal requirements. MCP needs a stdio client and local snapshots only. |
| [Proposed fixes](fixes.md) | Local Git, a committed Dockerfile and a verified digest. Publication needs a GitHub.com token (`GH_TOKEN` or keyring) with contents and pull requests write access. |
| Docker diagnosis | `docker` with access to the daemon in the selected context. |
| [Telemetry](observability.md) | Prometheus, Loki or Grafana origin with read access; optional bearer token via environment or keyring. |
| [Linux over SSH](ssh.md) | OpenSSH client, trusted host key and non-root identity. The remote checks use systemd, GNU `df`, `grep` and Linux PSI. Each SSH command has a 15-second deadline. |
| Kubernetes and Helm | `kubectl` for pods and events; `helm` supporting `list --deployed --failed --pending -o json` for releases. A live rollout plan needs both, kubeconfig and namespace read access. Helm checks cover the first page of results. |
| [Kubernetes incidents](incidents.md) | `--run` needs `kubectl`, access to the named context and namespace, `get` on the Deployment's scale subresource and read access for the allowed team checks. `--run --remediate` also needs [scale patch permission](changes.md#namespace-permissions). |
| Argo CD or Flux | `kubectl` with `get` on the [selected resource](infrastructure.md#live-access-and-permissions). No controller CLI required. |
| Deployment scaling | For `--run`, `kubectl` supporting `get` and `patch` with `--subresource=scale` and [scoped permissions](changes.md#namespace-permissions). |
| [Optional scale engines](changes.md#terraform-and-ansible-execution) | For `--run --engine`, also install Terraform 1.x or `ansible-playbook` (ansible-core 2.20+ on Unix). The Ubuntu integration pins Terraform 1.17.3 and ansible-core 2.20.12. Windows supports native Terraform and offline previews for both engines. |
| Terraform, OpenTofu, Ansible, GitHub Actions | Supply [saved infrastructure JSON](infrastructure.md) or [job results](automation.md#find-failed-jobs). The producing tools are only needed to collect the inputs. |
| Cloud authentication | Install the credential plugins your kubeconfig references. [Setup](connections.md) supports AWS SSO, Google Cloud, Azure and Yandex Cloud login and named OpenStack profiles. |
| [Yandex Cloud provisioning](provision.md) | `yc`, `kubectl` and a dedicated folder with billing enabled. K3s also needs OpenSSH and independently verified host keys. |
| [Five-cloud projects](infra.md) | Export needs only OpenDevOps. Apply separately with Terraform and provider credentials. K3s bootstrap needs a POSIX controller, ansible-core 2.16+, OpenSSH, an SSH agent and pinned host keys. On Windows, transfer the private project to a POSIX environment before bootstrap. |
| [Readiness check](infra.md#5-configure-access-and-verify) | `kubectl`, a dedicated kubeconfig, access to the API version, `get` on the `kube-system` namespace and `list` on nodes and `kube-system` EndpointSlices. Expect managed workers only or one K3s server plus workers. Use [the provisioning check](provision.md#5-verify-the-cluster) for three-server Yandex K3s. |
| [Cloud VM inventory](cloud.md) | For live checks, use AWS CLI v2, `gcloud`, `az`, `yc` or OpenStackClient 10.1+ with explicit scope and read access. Selectel and VK Cloud need distinct project profiles in `clouds.yaml`. |
| OpenAI | HTTPS access to `api.openai.com` and a key. On headless systems without a keyring session, inject `OPENAI_API_KEY` from a secret manager. |
| Local models | A running [OpenAI-compatible loopback server](chat.md) with an installed instruction model. No OpenAI key required. |

[Command examples](../README.md) · [CLI compatibility](compatibility.md) · [Troubleshooting](troubleshooting.md) · [Security policy](../SECURITY.md)
