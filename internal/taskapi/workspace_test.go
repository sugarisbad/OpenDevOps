package taskapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceScopeAndRecheck(t *testing.T) {
	s := newBroker(t)
	var scope struct {
		Workspace struct {
			Project         string
			Sources, Memory bool
		}
	}
	history := func(key string) {
		t.Helper()
		if err := json.Unmarshal([]byte(call(t, s, key, "history", "[]", 200)), &scope); err != nil || scope.Workspace.Project != "demo" {
			t.Fatal("scope missing")
		}
	}
	history(operator)
	if scope.Workspace.Sources || scope.Workspace.Memory {
		t.Fatal("unconfigured sources")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s.projects["demo"].buildRoot = root
	history(viewer)
	if scope.Workspace.Sources {
		t.Fatal("viewer gained evidence")
	}
	history(operator)
	if !scope.Workspace.Sources {
		t.Fatal("operator missing sources")
	}
	for _, op := range []string{"sre", "investigate", "trace", "report", "incidents"} {
		for _, key := range []string{viewer, runner, other} {
			call(t, s, key, op, "[]", 403)
		}
		call(t, s, operator, op, `["../second"]`, 403)
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("CrashLoopBackOff CANARY"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	inspect := func() investigationView {
		t.Helper()
		body := call(t, s, operator, "investigate", "[]", 200)
		var v investigationView
		if json.Unmarshal([]byte(body), &v) != nil || strings.Contains(body, "CANARY") || v.SnapshotAt.IsZero() {
			t.Fatal("invalid or unredacted evidence")
		}
		return v
	}
	if inspect().Input {
		t.Fatal("missing input reported present")
	}
	write("incident.log")
	if v := inspect(); !v.Input || v.Follow || v.Next != "provide_followup_log" {
		t.Fatal("missing followup")
	}
	write("followup.log")
	if v := inspect(); !v.Follow || v.State != "persistent" {
		t.Fatal("recheck failed")
	}
	if err := os.Remove(filepath.Join(dir, "followup.log")); err != nil {
		t.Fatal(err)
	}
	if inspect().Follow {
		t.Fatal("stale followup retained")
	}
	r := request(s, operator, "history", "[]", nonce(s))
	r.Header.Set("Origin", "https://app.opsmith.ru")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" || strings.Contains(w.Body.String(), "demo") {
		t.Fatal("cross-origin response")
	}
}
