package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var bootstrapResourceID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// CheckClusterTools is a local preflight. An empty known_hosts is valid here:
// the operator can verify the new VMs' keys after creation and resume.
func CheckClusterTools(s ClusterSpec) error {
	if err := s.Validate(); err != nil {
		return err
	}
	tools := []string{"yc", "kubectl"}
	if s.Mode == "k3s" {
		for _, path := range []string{s.Identity, s.KnownHosts} {
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				return errors.New("SSH identity and known_hosts must be existing regular files; known_hosts may start empty")
			}
		}
		tools = append(tools, "ssh")
	}
	for _, tool := range tools {
		if _, err := bootstrapTool(tool); err != nil {
			return err
		}
	}
	return nil
}

func bootstrapTool(name string) (string, error) {
	path, err := executable(name)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
		return "", fmt.Errorf("cluster provisioning requires a native %s executable", name)
	}
	return path, nil
}

func bootstrapEnv(name string) []string {
	if name == "ssh" {
		return sshEnv()
	}
	if name == "kubectl" {
		return inventoryEnv("kubectl")
	}
	return inventoryEnv("yandex")
}

// Credentials can be present in either stream, including on failure. Only
// return stdout to the parser; never propagate diagnostics or command lines.
func bootstrapRun(ctx context.Context, timeout time.Duration, name string, input []byte, args ...string) ([]byte, error) {
	path, err := bootstrapTool(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = bootstrapEnv(name)
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = bytes.NewReader(input)
	var out buffer
	cmd.Stdout = &out
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || out.overflow {
		return nil, fmt.Errorf("%s failed or exceeded its output limit", name)
	}
	return out.data.Bytes(), nil
}

var errStackConfig = errors.New("expected a dedicated absolute private stack kubeconfig; refusing to replace an existing or changed file")

func stackConfig(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") || filepath.Clean(path) != path {
		return "", errStackConfig
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return "", errStackConfig
	}
	data, err := ReadSnapshot(filepath.Dir(path), filepath.Base(path))
	if err != nil || data == "" {
		return "", errStackConfig
	}
	return data, nil
}

// BootstrapCluster installs K3s or obtains external managed credentials in a
// fresh private directory. Publish atomically without replacing even a racing
// destination. An exact match is an idempotent resume.
func BootstrapCluster(ctx context.Context, s ClusterSpec, have ClusterResources, kubeconfig string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := stackConfig(kubeconfig)
	if err != nil {
		return err
	}
	id := have["cluster"].ID
	if s.Mode == "k3s" {
		id = have["server-0"].ID
	}
	if !bootstrapResourceID.MatchString(id) {
		return errors.New("missing or invalid Yandex cluster resource ID")
	}
	key := fmt.Sprintf("opendevops-%x", sha256.Sum256([]byte(s.Mode+":"+s.Folder+":"+id)))
	header := "# " + key + "\n"
	if current != "" && !strings.HasPrefix(current, header) {
		return errStackConfig
	}
	if err := CheckClusterTools(s); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(kubeconfig), ".bootstrap-*")
	if err != nil {
		return errors.New("cannot stage credentials in the stack directory")
	}
	defer os.RemoveAll(dir)
	var raw []byte
	if s.Mode == "managed" {
		raw, err = managedCredentials(ctx, s, id, filepath.Join(dir, "yc"))
	} else {
		raw, err = bootstrapK3s(ctx, s, have)
	}
	if err != nil {
		return err
	}
	data, err := renderStackConfig(s, key, have["server-0"].PublicIP, raw)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	staged := filepath.Join(dir, "config")
	if err := os.WriteFile(staged, []byte(header+data), 0600); err != nil {
		return errors.New("cannot stage private kubeconfig")
	}
	if err := os.Link(staged, kubeconfig); err != nil {
		if existing, readErr := stackConfig(kubeconfig); readErr != nil || existing != header+data {
			return errStackConfig
		}
	}
	return nil
}

func managedCredentials(ctx context.Context, s ClusterSpec, id, path string) ([]byte, error) {
	_, err := bootstrapRun(ctx, time.Minute, "yc", nil, "managed-kubernetes", "cluster", "get-credentials",
		"--profile", s.Profile, "--folder-id", s.Folder, "--id", id, "--external", "--kubeconfig", path,
		"--no-pager", "--no-browser", "--no-cli-auto-prompt")
	if err != nil {
		return nil, fmt.Errorf("cannot retrieve managed external credentials: %w", err)
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("yc did not produce a separate kubeconfig")
	}
	return bootstrapRun(ctx, 15*time.Second, "kubectl", nil, "--kubeconfig", path, "config", "view", "--minify", "--raw", "-o", "json")
}

// Import only inline TLS data. A remote kubeconfig must never choose a local
// credential plugin, file, proxy or endpoint. Pin YC token refresh to the
// selected executable and profile, even if the active YC profile later changes.
func renderStackConfig(s ClusterSpec, key, publicIP string, raw []byte) (string, error) {
	var view struct {
		Clusters []struct {
			Cluster struct {
				Server string
				CA     []byte `json:"certificate-authority-data"`
			}
		}
		Users []struct {
			User struct {
				Cert []byte `json:"client-certificate-data"`
				Key  []byte `json:"client-key-data"`
			}
		}
	}
	invalid := errors.New("invalid or incomplete cluster credentials")
	if json.Unmarshal(raw, &view) != nil || len(view.Clusters) != 1 || len(view.Clusters[0].Cluster.CA) == 0 {
		return "", invalid
	}
	cluster := view.Clusters[0].Cluster
	encode := base64.StdEncoding.EncodeToString
	server := "https://" + publicIP + ":6443"
	var auth string
	if s.Mode == "managed" {
		yc, err := bootstrapTool("yc")
		if err != nil {
			return "", err
		}
		server = cluster.Server
		host, ok := strings.CutPrefix(server, "https://")
		if !ok || !bootstrapPublicIP(strings.TrimSuffix(host, ":443")) {
			return "", invalid
		}
		auth = fmt.Sprintf(`    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      interactiveMode: Never
      command: %q
      args: ["managed-kubernetes", "create-token", "--profile", %q, "--folder-id", %q, "--no-browser", "--no-cli-auto-prompt"]
`, yc, s.Profile, s.Folder)
	} else {
		if len(view.Users) != 1 || len(view.Users[0].User.Cert) == 0 || len(view.Users[0].User.Key) == 0 {
			return "", invalid
		}
		user := view.Users[0].User
		auth = fmt.Sprintf("    client-certificate-data: %s\n    client-key-data: %s\n", encode(user.Cert), encode(user.Key))
	}
	return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %[1]s
contexts:
- name: %[1]s
  context:
    cluster: %[1]s
    user: %[1]s
clusters:
- name: %[1]s
  cluster:
    server: %[2]s
    certificate-authority-data: %[3]s
users:
- name: %[1]s
  user:
%[4]s`, key, server, encode(cluster.CA), auth), nil
}

func bootstrapPublicIP(value string) bool {
	ip, err := netip.ParseAddr(value)
	return err == nil && ip.Is4() && ip.IsGlobalUnicast() && !ip.IsPrivate() && ip.As4()[0] != 0 && ip.As4()[0] < 240
}
