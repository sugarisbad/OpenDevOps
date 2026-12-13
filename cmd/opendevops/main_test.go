package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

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
