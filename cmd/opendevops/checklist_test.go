package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestChecklistMarkdown(t *testing.T) {
	var out, stderr bytes.Buffer
	args := []string{"--version", "v0.4.0", "--file", "../../examples/deployment.diff"}
	if code := runChecklist(t.Context(), args, nil, &out, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	md := out.String()
	for _, want := range []string{"v0.4.0", "- [ ]", "K8S001", "IMG001", "Pin the image", "Kubernetes", "rollback", "SHA-256"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q:\n%s", want, md)
		}
	}
	for _, unwanted := range []string{"checkout", "example.invalid", "replicas: 0", "go test", "- [x]"} {
		if strings.Contains(md, unwanted) {
			t.Errorf("unexpected %q in checklist", unwanted)
		}
	}
}

func TestChecklistJSON(t *testing.T) {
	const diff = `diff --git a/private.go b/private.go
deleted file mode 100644
--- a/private.go
+++ /dev/null
@@ -1 +0,0 @@
-package private
--- a/.github/workflows/private.yml
+++ b/.github/workflows/private.yml
@@ -0,0 +1,2 @@
+continue-on-error: true
+continue-on-error: true
--- /dev/null
+++ b/Dockerfile
@@ -0,0 +1 @@
+FROM private:latest
--- /dev/null
+++ "b/charts/private/values.yaml"
@@ -0,0 +1 @@
+replicas: 2
diff --git a/private.tf b/private.tf
old mode 100644
new mode 100755
--- a/docs/private.md
+++ b/docs/private.md
@@ -0,0 +1,2 @@
+++ b/ansible/playbook.yml
+replicas: 0
`
	var out, stderr bytes.Buffer
	args := []string{"--json", "--version", "v12.0.34", "--file", "-"}
	if code := runChecklist(t.Context(), args, strings.NewReader(diff), &out, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	var r checklistReport
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.Command != "checklist" || r.Version != "v12.0.34" || len(r.RuleCounts) != 2 || r.RuleCounts["CI001"] != 2 || r.RuleCounts["IMG001"] != 1 {
		t.Fatalf("unexpected report: %s", out.String())
	}
	for _, task := range r.Tasks {
		if task.Checked || task.Section == "" || task.Text == "" {
			t.Fatalf("invalid task: %+v", task)
		}
	}
	md := r.markdown()
	for _, want := range []string{"go test", "CI workflows", "container image", "helm lint", "Terraform", "documentation", "CI001", "IMG001"} {
		if strings.Count(md, want) != 1 {
			t.Errorf("expected one %q in:\n%s", want, md)
		}
	}
	if strings.Contains(out.String(), "private") || strings.Contains(md, "Ansible") {
		t.Errorf("patch content leaked or treated as a path: %s", out.String())
	}
}

func TestChecklistErrors(t *testing.T) {
	for _, args := range [][]string{
		{}, {"--version", "1.2.3"}, {"--version", "v1.2"}, {"--version", "v01.2.3"},
		{"--version", "v1.2.3\n- [x] injected"}, {"--version", "v1.2.3", "--base", "main"},
		{"--version", "v1.2.3", "--base="}, {"--version", "v1.2.3", "extra"},
		{"--version", "v1.2.3", "--staged"},
	} {
		var out, stderr bytes.Buffer
		flags := append([]string{"--file", "-"}, args...)
		if code := runChecklist(t.Context(), flags, strings.NewReader(""), &out, &stderr); code != 2 || out.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", flags, code, out.String(), stderr.String())
		}
	}
	var out, stderr bytes.Buffer
	flags := []string{"--file", "-", "--version", "v1.2.3"}
	in := strings.NewReader("+++ b/x.yaml\n@@ -0,0 +1,2 @@\n+replicas: 0\n")
	if code := runChecklist(t.Context(), flags, in, &out, &stderr); code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), "incomplete diff hunk") {
		t.Errorf("truncated diff: exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
	}
}
