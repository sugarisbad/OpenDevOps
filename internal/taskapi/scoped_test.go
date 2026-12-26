package taskapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoundPlan(t *testing.T) {
	approver := strings.Repeat("e", 64)
	config := "demo operator " + digest(operator) + " alice\ndemo approver " + digest(approver) + " bob\ndemo runner " + digest(runner) + " bot"
	if _, e := New("localhost", false, strings.NewReader(strings.ReplaceAll(config, "bob", "alice"))); e == nil {
		t.Fatal("shared identity")
	}
	s, e := New("localhost", false, strings.NewReader(config))
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile("../../examples/iac/risk.json")
	if e != nil {
		t.Fatal(e)
	}
	state := digest("state")
	h, e := PlanFingerprint("demo", "lab", state, b)
	if e != nil {
		t.Fatal(e)
	}
	body := `["iac-plan","` + h + `"]`
	call(t, s, operator, "submit", body, 403)
	j, e := s.attach(filepath.Join(t.TempDir(), "audit"), true)
	if e != nil {
		t.Fatal(e)
	}
	defer j.close()
	srv := httptest.NewUnstartedServer(s)
	s.host = srv.Listener.Addr().String()
	srv.Start()
	defer srv.Close()
	var job Task
	if json.Unmarshal([]byte(call(t, s, operator, "submit", body, 200)), &job) != nil || job.Actor != "alice" {
		t.Fatal("owner")
	}
	call(t, s, approver, "approve", `["`+job.ID+`","iac-plan","`+h+`","alice"]`, 200)
	run := func(target, sha string, raw []byte, want string) {
		got, e := RunScoped(context.Background(), srv.URL, "demo", "iac-plan", "", runner, bytes.NewReader(raw), "", "", true, target, sha)
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}
	run("wrong", state, b, "idle")
	run("lab", digest("new"), b, "idle")
	run("lab", state, append(bytes.Clone(b), ' '), "idle")
	snapshot := filepath.Join(t.TempDir(), "lab.tfstate")
	if os.WriteFile(snapshot, []byte("new"), 0600) != nil {
		t.Fatal("fixture")
	}
	checked := func() (string, error) {
		return RunBound(context.Background(), srv.URL, "demo", "iac-plan", "", runner, bytes.NewReader(b), "", "", true, "lab", state, snapshot)
	}
	if _, err := checked(); err == nil {
		t.Fatal("stale state accepted")
	}
	if os.WriteFile(snapshot, []byte("state"), 0600) != nil {
		t.Fatal("fixture")
	}
	if got, err := checked(); err != nil || got != "blocked" {
		t.Fatal(got, err)
	}
	run("lab", state, b, "idle")
	if !strings.Contains(call(t, s, operator, "history", "[]", 200), "bob") {
		t.Fatal("audit identity")
	}
}
