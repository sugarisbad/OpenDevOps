package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

func TestChatScalePreview(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	for _, q := range []string{"Увеличь количество реплик до трёх", "Scale the deployment in prod to 3 replicas", "/do scale"} {
		out, prompts := compatRun(t, []string{"chat", "--provider", "offline", q}, "lab\nstaging\ncheckout\n2\n4\nterraform\nno\n", 2)
		if out != "" || !strings.Contains(prompts, `Context "lab" | Deployment staging/checkout | desired replicas: 2 -> 4`) || strings.Contains(prompts, "prod") || strings.Contains(prompts, "Type approve") {
			t.Fatal(out, prompts)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cfg), "changes.jsonl")); !os.IsNotExist(err) {
		t.Fatal("preview opened audit")
	}
	for _, scope := range []string{"--snapshots", "--cloud-snapshots", "--linux-snapshots"} {
		for _, q := range []string{"Scale the deployment", "Fix the Dockerfile", "Provision a cluster", "Удали кластер", "/do destroy"} {
			_, prompt := compatRun(t, []string{"chat", "--provider", "offline", scope, "missing", q}, "yes\n", 2)
			if !strings.Contains(prompt, "changes are disabled") || strings.Contains(prompt, "Type yes") {
				t.Fatal(prompt)
			}
		}
	}
}

func TestChatWorkflowReplay(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	args := strings.Fields("chat --provider offline --namespace staging --snapshots ../../examples/rollout --linux-snapshots ../../examples/linux/incident")
	_, denied := compatRun(t, append(args, "Review staged changes"), "staged\nyes\n", 2)
	if !strings.Contains(denied, "live Git is disabled") {
		t.Fatal(denied)
	}
	out, prompts := compatRun(t, args, "Разбери инцидент\ncheckout\n2\n3\npods,events,releases\nyes\nRun a team investigation\npods,events,disk\nyes\n/exit\n", 0)
	if !strings.Contains(out, "Incident | diagnosed") || !strings.Contains(out, "HELM001") || !strings.Contains(out, "LNX002") || strings.Count(prompts, "Type yes") != 2 || strings.Contains(prompts, "remediate") {
		t.Fatal(out, prompts)
	}
	for _, checks := range []string{"pods", "pods,events,disk", "pods,events,events", "pods,events,scale"} {
		out, prompts = compatRun(t, append(args, "Investigate an incident"), "checkout\n2\n3\n"+checks+"\nyes\n", 2)
		if out != "" || strings.Contains(prompts, "Type yes") {
			t.Fatal(out, prompts)
		}
	}
}

func TestChatWorkflowModel(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte("private-")) {
			t.Error("model saw parameters")
		}
		var request struct{ Tools []json.RawMessage }
		if json.Unmarshal(body, &request) != nil {
			t.Error("bad request")
		}
		if len(request.Tools) > 0 {
			if len(request.Tools) != 2 || !bytes.Contains(request.Tools[1], []byte("start_workflow")) {
				t.Error("missing dialog schema")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"start_workflow","arguments":{"name":"scale"}}}]}}]}`)
		} else {
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"[\"workflow:scale\"]"}}]}`)
		}
	}))
	defer server.Close()
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
	t.Setenv("OPENDEVOPS_LOCAL_URL", server.URL+"/v1")
	for _, q := range []string{"Could we change capacity?", "/agent Could we change capacity?"} {
		args := []string{"chat", "--provider", "local", q}
		_, prompt := compatRun(t, args, "no\n", 2)
		if !strings.Contains(prompt, "Model suggests") || strings.Contains(prompt, "Kubernetes context") {
			t.Fatal(prompt)
		}
		_, prompt = compatRun(t, args, "yes\nprivate-context\nprivate-ns\nprivate-app\n2\n3\n\nno\n", 2)
		if !strings.Contains(prompt, "private-ns/private-app") || strings.Contains(prompt, "Type approve") {
			t.Fatal(prompt)
		}
	}
	if calls.Load() != 4 {
		t.Fatal("unexpected follow-up calls", calls.Load())
	}
}

func TestChatWorkflowApprovalReader(t *testing.T) {
	for _, prefix := range []string{"approve ", " approve ", "yes ", "approve  "} {
		id := strings.Repeat("a", 64)
		c := chat{reader: bufio.NewReader(strings.NewReader("yes\n" + prefix + id + "\r\n/exit\n")), prompts: io.Discard}
		in := c.input(t.Context())
		if !confirmed(t.Context(), in) || (readApproval(t.Context(), in, io.Discard) == id) != (prefix == "approve ") {
			t.Fatal(prefix)
		}
		if next, err := c.read(t.Context(), ""); next != "/exit" || err != nil {
			t.Fatal("lost next turn")
		}
	}
}

func TestChatNoWorkflowEscalation(t *testing.T) {
	c := chat{reader: bufio.NewReader(strings.NewReader("yes\nyes\n")), out: io.Discard, prompts: io.Discard, opts: planner.Options{Snapshots: "../../examples/rollout", Namespace: "staging"}}
	c.decide = func(_ context.Context, _ string, _ []planner.Kind, first bool) (advisor.Decision, error) {
		if first {
			return advisor.Decision{Checks: []planner.Kind{planner.Releases}}, nil
		}
		return advisor.Decision{Workflow: "provider"}, nil
	}
	if err := c.investigate(t.Context(), "Inspect Helm"); err == nil || !strings.Contains(err.Error(), "unexpected workflow") {
		t.Fatal(err)
	}
}
