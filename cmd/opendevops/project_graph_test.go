package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func fixtureProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"compose.yaml": `services:
  frontend:
    depends_on:
      api:
        condition: service_started
  api:
    depends_on: [db]
    environment:
      POSTGRES_PASSWORD: DO_NOT_EXPORT_TEST_CANARY
  db:
    image: postgres
`,
		"deployment.yaml": `kind: Deployment
metadata: {name: api}
spec:
  template:
    metadata:
      labels: {app: demo, track: stable}
---
kind: Service
metadata: {name: backend}
spec:
  selector: {app: demo, track: stable}
---
kind: Ingress
metadata: {name: edge}
spec:
  defaultBackend:
    service: {name: backend}
---
kind: Secret
metadata: {name: DO_NOT_EXPORT_TEST_CANARY}
stringData: {pass: DO_NOT_EXPORT_TEST_CANARY}
`,
		"Chart.yaml": `name: app
dependencies:
  - name: redis
    version: 1.2.3
    repository: https://example.org
`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
func TestProjectGraph(t *testing.T) {
	root := fixtureProject(t)
	args := []string{"project", "scan", "--root", root}
	simple, _ := compatRun(t, args, "", 0)
	if strings.Contains(simple, "graph") {
		t.Fatal("schema changed")
	}
	path := filepath.Join(t.TempDir(), "report.json")
	args = append(args, "--graph")
	out, p := compatRun(t, append(args, "--save", path), "yes\n", 0)
	data, e := os.ReadFile(path)
	if e != nil || string(data) != out {
		t.Fatal("save differs from preview")
	}
	for _, s := range []string{"DO_NOT_EXPORT", "backend", "frontend", "example.org", "stable", "postgres", "PASSWORD"} {
		if strings.Contains(out+p, s) {
			t.Fatalf("leak: %s", s)
		}
	}
	var v source.ProjectInventory
	if json.Unmarshal(data, &v) != nil || v.Graph == nil || len(v.Graph.Nodes) != 8 || len(v.Graph.Edges) != 5 || v.Graph.Unresolved != 0 {
		t.Fatal(out)
	}
	for _, kind := range []string{"depends_on", "selects", "routes_to", "requires"} {
		if !strings.Contains(out, kind) {
			t.Fatal(kind)
		}
	}
	named, _ := compatRun(t, append(args, "--names"), "", 0)
	if !strings.Contains(named, "frontend") || strings.Contains(named, "DO_NOT_EXPORT") {
		t.Fatal("names mode")
	}
	compatRun(t, append(args, "--names", "--save", path), "", 2)
	for _, bad := range []string{"services: &anchor {x: *anchor}", "services: {x: {}, x: {}}", "services: [", "services: { '${DO_NOT_EXPORT}': {} }", strings.Repeat("x", 260<<10)} {
		if e := os.WriteFile(filepath.Join(root, "compose.yaml"), []byte(bad), 0600); e != nil {
			t.Fatal(e)
		}
		text, p := compatRun(t, args, "", 2)
		if strings.Contains(text+p, "DO_NOT_EXPORT") {
			t.Fatal("parser error leaked")
		}
	}
}
