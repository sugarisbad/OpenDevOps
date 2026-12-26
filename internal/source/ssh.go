package source

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SSHScope pins the destination, account, trust store and identity for a check.
type SSHScope struct {
	Host, User, KnownHosts, Identity, Service string
	Port                                      int
}

var (
	sshUser      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)
	sshDNSLabel  = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	sshNumeric   = regexp.MustCompile(`(?i)^(?:[0-9]+|0x[0-9a-f]+)$`)
	sshDrive     = regexp.MustCompile(`^[A-Za-z]:$`)
	sshLocalPath = regexp.MustCompile(`^[\p{L}\p{N}._ /@,+()=~-]+$`)
	sshService   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*\.service$`)
)

func validSSHHost(host string) bool {
	if len(host) > 253 {
		return false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Zone() == ""
	}
	// Some resolvers interpret bare numbers, hex and shortened dotted
	// addresses as IPv4. Only accept IP literals parsed above.
	numeric := true
	for label := range strings.SplitSeq(host, ".") {
		if !sshDNSLabel.MatchString(label) {
			return false
		}
		numeric = numeric && sshNumeric.MatchString(label)
	}
	return !numeric
}

func validSSHPath(path string) bool {
	// OpenSSH expands leading ~, % tokens and ${variables} without a shell.
	// Interior tildes are literal, including Windows short names like RUNNER~1.
	path = filepath.ToSlash(path)
	if strings.HasPrefix(path, "//") || strings.HasPrefix(path, "-") || strings.HasPrefix(path, "~") ||
		strings.TrimSpace(path) != path || strings.EqualFold(path, "none") {
		return false
	}
	if volume := filepath.VolumeName(path); volume != "" {
		if !sshDrive.MatchString(volume) || !filepath.IsAbs(path) {
			return false
		}
		path = path[len(volume):]
	}
	return sshLocalPath.MatchString(path)
}

// ValidateService accepts only a single literal systemd service unit.
func ValidateService(service string) error {
	if len(service) > 128 || !sshService.MatchString(service) || strings.Contains(service, "..") {
		return errors.New("expected a simple unit name ending in .service (at most 128 characters)")
	}
	return nil
}

// Validate performs no filesystem, executable or network lookups.
func (s SSHScope) Validate(kind string) error {
	_, err := s.command(kind)
	return err
}

func (s SSHScope) command(kind string) (string, error) {
	if !validSSHHost(s.Host) || s.Port < 1 || s.Port > 65535 {
		return "", errors.New("SSH requires a DNS hostname or IP address and a port from 1 to 65535")
	}
	if !sshUser.MatchString(s.User) || strings.EqualFold(s.User, "root") {
		return "", errors.New("SSH requires an explicit non-root user")
	}
	if !validSSHPath(s.KnownHosts) || !validSSHPath(s.Identity) {
		return "", errors.New("SSH requires literal local known_hosts and identity file paths")
	}
	switch kind {
	case "service":
		if err := ValidateService(s.Service); err != nil {
			return "", err
		}
		return "LC_ALL=C /usr/bin/systemctl show --no-pager --property=LoadState,ActiveState -- " + s.Service, nil
	case "disk":
		return "LC_ALL=C /usr/bin/df -Pk /", nil
	case "memory":
		return "LC_ALL=C /usr/bin/grep -E '^(MemTotal|MemAvailable):' /proc/meminfo", nil
	case "certificate":
		if !runtimeName.MatchString(s.Service) || strings.Contains(s.Service, "..") || !(strings.HasSuffix(s.Service, ".pem") || strings.HasSuffix(s.Service, ".crt")) {
			return "", errors.New("expected a certificate basename")
		}
		return "LC_ALL=C /usr/bin/openssl x509 -noout -enddate -in /etc/ssl/certs/" + s.Service, nil
	case "pressure":
		return "LC_ALL=C /usr/bin/grep -H '^some ' /proc/pressure/cpu /proc/pressure/memory /proc/pressure/io", nil
	default:
		return "", errors.New("unsupported SSH check")
	}
}

func sshEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "HOME", "USER", "PATH", "TMP", "TEMP", "TMPDIR", "SSH_AUTH_SOCK",
			"SYSTEMROOT", "WINDIR", "USERPROFILE", "PROGRAMDATA", "USERNAME", "HOMEDRIVE", "HOMEPATH":
			return false
		}
		return true
	})
}

// SSH runs one fixed read-only command after approval. Keep local paths,
// command arguments and remote diagnostics out of errors.
func SSH(ctx context.Context, kind string, s SSHScope) (string, error) {
	remote, err := s.command(kind)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for _, path := range []string{s.KnownHosts, s.Identity} {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return "", errors.New("SSH known_hosts and identity files must exist and be regular files")
		}
	}
	tool, err := executable("ssh")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, tool, "-F", "none", "-n", "-T",
		"-o", "BatchMode=yes", "-o", "ConnectTimeout=5",
		"-o", "StrictHostKeyChecking=yes", "-o", "GlobalKnownHostsFile=none",
		// -o is parsed as ssh_config: quote the path inside this single argument.
		"-o", `UserKnownHostsFile="`+filepath.ToSlash(s.KnownHosts)+`"`,
		"-o", "VerifyHostKeyDNS=no", "-o", "UpdateHostKeys=no",
		"-o", "PreferredAuthentications=publickey", "-o", "PasswordAuthentication=no",
		"-o", "KbdInteractiveAuthentication=no", "-o", "IdentitiesOnly=yes",
		// Suppress default identities even if -i becomes inaccessible after Stat.
		"-i", s.Identity, "-o", "IdentityFile=none", "-o", "CertificateFile=none",
		"-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no", "-o", "ForwardX11=no",
		"-o", "ProxyCommand=none", "-o", "ProxyJump=none", "-o", "PermitLocalCommand=no",
		"-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "ControlPersist=no",
		"-l", s.User, "-p", strconv.Itoa(s.Port), "--", s.Host, remote)
	cmd.Env = sshEnv()
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if stdout.overflow || stderr.overflow {
		return "", errors.New("SSH output exceeds 2 MiB")
	}
	if err != nil {
		return "", errors.New("cannot run SSH check; verify the host key, identity and read permissions")
	}
	return stdout.data.String(), nil
}
