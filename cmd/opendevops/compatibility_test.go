package main

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

// The v0.5.0 CLI is a minimum contract for v1.x. Exercise the parser and
// dispatch directly so additional commands, flags and help prose are harmless.
func TestCLICompatibilityV1(t *testing.T) {
	isolatedConfig(t)
	keyring.MockInit()
	t.Setenv("PATH", t.TempDir())

	t.Run("aliases", func(t *testing.T) {
		word := regexp.MustCompile(`[a-zA-Z0-9-]+`)
		for _, alias := range []string{"", "help", "-h", "--help"} {
			out, _ := compatRun(t, strings.Fields(alias), "", 0)
			words := word.FindAllString(out, -1)
			for _, name := range strings.Fields("setup plan team incident mcp change scale fix terraform opentofu ansible gitops check-api review ci checklist diagnose version") {
				if !slices.Contains(words, name) {
					t.Errorf("%q: missing command %q", alias, name)
				}
			}
		}
		semver := regexp.MustCompile(`\bv?\d+\.\d+\.\d+\b`)
		canonical, _ := compatRun(t, []string{"version"}, "", 0)
		alias, _ := compatRun(t, []string{"--version"}, "", 0)
		if v := semver.FindString(canonical); v == "" || semver.FindString(alias) != v {
			t.Errorf("missing or inconsistent version: %q, %q", canonical, alias)
		}
	})

	// Put live-only options before help: unknown flags fail parsing, but
	// accepted flags never reach Git, a cluster, or the change runner.
	for _, command := range []string{
		"setup", "change", "change scale --run", "fix", "plan", "team", "incident", "mcp",
		"review --staged", "review --base main", "checklist --base main",
		"diagnose --source docker", "diagnose --source kubernetes --namespace staging",
		"diagnose --source helm --namespace staging", "ci",
		"terraform", "opentofu", "ansible", "gitops --context lab",
	} {
		t.Run("help/"+command, func(t *testing.T) {
			for _, alias := range []string{"--help", "-h"} {
				out, stderr := compatRun(t, append(strings.Fields(command), alias), "", 0)
				if strings.TrimSpace(out+stderr) == "" {
					t.Errorf("%s returned empty help", alias)
				}
			}
		})
	}

	t.Run("credentials", func(t *testing.T) {
		compatRun(t, []string{"setup"}, "", 2) // no terminal
		compatRun(t, []string{"setup", "--status"}, "", 0)
		compatRun(t, []string{"setup", "--remove-key"}, "", 0)
		_, stderr := compatRun(t, []string{"check-api"}, "", 2)
		if !strings.Contains(stderr, "OPENAI_API_KEY") {
			t.Errorf("expected a missing credential diagnostic, got %q", stderr)
		}
	})

	const root = "../../examples/"
	for _, tc := range []struct {
		command string
		file    string
		gate    int
	}{
		{"review", "deployment.diff", 1},
		{"diagnose", "rollout.log", 1},
		{"ci", "ci/failed.json", 1},
		{"ci", "ci/healthy.json", 0},
		{"terraform", "iac/terraform.json", 0},
		{"terraform --compare " + root + "iac/opentofu-drift.json", "iac/terraform.json", 1},
		{"opentofu", "iac/opentofu.json", 0},
		{"ansible", "ansible/failed.json", 1},
		{"gitops --kind argocd --namespace staging --name checkout", "gitops/argocd-drift.json", 1},
		{"gitops --kind flux --namespace staging --name checkout", "gitops/flux-healthy.json", 0},
		{"gitops --kind helmrelease --namespace staging --name checkout", "gitops/helmrelease-stale.json", 1},
	} {
		t.Run("report/"+tc.command+"/"+tc.file, func(t *testing.T) {
			data, err := os.ReadFile(root + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			args := strings.Fields(tc.command)
			compatRun(t, append(args, "--file", root+tc.file), "", 0)
			gated := append(args, "--file", "-", "--json", "--fail-on-finding")
			compatRun(t, gated, string(data), tc.gate)
			switch args[0] {
			case "review", "diagnose", "ci":
				// Missing credentials override the gate but preserve local output.
				compatRun(t, append(gated, "--ask", "Explain"), string(data), 2)
			}
		})
	}

	t.Run("automation", func(t *testing.T) {
		out, _ := compatRun(t, []string{"review", "--file", root + "deployment.diff", "--github", "--fail-on-finding"}, "", 1)
		if !strings.HasPrefix(out, "::warning ") {
			t.Errorf("missing GitHub annotation: %q", out)
		}
		compatRun(t, []string{"checklist", "--version", "v1.2.3", "--file", root + "deployment.diff", "--json"}, "", 0)
	})

	t.Run("plan", func(t *testing.T) {
		compatRun(t, []string{"plan", "--context", "lab", "--namespace", "staging", "--name", "checkout", "Check Git and Argo CD"}, "", 0)
		flags := []string{"plan", "--snapshots", root + "rollout", "--namespace", "staging", "--run", "--json"}
		const request = "Check the rollout"
		out, _ := compatRun(t, append(flags, request), "no\n", 2)
		if out != "" {
			t.Errorf("declined plan emitted a report: %s", out)
		}
		compatRun(t, append(flags, request), "yes\n", 0)
		compatRun(t, append(flags, "--fail-on-finding", request), "yes\n", 1)
		compatRun(t, append(flags, "--ask", "Explain", request), "yes\n", 2)

		// An invalid Terraform input must not suppress the independent Ansible
		// findings. Partial collection takes precedence over the findings gate.
		partial := []string{"plan", "--terraform", root + "ci/failed.json", "--opentofu", root + "iac/opentofu.json",
			"--ansible", root + "ansible/failed.json", "--run", "--fail-on-finding", "Compare Terraform and OpenTofu and check Ansible"}
		out, _ = compatRun(t, partial, "yes\n", 2)
		if !strings.Contains(out, "ANS001") {
			t.Errorf("partial plan lost completed findings: %s", out)
		}
	})

	t.Run("change", func(t *testing.T) {
		args := []string{"change", "scale", "--context", "lab", "--namespace", "staging", "--name", "checkout", "--from", "2", "--to", "3"}
		compatRun(t, args, "", 0)
		compatRun(t, append(args, "--dry-run", "--json"), "", 0)
		compatRun(t, append(args, "--dry-run", "--run"), "", 2)
	})

	t.Run("errors", func(t *testing.T) {
		compatRun(t, []string{"unknown-command"}, "", 2)
		compatRun(t, []string{"review", "--staged", "--base", "main"}, "", 2)
		compatRun(t, []string{"ci", "--file", "-", "--fail-on-finding"}, "{", 2)
	})
}

func compatRun(t *testing.T, args []string, input string, want int) (string, string) {
	t.Helper()
	var out, stderr strings.Builder
	got := run(t.Context(), args, strings.NewReader(input), &out, &stderr)
	if got != want || (got == 2 && stderr.Len() == 0) {
		t.Fatalf("%q: want exit %d, got %d; stdout=%q stderr=%q", args, want, got, out.String(), stderr.String())
	}
	help := slices.Contains(args, "--help") || slices.Contains(args, "-h")
	if !help && (got != 2 || slices.Contains(args, "--ask")) {
		if out.Len() == 0 || (slices.Contains(args, "--json") && !json.Valid([]byte(out.String()))) {
			t.Fatalf("%q: missing or invalid stdout: %q", args, out.String())
		}
	}
	return out.String(), stderr.String()
}
