package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestSSHPreviewUsesOnlyFlags(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	scope := []string{"plan", "--ssh-host", "host.example.org", "--ssh-user", "monitor",
		"--known-hosts", filepath.Join(dir, "not read yet"), "--identity", filepath.Join(dir, "private-key"),
		"--ssh-port", "2222", "--service", "web.service"}
	const request = "Проверь службу other.service и диск на чужом сервере"
	out, _ := compatRun(t, append(scope, request), "", 0)
	if strings.Count(out, "monitor@host.example.org:2222") != 2 || !strings.Contains(out, "web.service") ||
		strings.Contains(out, "other.service") || strings.Contains(out, "private-key") || strings.Contains(out, "pressure") {
		t.Fatal(out)
	}
	_, prompts := compatRun(t, append(scope, "--run", request), "no\n", 2)
	if !strings.Contains(prompts, "cancelled before collection") {
		t.Fatal(prompts)
	}
	for _, invalid := range [][]string{
		{"--service", "web.service;reboot"}, {"--ssh-user", "root"}, {"--ssh-host", "-v"},
		{"--known-hosts", ""}, {"--identity", ""}, {"--ssh-port", "0"},
		{"--linux-snapshots", "missing"}, {"--cloud-snapshots", "missing"}, {"--snapshots", "missing"},
	} {
		args := append(slices.Clone(scope), invalid...)
		out, prompts = compatRun(t, append(args, "--run", request), "", 2)
		if strings.Contains(prompts, "Type yes") || strings.Contains(out+prompts, "reboot") {
			t.Fatal(out, prompts)
		}
	}
}

func TestLinuxPartialAndRedacted(t *testing.T) {
	isolatedConfig(t)
	dir := t.TempDir()
	for file, data := range map[string]string{
		"service.txt":  "LoadState=loaded\nActiveState=inactive\n",
		"pressure.txt": "synthetic-private\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, prompts := compatRun(t, []string{"plan", "--linux-snapshots", dir, "--run", "--json", "--ask", "Explain",
		"--fail-on-finding", "Check Linux"}, "yes\n", 2)
	var report taskReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Linux) != 1 || report.Linux[0].ActiveState != "inactive" ||
		len(report.Findings) != 1 || report.Findings[0].ID != "LNX001" || report.Advice != nil ||
		!strings.Contains(prompts, "2 of 3 checks failed") || strings.Contains(out+prompts, "synthetic-private") {
		t.Fatal(out, prompts, err)
	}
}

func TestLinuxAgentScopeAndHistory(t *testing.T) {
	path := isolatedConfig(t)
	scope := planner.Options{SSH: source.SSHScope{Host: "host.example.org", Port: 22, User: "monitor",
		KnownHosts: filepath.Join(t.TempDir(), "known_hosts"), Identity: filepath.Join(t.TempDir(), "id")}}
	checks := availableChecks(scope, nil)
	if slices.Contains(checks, planner.Service) || !slices.Contains(checks, planner.Disk) || !slices.Contains(checks, planner.Pressure) {
		t.Fatal("only disk and pressure are available without --service", checks)
	}
	var out, prompts strings.Builder
	c := chat{out: &out, prompts: &prompts, reader: bufio.NewReader(strings.NewReader("yes\n")),
		opts: planner.Options{LinuxSnapshots: "../../examples/linux/incident"}}
	c.ttl = session.DefaultTTL
	c.decide = func(_ context.Context, input string, available []planner.Kind, _ bool) (advisor.Decision, error) {
		if strings.Contains(input, "synthetic-private") || strings.Contains(input, "examples") || strings.Contains(input, "avg60") {
			t.Fatal("raw Linux evidence or path in agent observations")
		}
		if len(available) > 0 {
			if !slices.Equal(available, []planner.Kind{planner.Service, planner.Disk, planner.Pressure}) {
				t.Fatal(available)
			}
			return advisor.Decision{Checks: available}, nil
		}
		if !strings.Contains(input, "LNX003") {
			t.Fatal(input)
		}
		return advisor.Decision{Advice: advisor.Advice{Text: "Check service dependencies."}}, nil
	}
	if err := c.investigate(t.Context(), "Investigate the host"); err != nil {
		t.Fatal(err)
	}
	if err := c.save(); err != nil {
		t.Fatal(err)
	}
	id := savedID(t, out.String())
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "sessions", id+".json"))
	if err != nil || strings.Contains(string(data), "examples") || strings.Contains(string(data), "synthetic-private") ||
		strings.Contains(string(data), "avg60") || !strings.Contains(string(data), "LNX002") {
		t.Fatal("expected redacted Linux history", err)
	}
	_, msg := compatRun(t, []string{"chat", "--resume", id, "/rerun"}, "", 2)
	if !strings.Contains(msg, "--ssh-host") || strings.Contains(msg, "Type yes") {
		t.Fatal(msg)
	}
	diff, msg := compatRun(t, []string{"chat", "--resume", id, "--linux-snapshots", "../../examples/linux/healthy", "/rerun"}, "yes\n", 0)
	if strings.Count(diff, ": 1 -> 0") != 3 || strings.Count(msg, "Type yes") != 1 {
		t.Fatal(diff, msg)
	}
}
