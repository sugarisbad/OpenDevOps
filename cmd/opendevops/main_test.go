package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPlanCLI(t *testing.T) {
	args := []string{"plan", "--json", "--namespace", "staging", "--snapshots", "../../examples/rollout"}
	for _, tc := range []struct {
		name    string
		execute bool
		answer  string
		code    int
	}{
		{"preview", false, "", 0}, {"decline", true, "no\n", 2}, {"closed stdin", true, "", 2}, {"confirm", true, "yes\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			flags := append([]string{}, args...)
			if tc.execute {
				flags = append(flags, "--run")
			}
			code := run(t.Context(), append(flags, "Why did the rollout fail?"), strings.NewReader(tc.answer), &out, &stderr)
			if code != tc.code {
				t.Fatalf("%d: %s", code, stderr.String())
			}
			if code != 0 {
				if out.Len() != 0 || !strings.Contains(stderr.String(), "cancelled before collection") {
					t.Fatal("expected cancellation before collection")
				}
				return
			}
			var r taskReport
			if err := json.Unmarshal(out.Bytes(), &r); err != nil {
				t.Fatal(err)
			}
			if len(r.Steps) != 3 {
				t.Fatalf("%+v", r.Steps)
			}
			if !tc.execute {
				if len(r.Evidence) != 0 || r.Steps[0].Status != "planned" || stderr.Len() != 0 {
					t.Fatal("preview was not read-only")
				}
				return
			}
			if len(r.Evidence) != 1 || r.Evidence[0].Revision != "12" || r.Evidence[0].Warnings[0] != "BackOff" || !strings.Contains(out.String(), "OOMKilled") {
				t.Fatalf("missing evidence: %s", out.String())
			}
		})
	}
}

func TestTerraformDoesNotPrintValues(t *testing.T) {
	raw := `{"format_version":"1.2","resource_changes":[{"address":"private-name","change":{"actions":["update"],"after":{"value":"private-data"}}}]}`
	var out, stderr bytes.Buffer
	status := run(t.Context(), []string{"terraform", "--file", "-", "--json"}, strings.NewReader(raw), &out, &stderr)
	if status != 0 || strings.Contains(out.String(), "private") || !strings.Contains(out.String(), `"update":1`) {
		t.Fatalf("%d %s %s", status, out.String(), stderr.String())
	}
}

func TestCLI(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	for _, tc := range []struct {
		name  string
		args  []string
		input string
		code  int
		count int
	}{
		{"exit gate", []string{"review", "--file", "../../examples/deployment.diff", "--fail-on-finding"}, "", 1, 2},
		{"incident", []string{"diagnose", "--file", "../../examples/rollout.log"}, "", 0, 2},
		{"healthy", []string{"diagnose", "--file", "-", "--fail-on-finding"}, "Exited (0)", 0, 0},
		{"keep local findings", []string{"diagnose", "--file", "-", "--ask", "Explain"}, "OOMKilled", 2, 1},
		{"invalid patch", []string{"review", "--file", "-"}, "plain log", 2, -1},
		{"conflicting options", []string{"review", "--base", "main", "--staged"}, "", 2, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := run(t.Context(), append(tc.args, "--json"), strings.NewReader(tc.input), &out, &stderr)
			if code != tc.code || (code == 2 && stderr.Len() == 0) {
				t.Fatalf("exit %d: %s", code, stderr.String())
			}
			if tc.count >= 0 {
				var r report
				if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Findings == nil || len(r.Findings) != tc.count {
					t.Fatalf("output: %s", out.String())
				}
			}
		})
	}
}
