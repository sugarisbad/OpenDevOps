package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchPreview(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git required")
	}
	dir := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ALLOW_PROTOCOL="}
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "--template=", "-b", "test")
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("Dockerfile", "FROM alpine:latest\n# SECRET_CANARY\n")
	write("deployment.yaml", `apiVersion: apps/v1
kind: Deployment
spec:
  template:
    spec:
      containers:
      - name: api
        ports:
        - containerPort: 8080
        readinessProbe:
          httpGet:
            port: 9090
`)
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-m", "base")
	sha := git("rev-parse", "HEAD")
	write("Dockerfile", "local changes")
	git("add", "Dockerfile")
	write("Dockerfile", "unstaged")
	before := git("write-tree")
	edits := `[{"path":"Dockerfile","line":1,"digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},{"path":"deployment.yaml","line":12,"port":8080}]`
	for i, input := range []string{edits, strings.ReplaceAll(edits, "8080", "8081"), edits, strings.ReplaceAll(edits, "deployment.yaml", "../deployment.yaml"), strings.ReplaceAll(edits, "port", "command"), strings.ReplaceAll(edits, "Dockerfile", "bad"), strings.ReplaceAll(edits, "12,", "11,")} {
		commit := sha
		if i == 2 {
			commit = strings.Repeat("0", 40)
		}
		var out, log bytes.Buffer
		code := runFix(t.Context(), []string{"batch", "--repo", dir, "--base", "test", "--commit", commit}, strings.NewReader(input), &out, &log)
		if i == 0 {
			if code != 0 || strings.Count(out.String(), "diff --git") != 2 || !strings.Contains(out.String(), "port: 8080") || strings.Contains(out.String()+log.String(), "SECRET_CANARY") {
				t.Fatal(code, log.String())
			}
		} else if code == 0 || out.Len() != 0 {
			t.Fatal("unsafe result", i)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if err != nil || string(data) != "unstaged" || git("write-tree") != before || git("rev-parse", "HEAD") != sha {
		t.Fatal("original changed")
	}
}
