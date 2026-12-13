package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInfrastructureCLI(t *testing.T) {
	const root = "../../examples/"
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"OpenTofu", []string{"opentofu", "--file", root + "iac/opentofu.json"}, 0, `"opentofu":`},
		{"matching", []string{"terraform", "--file", root + "iac/terraform.json", "--compare", root + "iac/opentofu.json"}, 0, `"comparison":`},
		{"mismatch", []string{"terraform", "--file", root + "iac/terraform.json", "--compare", root + "iac/opentofu-drift.json"}, 1, "IAC001"},
		{"duplicate stdin", []string{"terraform", "--file", "-", "--compare", "-"}, 2, ""},
		{"failed tasks", []string{"ansible", "--file", root + "ansible/failed.json"}, 1, "ANS001"},
		{"healthy workload", []string{"gitops", "--kind", "flux", "--namespace", "staging", "--name", "checkout", "--file", root + "gitops/flux-healthy.json"}, 0, `"healthy":true`},
		{"selected workload", []string{"gitops", "--kind", "argocd", "--namespace", "staging", "--name", "checkout", "--file", root + "gitops/argocd-drift.json"}, 1, "GITOPS001"},
		{"wrong namespace", []string{"gitops", "--kind", "argocd", "--namespace", "other", "--name", "checkout", "--file", root + "gitops/argocd-drift.json"}, 2, ""},
		{"ambiguous scope", []string{"gitops", "--kind", "argocd", "--context", "test", "--name", "checkout", "--file", "-"}, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := run(t.Context(), append(tc.args, "--json", "--fail-on-finding"), strings.NewReader(""), &out, &stderr)
			if code != tc.code || (code == 2 && (out.Len() > 0 || stderr.Len() == 0)) || (code != 2 && (!json.Valid(out.Bytes()) || !strings.Contains(out.String(), tc.want))) {
				t.Fatalf("exit %d, stdout=%s, stderr=%s", code, out.String(), stderr.String())
			}
		})
	}
}

func TestMixedInfrastructurePlan(t *testing.T) {
	const root = "../../examples/"
	dir := t.TempDir()
	for _, kind := range []string{"argocd", "flux"} {
		input, err := os.ReadFile(root + "gitops/" + kind + "-drift.json")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, kind+".json"), input, 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"plan", "--terraform", root + "iac/terraform.json", "--opentofu", root + "iac/opentofu-drift.json", "--ansible", root + "ansible/healthy.json", "--name", "checkout", "--namespace", "staging", "--snapshots", dir, "--json", "--fail-on-finding", "--run", "Compare Terraform and OpenTofu, check Ansible, Argo CD and Flux"}
	var out, stderr bytes.Buffer
	code := run(t.Context(), args, strings.NewReader("yes\n"), &out, &stderr)
	var r taskReport
	if code != 1 || json.Unmarshal(out.Bytes(), &r) != nil || len(r.Steps) != 5 || len(r.GitOps) != 2 || r.Ansible == nil || r.Comparison == nil || !r.Comparison.Different() || len(r.Findings) != 3 {
		t.Fatalf("exit %d, stdout=%s, stderr=%s", code, out.String(), stderr.String())
	}
}
