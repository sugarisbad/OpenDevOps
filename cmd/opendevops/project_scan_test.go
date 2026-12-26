package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestProjectScan(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{".git/HEAD", "staging/Chart.yaml", "infra/production/main.tf", ".gitverse/workflows/ci.yml", "compose.yaml", "private/Dockerfile", "nested/.git/config", "nested/package.json", ".env", "node_modules/Chart.yaml", "dist/Chart.yaml", "secrets/production/main.tf"} {
		path := filepath.Join(root, file)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte("secret-marker"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	outside := t.TempDir()
	if e := os.WriteFile(filepath.Join(outside, "Dockerfile"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, filepath.Join(root, "external")); e != nil {
		t.Log("symlink unsupported", e)
	}
	path := filepath.Join(t.TempDir(), "descriptor.json")
	args := []string{"project", "scan", "--root", root, "--save", path}
	compatRun(t, args, "no\n", 2)
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("wrote before approval")
	}
	out, _ := compatRun(t, args, "yes\n", 0)
	b, e := os.ReadFile(path)
	if e != nil || string(b) != out {
		t.Fatal("preview differs")
	}
	for _, v := range []string{"secret-marker", "private", "node", "container", root} {
		if strings.Contains(out, v) {
			t.Fatal("unexpected data", out)
		}
	}
	for _, v := range []string{"helm", "terraform", "gitverse-actions", "compose", "staging", "production"} {
		if !strings.Contains(out, `"`+v+`": 1`) {
			t.Fatal("missing", v, out)
		}
	}
	compatRun(t, args, "yes\n", 2)
	compatRun(t, []string{"project", "scan", "--root", outside}, "", 2)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := source.ScanProject(ctx, root); e == nil {
		t.Fatal("ignored cancellation")
	}
	deep := filepath.Join(root, strings.Repeat("a/", 14))
	if e := os.MkdirAll(deep, 0700); e != nil {
		t.Fatal(e)
	}
	if v, e := source.ScanProject(t.Context(), root); e != nil || !v.Incomplete {
		t.Fatal("expected partial scan")
	}
}
