#!/usr/bin/env bash
# Wrap an existing static Linux binary without rebuilding or stripping it.
set -euo pipefail

if [[ $# != 3 || ! $1 =~ ^[0-9]+\.[0-9]+\.[0-9]+$ || ! $2 =~ ^(amd64|arm64)$ ]]; then
  echo "Usage: bash scripts/package-deb.sh VERSION amd64|arm64 BINARY" >&2
  exit 2
fi

version=$1
arch=$2
binary=$3
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT

case "$arch" in
  amd64) machine='Advanced Micro Devices X86-64' ;;
  arm64) machine='AArch64' ;;
esac
actual=$(LC_ALL=C readelf -h "$binary" | awk -F ': *' '/Machine:/ {print $2}')
if [[ $actual != "$machine" ]]; then
  echo "Expected $arch, got $actual" >&2
  exit 1
fi

install -Dm755 "$binary" "$root/usr/bin/opendevops"
install -Dm644 LICENSE "$root/usr/share/doc/opendevops/copyright"
mkdir -p "$root/DEBIAN" dist
chmod 755 "$root"
cat > "$root/DEBIAN/control" <<EOF
Package: opendevops
Version: $version
Architecture: $arch
Section: admin
Priority: optional
Maintainer: OpenDevOps maintainers <43829878+sugarisbad@users.noreply.github.com>
Homepage: https://github.com/sugarisbad/OpenDevOps
Suggests: git
Description: Review infrastructure changes and diagnose deployment failures
 Inspect Git patches and Docker, Kubernetes and Helm status snapshots.
 Offline checks require no API key. Live checks use local command-line tools.
EOF

dpkg-deb --root-owner-group -Zxz --build "$root" "dist/opendevops_${version}_${arch}.deb"
