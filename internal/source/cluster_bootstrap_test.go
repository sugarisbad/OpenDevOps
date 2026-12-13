package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

const (
	fixtureView   = `{"clusters":[{"cluster":{"server":"https://203.0.113.8:443","certificate-authority-data":"Y2E="}}],"users":[{"user":{"client-certificate-data":"Y2VydA==","client-key-data":"a2V5","exec":{"command":"untrusted"}}}]}`
	fixtureWorker = `{"metadata":{"name":"agent-0"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`
	fixtureDNS    = `{"items":[{"ports":[{"port":53,"protocol":"UDP"}],"endpoints":[{"addresses":["10.42.0.4"],"conditions":{"ready":true}}]}]}`
)

// Use a single private copy of this test binary for all three tool overrides.
// The fake SSH server checks actual stdin and argv without recording secrets.
func init() {
	if filepath.Base(os.Args[0]) != "bootstrap-fixture.exe" {
		return
	}
	args := os.Args[1:]
	all := strings.Join(args, " ")
	check := func(ok bool) {
		if !ok {
			fmt.Fprintln(os.Stderr, "private diagnostic")
			fmt.Print("private output")
			os.Exit(23)
		}
	}
	check(os.Getenv("KUBECONFIG") == "" && os.Getenv("OPENAI_API_KEY") == "")
	switch args[0] {
	case "managed-kubernetes":
		check(strings.HasPrefix(all, "managed-kubernetes cluster get-credentials --profile dev --folder-id b1g01234567890123456 --id yc-cluster --external --kubeconfig "))
		path := args[slices.Index(args, "--kubeconfig")+1]
		check(!slices.Contains(args, "--force") && strings.HasPrefix(filepath.Base(filepath.Dir(path)), ".bootstrap-"))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		check(err == nil && f.Close() == nil)
	case "--kubeconfig":
		check(filepath.IsAbs(args[1]))
		switch {
		case strings.Contains(all, "config view --minify --raw"):
			fmt.Print(fixtureView)
		case strings.Contains(all, "get nodes"):
			fmt.Printf(`{"items":[%s]}`, fixtureWorker)
		case strings.Contains(all, "get endpointslices.discovery.k8s.io") && strings.Contains(all, "kubernetes.io/service-name=kube-dns"):
			fmt.Print(fixtureDNS)
		default:
			check(false)
		}
	case "-F":
		digest := strings.Repeat("a", 64)
		server := "K10" + digest + "::server:" + strings.Repeat("c", 32)
		agent := "K10" + digest + "::node:" + strings.Repeat("b", 64)
		check(!strings.Contains(all, server) && !strings.Contains(all, agent))
		check(slices.Contains(args, "StrictHostKeyChecking=yes") && slices.Contains(args, "GlobalKnownHostsFile=none") &&
			slices.Contains(args, "ubuntu") && slices.Contains(args, "IdentitiesOnly=yes") && strings.Contains(all, `UserKnownHostsFile="`))
		command := args[len(args)-1]
		input, err := io.ReadAll(os.Stdin)
		check(err == nil)
		switch {
		case strings.HasSuffix(command, "v1.34.3%2Bk3s1/sha256sum-amd64.txt"):
			fmt.Println(digest + "  k3s")
		case strings.Contains(command, "sha256sum -c"):
			check(strings.HasSuffix(command, digest) && strings.Contains(command, " 10.128.0.1 "))
			parts := strings.Fields(command)
			role := parts[len(parts)-4]
			switch {
			case role == "server-0":
				check(len(input) == 0)
				if parts[len(parts)-3] == "true" {
					fmt.Print(server)
				}
				fmt.Print("\n" + agent + "\n" + fixtureView)
			case strings.HasPrefix(role, "server-"):
				check(string(input) == server+"\n"+agent+"\n")
			case strings.HasPrefix(role, "agent-"):
				check(string(input) == agent+"\n")
			default:
				check(false)
			}
			f, err := os.OpenFile("installed", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			check(err == nil)
			fmt.Fprintln(f, role)
			check(f.Close() == nil)
		default:
			check(strings.Contains(command, "check_vm") && args[len(args)-2] != "192.0.2.99")
		}
	default:
		check(false)
	}
	os.Exit(0)
}

func bootstrapFixture(t *testing.T, mode string) (ClusterSpec, ClusterResources, string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA", "PATH", "KUBECONFIG", "OPENAI_API_KEY"} {
		t.Setenv(k, dir)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "bootstrap-fixture.exe")
	if err := os.WriteFile(path, data, 0700); err != nil {
		t.Fatal(err)
	}
	tools := config.ToolPaths{"yc": path, "kubectl": path, "ssh": path}
	if err := tools.Save(); err != nil {
		t.Fatal(err)
	}
	s := offlineClusterSpec(t, mode)
	have := ClusterResources{"cluster": {ID: "yc-cluster"}}
	if mode == "k3s" {
		for _, path := range []string{s.KnownHosts, s.Identity} {
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		for i, key := range strings.Fields("server-0 server-1 server-2 agent-0 agent-1 agent-2") {
			have[key] = ClusterResource{ID: "vm-" + key, PublicIP: fmt.Sprintf("192.0.2.%d", i+1), PrivateIP: fmt.Sprintf("10.128.0.%d", i+1)}
		}
	}
	return s, have, filepath.Join(dir, "stack config")
}

func TestBootstrapManagedAndVerify(t *testing.T) {
	s, have, path := bootstrapFixture(t, "managed")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for range 2 {
		if err := BootstrapCluster(ctx, s, have, path); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := stackConfig(path)
	if err != nil || !strings.Contains(cfg, `"--profile", "dev"`) || strings.Contains(cfg, "untrusted") || strings.Contains(cfg, "client-key-data") {
		t.Fatal("expected scoped YC exec credentials")
	}
	if err := VerifyCluster(ctx, s, path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("existing config"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := BootstrapCluster(ctx, s, have, path); !errors.Is(err, errStackConfig) {
		t.Fatal("unrelated kubeconfig accepted")
	}
	if after, err := stackConfig(path); err != nil || after != "existing config" {
		t.Fatal("unrelated kubeconfig changed")
	}
}

func TestBootstrapK3s(t *testing.T) {
	for _, ha := range []bool{false, true} {
		t.Run(fmt.Sprint(ha), func(t *testing.T) {
			s, have, path := bootstrapFixture(t, "k3s")
			want := "server-0 agent-0"
			if ha {
				s.HA, s.Workers = true, 3
				want = "server-0 server-1 server-2 agent-0 agent-1 agent-2"
			}
			if err := BootstrapCluster(t.Context(), s, have, path); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile("installed")
			if err != nil || strings.Join(strings.Fields(string(got)), " ") != want {
				t.Fatalf("unexpected installation order %q", got)
			}
			cfg, err := stackConfig(path)
			if err != nil || !strings.Contains(cfg, "https://192.0.2.1:6443") || !strings.Contains(cfg, "client-key-data: a2V5") || strings.Contains(cfg, "exec:") || strings.Contains(cfg, "K10") {
				t.Fatal("unexpected K3s kubeconfig")
			}
		})
	}
}

func TestBootstrapFailsClosed(t *testing.T) {
	s, have, path := bootstrapFixture(t, "k3s")
	worker := have["agent-0"]
	for _, r := range []ClusterResource{{}, have["server-0"], {ID: "vm;bad", PublicIP: worker.PublicIP, PrivateIP: worker.PrivateIP}, {ID: worker.ID, PublicIP: worker.PublicIP, PrivateIP: "8.8.8.8"}} {
		have["agent-0"] = r
		if _, err := bootstrapNodes(s, have); err == nil {
			t.Fatal("invalid node accepted")
		}
	}
	worker.PublicIP = "192.0.2.99"
	have["agent-0"] = worker
	err := BootstrapCluster(t.Context(), s, have, path)
	if err == nil || !strings.Contains(err.Error(), "known_hosts") || strings.Contains(err.Error(), "private") {
		t.Fatalf("expected safe host verification failure, got %v", err)
	}
	for _, file := range []string{"installed", path} {
		if _, err := os.Lstat(file); !os.IsNotExist(err) {
			t.Fatal("modified before verifying all hosts")
		}
	}
	for _, manifest := range []string{"bad  k3s", strings.Repeat("0", 64) + "  k3s-arm64", strings.Repeat(strings.Repeat("1", 64)+"  k3s\n", 2)} {
		if _, err := releaseDigest([]byte(manifest)); err == nil {
			t.Fatal("accepted invalid digest")
		}
	}
}

func TestBootstrapReadiness(t *testing.T) {
	s := offlineClusterSpec(t, "k3s")
	server := strings.Replace(fixtureWorker, `"name":"agent-0"`, `"name":"server-0","labels":{"node-role.kubernetes.io/control-plane":"true"}`, 1)
	nodes := `{"items":[` + server + `,` + fixtureWorker + `]}`
	if !bootstrapNodesReady(s, []byte(nodes)) || !bootstrapDNSReady([]byte(fixtureDNS)) {
		t.Fatal("healthy cluster rejected")
	}
	for _, bad := range []string{strings.Replace(nodes, "True", "False", 1), strings.Replace(nodes, "Ready", "Other", 1), strings.Replace(nodes, "agent-0", "server-0", 1), strings.Replace(nodes, "control-plane", "other", 1), `{"items":[` + server + `]}`} {
		if bootstrapNodesReady(s, []byte(bad)) {
			t.Fatal("accepted unhealthy or incorrect topology")
		}
	}
	for _, bad := range []string{strings.Replace(fixtureDNS, "true", "false", 1), strings.Replace(fixtureDNS, "53", "54", 1), strings.Replace(fixtureDNS, "UDP", "TCP", 1), `{"items":[]}`} {
		if bootstrapDNSReady([]byte(bad)) {
			t.Fatal("accepted unhealthy DNS")
		}
	}
}
