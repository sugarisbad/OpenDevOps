package taskapi

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// CI-only bridge. The native harnesses own state, preflight and read-back.
// Only bounded evidence tuples and result fingerprints cross the pipes.
type adapterPipe struct {
	t        *testing.T
	commands []*exec.Cmd
	input    io.WriteCloser
	output   *bufio.Scanner
	expected []string
}

func platformAdapters(t *testing.T) *adapterPipe {
	t.Helper()
	root := os.Getenv("GITHUB_WORKSPACE")
	if !filepath.IsAbs(root) || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		t.Fatal("CI only")
	}
	ctx, stop := context.WithTimeout(t.Context(), 6*time.Minute)
	t.Cleanup(stop)
	p := &adapterPipe{t: t}
	add := func(cmd *exec.Cmd) {
		cmd.Dir = root
		cmd.Env = []string{"OD_PANEL_REQUIRED=1"}
		for _, k := range []string{"PATH", "LANG", "HOME", "TMPDIR", "OBSERVE_TEST_DIR", "KUBECONFIG", "OD_TEST_PROBE", "OD_FRAME_DIR", "GITHUB_ACTIONS", "RUNNER_ENVIRONMENT", "RUNNER_ARCH", "XDG_CONFIG_HOME"} {
			if v, ok := os.LookupEnv(k); ok {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
		}
		cmd.Stderr = os.Stderr
		p.commands = append(p.commands, cmd)
	}
	if os.Getenv("OD_TEST_PROBE") == "disposable-only" {
		add(exec.CommandContext(ctx, "python3.12", "-u", "scripts/test_kind_probe.py"))
		p.expected = []string{"kubernetes", "kubernetes", "helm", "helm", "compose", "compose"}
	} else {
		d := os.Getenv("OD_IAC_DIR")
		if !filepath.IsAbs(d) || !strings.HasPrefix(d, os.Getenv("RUNNER_TEMP")+"/locked.") || filepath.Clean(d) != d {
			t.Fatal("missing isolated plans")
		}
		add(exec.CommandContext(ctx, "docker", "run", "--rm", "-i", "--network", "none", "--read-only", "--user", "65532:65532", "--security-opt", "no-new-privileges", "--cap-drop", "ALL", "--pids-limit", "128", "--memory", "2g", "--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=900m", "--env", "OD_LOCAL_LAB=disposable-only", "--env", "OD_PANEL_REQUIRED=1", "-v", d+":/lab:ro", "python:3.13-slim-trixie", "python", "-Bu", "/lab/check.py"))
		add(exec.CommandContext(ctx, "python3", "-u", "scripts/test-ssh.py"))
		p.expected = []string{"terraform", "terraform", "tofu", "tofu", "ssh"}
	}
	return p
}
func (p *adapterPipe) next() string {
	for len(p.commands) > 0 {
		c := p.commands[0]
		if p.output == nil {
			var e error
			p.input, e = c.StdinPipe()
			if e != nil {
				p.t.Fatal("pipe")
			}
			out, e := c.StdoutPipe()
			if e != nil || c.Start() != nil {
				p.t.Fatal("start isolated adapter")
			}
			p.output = bufio.NewScanner(out)
		}
		for p.output.Scan() {
			line := p.output.Text()
			if strings.HasPrefix(line, "OD_REQUEST ") {
				raw := strings.TrimPrefix(line, "OD_REQUEST ")
				view := DispatchPlan([]byte(raw))
				if view == nil || len(p.expected) == 0 {
					p.t.Fatal("unexpected adapter")
				}
				kind := view.Adapter
				if kind == "" {
					kind = "kubernetes"
				}
				if kind != p.expected[0] {
					p.t.Fatal("wrong adapter order", kind)
				}
				p.expected = p.expected[1:]
				return raw
			}
		}
		if p.output.Err() != nil || c.Wait() != nil {
			p.t.Fatal("isolated adapter failed")
		}
		p.commands = p.commands[1:]
		p.output = nil
	}
	if len(p.expected) > 0 {
		p.t.Fatal("missing integration")
	}
	return "done"
}
func (p *adapterPipe) run() string {
	io.WriteString(p.input, "authorized\n")
	for p.output.Scan() {
		if s, ok := strings.CutPrefix(p.output.Text(), "OD_RESULT "); ok && tokenPattern.MatchString(s) {
			return s
		}
	}
	p.t.Fatal("missing read-back")
	return ""
}
