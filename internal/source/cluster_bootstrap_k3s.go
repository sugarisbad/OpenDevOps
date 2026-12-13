package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func bootstrapServers(s ClusterSpec) int {
	if s.Mode == "managed" {
		return 0
	}
	return len(s.zones())
}

type bootstrapNode struct {
	ClusterResource
	key string
}

func bootstrapNodes(s ClusterSpec, have ClusterResources) ([]bootstrapNode, error) {
	seen := map[string]bool{}
	var nodes []bootstrapNode
	for _, step := range s.Steps() {
		if step.Kind != "server" && step.Kind != "agent" {
			continue
		}
		key := step.Key
		r := have[key]
		private, err := netip.ParseAddr(r.PrivateIP)
		if err != nil || !private.Is4() || !private.IsPrivate() || !bootstrapPublicIP(r.PublicIP) ||
			!bootstrapResourceID.MatchString(r.ID) || seen[r.ID] || seen[r.PublicIP] || seen[r.PrivateIP] {
			return nil, fmt.Errorf("%s requires unique VM ID, public IPv4 and private IPv4", key)
		}
		seen[r.ID], seen[r.PublicIP], seen[r.PrivateIP] = true, true, true
		nodes = append(nodes, bootstrapNode{r, key})
	}
	if len(nodes) == 0 {
		return nil, errors.New("expected a valid K3s cluster")
	}
	return nodes, nil
}

func (n bootstrapNode) ssh(ctx context.Context, s ClusterSpec, timeout time.Duration, input []byte, remote string) ([]byte, error) {
	return bootstrapRun(ctx, timeout, "ssh", input, "-F", "none", "-T",
		"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
		"-o", "StrictHostKeyChecking=yes", "-o", "GlobalKnownHostsFile=none",
		"-o", `UserKnownHostsFile="`+filepath.ToSlash(s.KnownHosts)+`"`,
		"-o", "VerifyHostKeyDNS=no", "-o", "UpdateHostKeys=no",
		"-o", "PreferredAuthentications=publickey", "-o", "IdentitiesOnly=yes",
		"-i", s.Identity, "-o", "IdentityFile=none", "-o", "CertificateFile=none",
		"-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no", "-o", "ForwardX11=no",
		"-o", "ProxyCommand=none", "-o", "ProxyJump=none", "-o", "PermitLocalCommand=no",
		"-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "ControlPersist=no",
		"-l", "ubuntu", "--", n.PublicIP, remote)
}

var (
	k3sDigest      = regexp.MustCompile(`^[a-f0-9]{64}$`)
	k3sServerToken = regexp.MustCompile(`^K10[a-f0-9]{64}::server:[A-Za-z0-9_-]{16,128}$`)
	k3sAgentToken  = regexp.MustCompile(`^K10[a-f0-9]{64}::node:[a-f0-9]{64}$`)
)

func releaseDigest(manifest []byte) (string, error) {
	var digest string
	for line := range strings.SplitSeq(string(manifest), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == "k3s" {
			if digest != "" || !k3sDigest.MatchString(fields[0]) {
				return "", errors.New("ambiguous or invalid K3s SHA-256")
			}
			digest = fields[0]
		}
	}
	if digest == "" {
		return "", errors.New("missing K3s binary SHA-256")
	}
	return digest, nil
}

func bootstrapK3s(ctx context.Context, s ClusterSpec, have ClusterResources) ([]byte, error) {
	nodes, err := bootstrapNodes(s, have)
	if err != nil {
		return nil, err
	}
	// Verify the entire set before changing the first machine. Repeat the
	// instance precondition under the installation lock on every write.
	for _, n := range nodes {
		probe := n.remote(s, k3sCheck, "30")
		if _, err := n.ssh(ctx, s, 45*time.Second, nil, probe); err != nil {
			return nil, fmt.Errorf("%s SSH preflight: verify each VM host key independently and add it to known_hosts, check ubuntu identity, sudo and VM metadata, then resume: %w", n.key, err)
		}
	}
	release := "https://github.com/k3s-io/k3s/releases/download/" + strings.ReplaceAll(s.Version, "+", "%2B")
	// Pin one official release digest across the fleet. Only download data,
	// never an installer, and verify both staged and previously installed files.
	manifest, err := nodes[0].ssh(ctx, s, time.Minute, nil,
		`/usr/bin/curl -qfsSL --proto =https --proto-redir =https --max-time 40 --max-filesize 1048576 `+release+`/sha256sum-amd64.txt`)
	if err != nil {
		return nil, fmt.Errorf("cannot fetch K3s release checksums; check release and GitHub access: %w", err)
	}
	digest, err := releaseDigest(manifest)
	if err != nil {
		return nil, err
	}
	var server, agent, config []byte
	for i, n := range nodes {
		var input []byte
		if i > 0 {
			if i < bootstrapServers(s) {
				input = append(input, server...)
				input = append(input, '\n')
			}
			input = append(input, agent...)
			input = append(input, '\n')
		}
		command := n.remote(s, k3sInstall, "420") + " " + strings.Join([]string{
			nodes[0].ID, nodes[0].PrivateIP, n.key, fmt.Sprint(s.HA), release, digest,
		}, " ")
		out, err := n.ssh(ctx, s, 8*time.Minute, input, command)
		if err != nil {
			return nil, fmt.Errorf("%s K3s bootstrap failed; check for an existing installation, download integrity and service readiness before resuming: %w", n.key, err)
		}
		if i == 0 {
			server, out, _ = bytes.Cut(out, []byte("\n"))
			agent, config, _ = bytes.Cut(out, []byte("\n"))
			if (s.HA && !k3sServerToken.Match(server)) || !k3sAgentToken.Match(agent) ||
				(s.HA && !bytes.Equal(server[:67], agent[:67])) || !bytes.HasPrefix(bytes.TrimSpace(config), []byte("{")) {
				return nil, errors.New("K3s did not provide secure join tokens and admin credentials")
			}
		}
	}
	return config, nil
}

// Only fixed source and validated, single-word identifiers reach the remote
// shell. Keep stdin exclusively for credential data, never shell source.
func (n bootstrapNode) remote(s ClusterSpec, script, seconds string) string {
	return "sudo -n /usr/bin/timeout -k 10 " + seconds + " /bin/bash -c '" + script +
		"' -- " + strings.Join([]string{n.ID, s.Folder, n.PrivateIP, n.PublicIP}, " ")
}

const k3sCheck = `
set -euo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
[[ $(uname -m) == x86_64 && -d /run/systemd/system ]]
command -v curl openssl sha256sum flock >/dev/null
metadata() {
    curl -qfsS --noproxy "*" --max-time 4 -H Metadata-Flavor:Google "http://169.254.169.254/computeMetadata/v1/instance/$1"
}
check_vm() {
    [[ $(metadata id) == "$1" && $(metadata vendor/folder-id) == "$2" ]]
    [[ $(metadata network-interfaces/0/ip) == "$3" && $(metadata network-interfaces/0/access-configs/0/external-ip) == "$4" ]]
}
check_vm "$@"
`

// Stage an entire immutable installation on the same filesystem and publish
// without clobbering. A lost SSH session after publication can resume linking
// and starting only the exact, stack-bound service. No restarts or upgrades.
const k3sInstall = k3sCheck + `
exec 9</opt
flock -n 9
check_vm "$@"
base=/opt/opendevops-k3s
unit=/etc/systemd/system/k3s.service
wants=/etc/systemd/system/multi-user.target.wants/k3s.service
release=$9
digest=${10}
role=${7%-*}
binding="$5 $1"
args="$role --node-ip=$3 --node-name=$7"
if [[ $role == server ]]; then
    args+=" --advertise-address=$3 --tls-san=$4 --write-kubeconfig-mode=0600 --agent-token-file=$base/agent"
fi
if [[ $7 == server-0 ]]; then
    if [[ $8 == true ]]; then args+=" --cluster-init"; fi
else
    args+=" --server=https://$6:6443 --token-file=$base/join"
    IFS= read -r join
    if [[ $role == server ]]; then
        IFS= read -r agent
        agent=${agent##*:}
    fi
fi
service() {
    cat <<EOF
# OpenDevOps $binding $release $digest
[Unit]
Description=OpenDevOps K3s
Wants=network-online.target
After=network-online.target
[Service]
Type=notify
KillMode=process
Delegate=yes
LimitNOFILE=1048576
TasksMax=infinity
TimeoutStartSec=240
Restart=always
RestartSec=5
ExecStartPre=-/sbin/modprobe br_netfilter
ExecStartPre=-/sbin/modprobe overlay
ExecStart=$base/k3s $args
[Install]
WantedBy=multi-user.target
EOF
}
absent() { [[ ! -e $1 && ! -L $1 ]]; }
verify() { printf "%s  %s\n" "$digest" "$1" | sha256sum -c --status -; }
for path in /usr/local/bin/k3s /usr/bin/k3s /etc/rancher/k3s/config.yaml* \
    /etc/systemd/system/k3s-agent.service* /etc/systemd/system/k3s.service.d \
    /usr/lib/systemd/system/k3s*.service* /run/systemd/system/k3s*.service*; do
    absent "$path"
done
if absent "$base"; then
    for path in "$unit" "$wants" /etc/rancher/k3s /var/lib/rancher/k3s /var/lib/kubelet /etc/kubernetes; do
        absent "$path"
    done
    stage=$(mktemp -d /opt/.opendevops-k3s.XXXXXXXX)
    cleanup() { rm -rf -- "$stage"; }
    trap cleanup EXIT
    curl -qfsSL --proto =https --proto-redir =https --max-time 150 --max-filesize 268435456 -o "$stage/k3s" "$release/k3s"
    verify "$stage/k3s"
    chmod 0700 "$stage/k3s"
    service >"$stage/k3s.service"
    if [[ $7 == server-0 ]]; then
        openssl rand -hex 32 >"$stage/agent"
    else
        printf "%s\n" "$join" >"$stage/join"
        if [[ $role == server ]]; then printf "%s\n" "$agent" >"$stage/agent"; fi
    fi
    mv -Tn "$stage" "$base"
    absent "$stage"
    trap - EXIT
fi
[[ ! -L $base && $(stat -c "%u:%a" "$base") == 0:700 ]]
[[ -f $base/k3s && ! -L $base/k3s && -f $base/k3s.service && ! -L $base/k3s.service ]]
service | cmp -s - "$base/k3s.service"
verify "$base/k3s"
if [[ $7 != server-0 ]]; then printf "%s\n" "$join" | cmp -s - "$base/join"; fi
if [[ $role == server ]]; then
    [[ ! -L $base/agent && $(stat -c "%u:%a" "$base/agent") == 0:600 ]]
    if [[ $7 != server-0 ]]; then printf "%s\n" "$agent" | cmp -s - "$base/agent"; fi
fi
for link in "$unit" "$wants"; do
    absent "$link" || [[ $(readlink "$link") == "$base/k3s.service" ]]
done
for link in "$unit" "$wants"; do
    if absent "$link"; then ln -sT "$base/k3s.service" "$link"; fi
done
if ! systemctl is-active --quiet k3s.service; then
    systemctl daemon-reload
    systemctl start k3s.service
fi
if [[ $role == server ]]; then
    until "$base/k3s" kubectl --request-timeout=5s get --raw=/readyz >/dev/null 2>&1; do sleep 3; done
fi
if [[ $7 == server-0 ]]; then
    data=/var/lib/rancher/k3s/server
    if [[ $8 == true ]]; then printf "%s\n" "$(<"$data/token")"; else printf "\n"; fi
    printf "%s\n" "$(<"$data/agent-token")"
    "$base/k3s" kubectl config view --minify --raw -o json
fi
`
