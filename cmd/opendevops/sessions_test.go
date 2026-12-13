package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
)

func savedID(t *testing.T, output string) string {
	t.Helper()
	matches := regexp.MustCompile(`Saved session ([0-9a-f]{16})\b`).FindAllStringSubmatch(output, -1)
	if len(matches) != 1 {
		t.Fatal("expected exactly one new session:", output)
	}
	return matches[0][1]
}

func TestSessionRestartAndCompare(t *testing.T) {
	path := isolatedConfig(t)
	dir := filepath.Join(filepath.Dir(path), "sessions")
	args := []string{"chat", "--namespace", "staging", "--snapshots", "../../examples/rollout"}
	compatRun(t, args, "Check Helm\nyes\n/history\n/exit\n", 0)
	compatRun(t, append(args, "--save", "Check Helm"), "no\n", 2)
	compatRun(t, append(args, "--save"), "Check Helm\nyes\n/clear\n/exit\n", 0)
	compatRun(t, []string{"sessions", "list"}, "", 0)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("read-only or cancelled chat created storage")
	}
	out, _ := compatRun(t, append(args, "--save", "--ttl", "2h"), "Check Helm private-message\nyes\n/save\n/exit\n", 0)
	id := savedID(t, out)
	store, err := sessionStore()
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Load(id)
	if err != nil || len(first.History) != 1 || first.Expires.Sub(first.Created) != 2*time.Hour || first.History[0].Counts["HELM001"] != 1 {
		t.Fatal(first, err)
	}
	out, prompts := compatRun(t, []string{"chat", "--resume", id, "/rerun"}, "\n", 2)
	if !strings.Contains(prompts, "Kubernetes context") || strings.Contains(out+prompts, "staging") {
		t.Fatal("resumed without asking for a new target:", out, prompts)
	}
	current := t.TempDir()
	if err := os.WriteFile(filepath.Join(current, "releases.json"), []byte(`[]`), 0600); err != nil {
		t.Fatal(err)
	}
	out, prompts = compatRun(t, []string{"chat", "--save", "--snapshots", current, "--resume", id, "/rerun"}, "yes\n", 0)
	if !strings.Contains(out, "HELM001: 1 -> 0") || strings.Count(prompts, "Type yes") != 1 {
		t.Fatal(out, prompts)
	}
	next := savedID(t, out)
	updated, err := store.Load(next)
	if next == id || err != nil || len(updated.History) != 2 || len(updated.History[1].Counts) != 0 {
		t.Fatal(updated, err)
	}
	compatRun(t, []string{"sessions", "delete", next}, "", 0)
	original, err := store.Load(id)
	if err != nil || len(original.History) != 1 || !original.Expires.Equal(first.Expires) {
		t.Fatal("original snapshot changed:", original, err)
	}
	out, prompts = compatRun(t, args, "Check Helm\nyes\n/resume "+id+"\n/clear\n/resume "+id+"\n/history\n/exit\n", 0)
	if !strings.Contains(prompts, "/save or /clear") || strings.Count(out, "Resumed session") != 1 || !strings.Contains(out, "HELM001 x1") {
		t.Fatal(out, prompts)
	}
}

func TestSessionHistoricalAdvice(t *testing.T) {
	isolatedConfig(t)
	out, _ := compatRun(t, []string{"chat", "--save", "--snapshots", "../../examples/rollout", "--namespace", "staging"},
		"Check Helm\nyes\nCheck pods private-request\nyes\n/exit\n", 0)
	id := savedID(t, out)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		n := calls.Add(1)
		for _, private := range []string{id, "private-request", "checkout", "staging", "examples", "HELM001", "OOMKilled"} {
			if strings.Contains(string(body), private) {
				t.Error("unexpected historical data:", private)
			}
		}
		for _, expected := range []string{"Historical findings", "POD003 Container exceeded available memory"} {
			if strings.Contains(string(body), expected) != (n <= 2) {
				t.Errorf("unexpected summary on call %d: %s", n, expected)
			}
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"Verify current state."}}]}`)
	}))
	defer server.Close()
	t.Setenv("OPENDEVOPS_PROVIDER", "local")
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
	t.Setenv("OPENDEVOPS_LOCAL_URL", server.URL+"/v1")
	out, _ = compatRun(t, []string{"chat", "--resume", id, "--save"},
		"/history\n/ask What next?\n/agent What did we see?\n/clear\n/ask What now?\n/exit\n", 0)
	if calls.Load() != 3 || strings.Contains(out, "Saved session") || !strings.Contains(out, "HELM001 x1") {
		t.Fatal(out)
	}
}

func TestSessionLimits(t *testing.T) {
	isolatedConfig(t)
	args := []string{"chat", "--snapshots", "../../examples/rollout", "--namespace", "staging", "--save"}
	for _, invalid := range [][]string{{"--ttl", "59m"}, {"--ttl", "721h"}, {"--resume", "../secret"}, {"--resume="}} {
		_, prompts := compatRun(t, append(args, invalid...), "Check Helm\nyes\n", 2)
		if strings.Contains(prompts, "Type yes") || strings.Contains(prompts, "secret") {
			t.Fatal(prompts)
		}
	}
	out, _ := compatRun(t, args, "Check pods\nyes\n"+strings.Repeat("Check Helm\nyes\n", session.MaxHistory)+"/exit\n", 0)
	shown, _ := compatRun(t, []string{"sessions", "show", savedID(t, out)}, "", 0)
	if strings.Contains(shown, "POD003") || strings.Count(shown, "HELM001 x1") != session.MaxHistory {
		t.Fatal(shown)
	}
}
