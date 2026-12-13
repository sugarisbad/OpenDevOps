package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

func TestAgentInvestigation(t *testing.T) {
	isolatedConfig(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct{ Content string }
			Tools    []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Messages) != 2 {
			t.Error("expected a fresh tool request")
			w.WriteHeader(400)
			return
		}
		input := request.Messages[1].Content
		for _, private := range []string{"staging", "examples", "checkout", "137", "BackOff", "revision"} {
			if strings.Contains(input, private) {
				t.Error("local evidence in model request:", private)
			}
		}
		var args string
		n := calls.Add(1)
		if (n < 3 && len(request.Tools) != 1) || (n == 3 && len(request.Tools) != 0) {
			t.Error("expected tools only while uncollected checks remain in scope")
		}
		switch n {
		case 1:
			args = `{"checks":["releases"]}`
		case 2:
			if !strings.Contains(input, "HELM001") || strings.Contains(input, "POD003") {
				t.Error("expected the first observation only")
			}
			args = `{"checks":["pods","events"]}`
		case 3:
			if !strings.Contains(input, "HELM001") || !strings.Contains(input, "POD003") {
				t.Error("missing cumulative evidence")
			}
			io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Compare memory limits."}}],"usage":{"prompt_tokens":12,"completion_tokens":6}}`)
			return
		default:
			t.Error("continued after final answer")
			return
		}
		fmt.Fprintf(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"inspect","arguments":%q}}]}}],"usage":{"prompt_tokens":10,"completion_tokens":3}}`, args)
	}))
	defer server.Close()
	t.Setenv("OPENDEVOPS_PROVIDER", "local")
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
	t.Setenv("OPENDEVOPS_LOCAL_URL", server.URL+"/v1")
	args := []string{"chat", "--snapshots", "../../examples/rollout", "--namespace", "staging"}
	const question = "Investigate the failed Helm release"
	baseline, _ := compatRun(t, append(args, "--provider", "offline", question), "yes\n", 0)
	if !strings.Contains(baseline, "HELM001") || strings.Contains(baseline, "POD003") || calls.Load() != 0 {
		t.Fatal("expected a single Helm check without model calls:", baseline)
	}
	out, prompts := compatRun(t, append(args, "--save", "--agent", question), "yes\nyes\n", 0)
	if calls.Load() != 3 || strings.Count(prompts, "Type yes") != 2 ||
		!strings.Contains(out, "POD003") || !strings.Contains(out, "HELM001") ||
		!strings.Contains(out, "Compare memory limits.") || !strings.Contains(out, "32 input / 12 output") {
		t.Fatal(out, prompts)
	}
	shown, _ := compatRun(t, []string{"sessions", "show", savedID(t, out)}, "", 0)
	if !strings.Contains(shown, "HELM001 x1") || !strings.Contains(shown, "POD003 x1") ||
		strings.Contains(shown, "Compare memory limits.") || !strings.Contains(shown, "[releases pods events]") {
		t.Fatal(shown)
	}
	calls.Store(0)
	out, prompts = compatRun(t, append(args, "--save"), "/agent "+question+"\nyes\nno\n/history\n/exit\n", 0)
	if calls.Load() != 2 || !strings.Contains(out, "HELM001") || strings.Contains(out, "POD003") ||
		!strings.Contains(prompts, "cancelled") || !strings.Contains(out, "No completed investigations.") || strings.Contains(out, "Saved session") {
		t.Fatal("decline was not honored:", out, prompts)
	}
}

func TestAgentBounds(t *testing.T) {
	isolatedConfig(t)
	for _, tc := range []struct {
		name    string
		batches [][]planner.Kind
		input   string
		want    string
		prompts int
	}{
		{"duplicate in batch", [][]planner.Kind{{planner.Pods, planner.Pods}}, "", "repeated", 0},
		{"repeat", [][]planner.Kind{{planner.Pods}, {planner.Pods}}, "yes\n", "repeated", 1},
		{"unknown", [][]planner.Kind{{planner.Pods, "patch"}}, "", "unknown", 0},
		{"live outside snapshots", [][]planner.Kind{{planner.Docker}}, "yes\n", "scope", 0},
		{"unattached file", [][]planner.Kind{{planner.OpenTofu}}, "yes\n", "scope", 0},
		{"unattached telemetry", [][]planner.Kind{{planner.Loki}}, "yes\n", "scope", 0},
		{"unattached cloud", [][]planner.Kind{{planner.VK}}, "yes\n", "scope", 0},
		{"unattached SSH", [][]planner.Kind{{planner.Disk}}, "yes\n", "scope", 0},
		{"failed source", [][]planner.Kind{{planner.Ansible}}, "yes\n", "incomplete", 1},
		{"no fourth batch", [][]planner.Kind{{planner.Pods}, {planner.Releases}, {planner.Terraform}, {planner.Ansible}},
			"yes\nyes\nyes\n", "final answer", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var prompts strings.Builder
			c := chat{out: io.Discard, prompts: &prompts, reader: bufio.NewReader(strings.NewReader(tc.input)),
				opts: planner.Options{Snapshots: "../../examples/rollout", Namespace: "staging", TerraformFile: "../../examples/terraform.json", AnsibleFile: "missing.json"}}
			calls := 0
			c.decide = func(_ context.Context, _ string, available []planner.Kind) (advisor.Decision, error) {
				if calls >= len(tc.batches) || (len(available) == 0) != (calls == 3) {
					return advisor.Decision{}, errors.New("unexpected decision")
				}
				calls++
				return advisor.Decision{Checks: tc.batches[calls-1]}, nil
			}
			err := c.investigate(t.Context(), "Investigate")
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Count(prompts.String(), "Type yes") != tc.prompts {
				t.Fatal(err, prompts.String())
			}
		})
	}
}
