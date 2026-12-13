package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/team"
)

func TestTeamConflictAndPrivateModelCalls(t *testing.T) {
	dir := t.TempDir()
	isolatedConfig(t)
	for _, name := range []string{"pods", "events", "releases", "prometheus", "loki"} {
		b, err := os.ReadFile("../../examples/rollout/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if name == "releases" {
			b = []byte(strings.Replace(string(b), `"failed"`, `"deployed"`, 1))
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := make(chan string, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls <- string(b)
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"private-answer"}}]}`)
	}))
	defer server.Close()
	t.Setenv("OPENDEVOPS_LOCAL_URL", server.URL+"/v1")
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
	args := []string{"team", "--snapshots", dir, "--namespace", "staging", "--until", "2026-01-15T12:15:00Z", "--allow", "pods,events,releases,prometheus,loki", "--budget", "5", "--run", "--json", "--fail-on-finding", "--provider", "local", "--ask", "Что проверить?", "Проверь деплой, Prometheus и Loki private-request"}
	out, prompt := compatRun(t, args, "yes\n", 1)
	var report teamReport
	if json.Unmarshal([]byte(out), &report) != nil || report.Coordination == nil || report.Coordination.DeployedWithSymptoms != 1 || report.Coordination.CorrelatedPods != 1 || len(report.Advice) != 2 || len(calls) != 2 || !strings.Contains(prompt, "5/5") {
		t.Fatal(out, prompt)
	}
	first, second := <-calls, <-calls
	if !strings.Contains(first, "POD001") || strings.Contains(first, "OBS001") || strings.Contains(second, "POD001") || !strings.Contains(second, "OBS001") {
		t.Fatal(first, second)
	}
	for _, secret := range []string{"checkout", "staging", "private-request", "synthetic-private", "private-answer", filepath.Base(filepath.Dir(dir))} {
		if strings.Contains(first+second, secret) || (secret != "private-answer" && strings.Contains(out, secret)) {
			t.Fatal("unnecessary disclosure:", secret)
		}
	}
	if err := os.Remove(filepath.Join(dir, "pods.json")); err != nil {
		t.Fatal(err)
	}
	out, _ = compatRun(t, args, "yes\n", 2)
	if !strings.Contains(out, "incomplete") || !strings.Contains(out, "OBS001") || strings.Contains(out, "POD001") || len(calls) != 0 {
		t.Fatal(out)
	}
}

func TestTeamBeforeCollection(t *testing.T) {
	base := []string{"team", "--json", "--snapshots", "missing", "--allow", "pods,events,releases"}
	out, _ := compatRun(t, append(base, "Check rollout"), "", 0)
	if !strings.Contains(out, `"status":"preview"`) || strings.Contains(out, "missing") {
		t.Fatal(out)
	}
	for _, flags := range [][]string{{"--budget", "2", "Check rollout"}, {"Check AWS"}, {"--allow", "aws", "Check AWS"}, {"--budget", "33", "Check rollout"}} {
		if out, prompt := compatRun(t, append(base, append([]string{"--run"}, flags...)...), "yes\n", 2); out != "" || strings.Contains(prompt, "Type yes") {
			t.Fatal(out, prompt)
		}
	}
	if out, prompt := compatRun(t, append(base, "--run", "Check rollout"), "no\n", 2); out != "" || !strings.Contains(prompt, "cancelled before collection") {
		t.Fatal(out, prompt)
	}
}

func TestMCPRejectsLiveAndImplicitScopes(t *testing.T) {
	for _, flags := range [][]string{
		{"--allow", "pods", "--snapshots", "dir"}, {"--serve"}, {"--serve", "--allow", "git"},
		{"--serve", "--allow", "pods"}, {"--serve", "--allow", "events", "--snapshots", "dir"},
		{"--serve", "--allow", "pods", "--context", "lab"}, {"--serve", "--allow", "docker"},
		{"--serve", "--allow", "service", "--ssh-host", "lab"}, {"--serve", "--allow", "azure"},
		{"--serve", "--allow", "loki", "--snapshots", "dir"}, {"--serve", "--allow", "terraform", "--terraform", "-"},
	} {
		if out, _ := compatRun(t, append([]string{"mcp"}, flags...), "", 2); out != "" {
			t.Fatal(out)
		}
	}
}

func TestReplayReservationAndIsolation(t *testing.T) {
	o := planner.Options{Namespace: "staging", Snapshots: "../../examples/rollout", TerraformFile: "../../examples/terraform.json", AnsibleFile: "missing"}
	scopes := map[string]team.Assignment{
		"inspect_rollout":        {Role: team.Rollout, Checks: []planner.Kind{planner.Pods, planner.Events}},
		"inspect_infrastructure": {Role: team.Infrastructure, Checks: []planner.Kind{planner.Ansible, planner.Terraform}},
	}
	call := replayHandler(o, scopes, 3)
	denied := func(ctx context.Context, tool string, checks ...string) {
		t.Helper()
		if out, err := call(ctx, tool, checks); err == nil || out != "" || strings.Contains(err.Error(), "missing") {
			t.Fatal(tool, checks, out, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	denied(ctx, "inspect_rollout", "pods")
	denied(t.Context(), "inspect_rollout", "events")
	denied(t.Context(), "inspect_rollout", "terraform")
	denied(t.Context(), "inspect_rollout", "releases")
	denied(t.Context(), "inspect_infrastructure", "ansible")
	out, err := call(t.Context(), "inspect_rollout", []string{"pods", "events"})
	if err != nil || !strings.Contains(out, "POD001") || strings.Contains(out, "checkout") {
		t.Fatal(out, err)
	}
	denied(t.Context(), "inspect_infrastructure", "terraform")
	call = replayHandler(o, scopes, 32)
	for i := 0; i < 16; i++ {
		if _, err := call(t.Context(), "inspect_infrastructure", []string{"terraform"}); err != nil {
			t.Fatal(i, err)
		}
	}
	denied(t.Context(), "inspect_rollout", "pods")
}
