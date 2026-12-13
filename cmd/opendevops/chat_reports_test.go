package main

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runChatReport(t *testing.T, action, input string) (string, string, error) {
	t.Helper()
	var out, prompts strings.Builder
	c := chat{
		reader:  bufio.NewReader(strings.NewReader(input + "/exit\n")),
		out:     &out,
		prompts: &prompts,
	}
	err := c.reportAction(t.Context(), action)
	if next, readErr := c.reader.ReadString('\n'); readErr != nil || next != "/exit\n" {
		t.Fatalf("%s left the wrong next turn: %q, %v; prompts: %s", action, next, readErr, prompts.String())
	}
	return out.String(), prompts.String(), err
}

func TestChatReportFiles(t *testing.T) {
	for _, tc := range []struct{ action, input, want string }{
		{"ci", "../../examples/ci/failed.json", "GitHub Actions | 4 jobs"},
		{"checklist", "v2.1.0\nfile\n../../examples/deployment.diff", "## Release checklist for v2.1.0"},
		{"review", "file\n../../examples/deployment.diff", "IMG001"},
		{"diagnose", "../../examples/rollout.log", "POD002"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			out, prompts, err := runChatReport(t, tc.action, tc.input+"\nyes\n")
			if err != nil || !strings.Contains(out, tc.want) {
				t.Fatal(err, out, prompts)
			}
		})
	}
}

func TestChatReportLiteralFileName(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	const name = "--source=docker --json"
	if err := os.WriteFile(name, []byte("ImagePullBackOff\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out, prompts, err := runChatReport(t, "diagnose", name+"\nyes\n")
	if err != nil || !strings.Contains(out, "OpenDevOps diagnose | 1 findings") {
		t.Fatal(err, out, prompts)
	}
}

func TestChatReportRejectsInvalidInputsBeforeConfirmation(t *testing.T) {
	for _, tc := range []struct{ action, input string }{
		{"ci", " - \n"}, {"diagnose", "-\n"}, {"review", "file\n-\n"},
		{"checklist", "v2.1.0\nfile\n-\n"}, {"fix", ".\nmain\n-\n"},
		{"review", "--staged\n"}, {"review", "base\n\n"}, {"checklist", "v2.1.0\nstaged\n"},
		{"fix", ".\nmain\nDockerfile\n1\n\n"}, {"diagnose --source=docker", ""},
	} {
		out, prompts, err := runChatReport(t, tc.action, tc.input)
		if err == nil || out != "" {
			t.Errorf("%s unexpectedly accepted %q: %s %s", tc.action, tc.input, out, prompts)
		}
	}
}

func TestChatReportDeclineBeforeCollection(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	digest := "sha256:" + strings.Repeat("a", 64)
	for _, tc := range []struct{ action, input, scope string }{
		{"ci", "missing.json", "missing.json"},
		{"diagnose", "missing.log", "missing.log"},
		{"review", "staged", "staged Git changes"},
		{"review", "head", "against HEAD"},
		{"review", "base\norigin/main", "origin/main"},
		{"checklist", "v2.1.0\nbase\nmain", "main"},
		{"fix", ".\nmain\nDockerfile\n1\n" + digest + "\nexample/project", "example/project"},
	} {
		out, prompts, err := runChatReport(t, tc.action, tc.input+"\nno\n")
		if err == nil || out != "" || !strings.Contains(prompts, tc.scope) || strings.Contains(prompts, "opendevops:") {
			t.Errorf("%s: %v %s %s", tc.action, err, out, prompts)
		}
	}
	if _, err := os.Stat(filepath.Dir(cfg)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("declined publication reached audit: %v", err)
	}
}

func TestChatFixUsesCLIValidation(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	repo := t.TempDir()
	digest := "sha256:" + strings.Repeat("a", 64)
	for _, tc := range []struct{ digest, destination, want string }{
		{"latest", "", "expected sha256:"},
		{digest, "--patch", "expected a GitHub.com repository"},
		{digest, "", "fix repository must be the root"},
	} {
		input := repo + "\nmain\nDockerfile\n1\n" + tc.digest + "\n" + tc.destination + "\nyes\n"
		out, prompts, err := runChatReport(t, "fix", input)
		if err == nil || out != "" || !strings.Contains(prompts, tc.want) {
			t.Fatal(err, out, prompts)
		}
	}
}
