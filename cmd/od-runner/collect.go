package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type limited struct{ buf bytes.Buffer }

func (w *limited) Write(b []byte) (int, error) {
	if w.buf.Len()+len(b) > 1<<20 {
		return 0, agentwire.ErrRefused
	}
	return w.buf.Write(b)
}

// A fresh cwd and an explicit environment avoid user plug-ins, proxy settings and discovered configs.
func collect(ctx context.Context, k string) (*agentwire.Snapshot, error) {
	return collectScoped(ctx, k, "")
}
func collectScoped(ctx context.Context, k, target string) (*agentwire.Snapshot, error) {
	deny := agentwire.ErrRefused
	if target != "" && !(k == "compose" && localName.MatchString(target) || k == "systemd" && regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,80}[.]service$").MatchString(target)) {
		return nil, deny
	}
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return nil, deny
	}
	dir, e := os.MkdirTemp("", "od-probe-")
	if e != nil {
		return nil, deny
	}
	defer os.RemoveAll(dir)
	env := []string{"HOME=" + dir, "PATH=/usr/local/bin:/usr/bin:/bin", "CHECKPOINT_DISABLE=1", "LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
	var name string
	var args []string
	switch k {
	case "deployment", "helm":
		raw, e := os.ReadFile("od-kind.json")
		if e != nil || len(raw) > 65536 {
			return nil, deny
		}
		var c struct {
			Clusters []struct{ Cluster map[string]string }
			Users    []struct{ User map[string]string }
		}
		if json.Unmarshal(raw, &c) != nil || len(c.Clusters) != 1 || len(c.Users) != 1 {
			return nil, deny
		}
		a, u := c.Clusters[0].Cluster, c.Users[0].User
		if len(a) != 2 || len(u) != 2 || !regexp.MustCompile("^https://127[.]0[.]0[.]1:[0-9]{4,5}$").MatchString(a["server"]) || a["certificate-authority-data"] == "" || u["client-certificate-data"] == "" || u["client-key-data"] == "" {
			return nil, deny
		}
		// Reconstruct rather than inherit exec credentials, plugin extensions or other contexts.
		config, _ := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "Config", "current-context": "lab", "clusters": []any{map[string]any{"name": "lab", "cluster": a}}, "users": []any{map[string]any{"name": "lab", "user": u}}, "contexts": []any{map[string]any{"name": "lab", "context": map[string]string{"cluster": "lab", "user": "lab"}}}})
		if os.WriteFile(filepath.Join(dir, "kube"), config, 0600) != nil {
			return nil, deny
		}
		env = append(env, "KUBECONFIG="+filepath.Join(dir, "kube"))
		name = "kubectl"
		args = strings.Fields("get deployment web -n od-lab -o json")
		if k == "helm" {
			name = "helm"
			args = strings.Fields("list -n od-lab --all --filter ^web$ -o json")
		}
	case "compose":
		name = "docker"
		args = strings.Fields("compose -p odlab ps --all --format json")
		if target != "" {
			args[2] = target
			env = append(env, "DOCKER_HOST=unix:///var/run/docker.sock")
		}
	case "systemd":
		name = "systemctl"
		args = strings.Fields("list-units --type=service --all --output=json --no-pager")
		if target != "" {
			args = append(args, "--", target)
		}
	case "ansible":
		name = "ansible-playbook"
		args = []string{"--check", "-i", "localhost,", "probe.yml"}
		env = append(env, "ANSIBLE_STDOUT_CALLBACK=ansible.posix.json", "ANSIBLE_NOCOLOR=1")
		if os.WriteFile(filepath.Join(dir, "probe.yml"), []byte("- hosts: localhost\n  connection: local\n  gather_facts: false\n  tasks:\n    - name: local probe\n      ansible.builtin.ping: {}\n"), 0600) != nil {
			return nil, deny
		}
	case "terraform", "opentofu":
		// Provider execution permitted only in the isolated 3.1 lab with independently pinned inputs.
		if os.Getenv("OD_LOCAL_LAB") != "disposable-only" || !offline() {
			return nil, deny
		}
		tool := "terraform"
		if k == "opentofu" {
			tool = "tofu"
		}
		name, _ = filepath.Abs(tool)
		plan, err := os.ReadFile("approved.bin")
		if err != nil || len(plan) > 4<<20 || fmt.Sprintf("%x", sha256.Sum256(plan)) != os.Getenv("OD_PLAN_SHA") {
			return nil, deny
		}
		exe, err := os.ReadFile(name)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(exe)) != os.Getenv("OD_TOOL_SHA") {
			return nil, deny
		}
		args = []string{"show", "-json", "approved.bin"}
		env = append(env, "TF_CLI_CONFIG_FILE="+filepath.Join(filepath.Dir(name), "tools.rc"))
	default:
		return nil, deny
	}
	if !filepath.IsAbs(name) {
		for _, base := range []string{"/opt/od-tools/bin", "/usr/local/bin", "/usr/bin"} {
			path := filepath.Join(base, name)
			if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0022 == 0 {
				name = path
				break
			}
		}
		if !filepath.IsAbs(name) {
			return nil, deny
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	if k == "terraform" || k == "opentofu" {
		cmd.Dir = filepath.Dir(name)
	}
	out := new(limited)
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		if status, ok := err.(*exec.ExitError); ok {
			fmt.Fprintln(os.Stderr, "probe exit code", status.ExitCode())
		}
		return nil, deny
	}
	b := bytes.TrimSpace(out.buf.Bytes())
	if k == "compose" && len(b) > 0 && b[0] == '{' {
		b = append(append([]byte("["), bytes.ReplaceAll(b, []byte("\n"), []byte(","))...), ']')
	}
	if target != "" {
		var rows []struct{ Project, Unit string }
		if json.Unmarshal(b, &rows) != nil || len(rows) == 0 {
			return nil, deny
		}
		for _, r := range rows {
			if k == "systemd" && r.Unit != target || k == "compose" && r.Project != target {
				return nil, deny
			}
		}
	}
	return agentwire.ParseSnapshot(k, b)
}
func offline() bool {
	d, e := os.ReadDir("/sys/class/net")
	return e == nil && len(d) == 1 && d[0].Name() == "lo"
}
