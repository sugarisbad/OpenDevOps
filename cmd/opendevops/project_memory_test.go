package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
)

func TestProjectMemoryCLI(t *testing.T) {
	isolatedConfig(t)
	root := fixtureProject(t)
	remember := []string{"project", "remember", "--root", root, "--env", "staging", "--incident", "../../examples/cloud/ru-release.json"}
	history := []string{"project", "history", "--root", root, "--env", "staging"}
	compatRun(t, append(remember, "--graph"), "no\n", 2)
	out, _ := compatRun(t, history, "", 0)
	if !strings.Contains(out, `"events":[]`) {
		t.Fatal(out)
	}
	out, preview := compatRun(t, append(remember, "--graph"), "yes\n", 0)
	var event session.ProjectEvent
	if json.Unmarshal([]byte(out), &event) != nil || event.Version != 2 || event.Incident["pods.container"] != "image_pull_failed" || event.Inventory.Graph == nil {
		t.Fatal(out)
	}
	loaded, _ := compatRun(t, append(history, "--id", event.ID), "", 0)
	for _, private := range []string{"DO_NOT_EXPORT", "frontend", "192.0.2.1", "registry.example", root, "sha256:"} {
		if strings.Contains(out+preview+loaded, private) {
			t.Error("private data exposed")
		}
	}
	for _, other := range [][]string{{"project", "history", "--env", "prod", "--root", root}, {"project", "history", "--env", "staging", "--root", fixtureProject(t)}} {
		compatRun(t, append(other, "--id", event.ID), "", 2)
	}
	compare := []string{"chat", "--agent", "--provider", "offline", "--regional-project", root, "--regional-env", "staging", "--regional-event", event.ID, "--regional-snapshot", "../../examples/cloud/ru-release.json", "check"}
	_, detail := compatRun(t, compare, "yes\n", 0)
	if !strings.Contains(detail, "Historical pods.container=image_pull_failed") || strings.Contains(detail, "DO_NOT_EXPORT") {
		t.Fatal(detail)
	}
	compare[8] = "production"
	compatRun(t, compare, "yes\n", 2)
	inv, _ := compatRun(t, []string{"project", "scan", "--root", root}, "", 0)
	old := filepath.Join(t.TempDir(), "old.json")
	if e := os.WriteFile(old, []byte(inv), 0600); e != nil {
		t.Fatal(e)
	}
	compatRun(t, append(remember, "--import", old), "yes\n", 0)
	if e := os.WriteFile(old, []byte(strings.Replace(inv, "helm", "DO_NOT_EXPORT", 1)), 0600); e != nil {
		t.Fatal(e)
	}
	out, p := compatRun(t, append(remember, "--import", old), "yes\n", 2)
	if strings.Contains(out+p, "DO_NOT_EXPORT") {
		t.Fatal("untrusted field echoed")
	}
	forget := []string{"project", "forget", "--root", root, "--env", "staging", "--id", event.ID}
	compatRun(t, forget, "no\n", 2)
	compatRun(t, append(history, "--id", event.ID), "", 0)
	compatRun(t, forget, "yes\n", 0)
	compatRun(t, append(history, "--id", event.ID), "", 2)
}
