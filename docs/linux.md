# Install OpenDevOps on Linux

[Knowledge base](README.md) · [Установка на русском](how-to.ru.md#установка)

The [v2.8.0 release](https://github.com/sugarisbad/OpenDevOps/releases/tag/v2.8.0) supports 64-bit x86 and ARM Linux. Both installation methods use the same static executable. Run the snippet for your distribution in Bash. It downloads into a temporary directory, verifies the SHA-256 checksum and removes the temporary files on exit.

## Debian and Ubuntu

```bash
(
  set -euo pipefail
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  url=https://github.com/sugarisbad/OpenDevOps/releases/download/v2.8.0
  file="opendevops_2.8.0_$(dpkg --print-architecture).deb"
  curl -fsSLo "$file" "$url/$file"
  curl -fsSLo SHA256SUMS-deb "$url/SHA256SUMS-deb"
  awk -v file="$file" '$2 == file' SHA256SUMS-deb | sha256sum --check
  sudo apt install "./$file"
)
```

This installs `/usr/bin/opendevops`. To remove the package, run `sudo apt remove opendevops`.

## Standalone binary, no root required

```bash
(
  set -euo pipefail
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo "Unsupported CPU: $(uname -m)" >&2; exit 1 ;;
  esac
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  url=https://github.com/sugarisbad/OpenDevOps/releases/download/v2.8.0
  file="opendevops-linux-$arch"
  curl -fsSLo "$file" "$url/$file"
  curl -fsSLo SHA256SUMS "$url/SHA256SUMS"
  awk -v file="$file" '$2 == file' SHA256SUMS | sha256sum --check
  install -Dm755 "$file" "$HOME/.local/bin/opendevops"
)
export PATH="$HOME/.local/bin:$PATH"
```

Add the `export` line to your shell profile if needed. To uninstall, run `rm "$HOME/.local/bin/opendevops"`.

## Verify the installation

```sh
opendevops version
printf '%s\n' 'Warning: ImagePullBackOff' | opendevops diagnose --file -
```

Expect `opendevops 2.8.0` and a `POD002` finding. These checks and the [incident preview](incidents.md) do not require a cluster or an API key. For live checks, [install selected clients](install-tools.md) and [configure access](connections.md). See [SSH diagnostics](ssh.md), [cloud VM inventory](cloud.md) and [migration](migration.md).

Run `opendevops setup` for [optional provider configuration](setup.md). On headless systems without a Secret Service session, skip the key prompt and supply `OPENAI_API_KEY` from your environment when using OpenAI.
