package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const infraManaged = "infra --cloud aws --account 123456789012 --region eu-west-1 --name lab --mode managed --workers 2 --admin-cidr 203.0.113.8/32 --version 1.34 --node-hourly-cents 010 --control-hourly-cents 5"

func TestInfraOffline(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	// A missing parent must not prevent a preview or a refusal before reads.
	output := filepath.Join(t.TempDir(), "missing", "private project")
	args := append(strings.Fields(infraManaged), "--output", output)
	compatRun(t, []string{"infra", "--help"}, "", 0)
	text, prompts := compatRun(t, args, "", 0)
	for _, field := range []string{"Offline preview", "aws", "123456789012", "eu-west-1", "lab", "managed", "workers: 2",
		"203.0.113.8/32", "1.34", "USD 182.50/month", "10 cents/hour", "5 cents/hour", output, ".gitignore", "main.tf",
		"local project only", "Terraform apply", "Ansible separately", "--run"} {
		if prompts != "" || !strings.Contains(text, field) {
			t.Fatalf("missing %q: %s %s", field, text, prompts)
		}
	}
	raw, prompts := compatRun(t, append(args, "--json"), "", 0)
	var r deliveryReport[source.InfraSpec]
	want := source.InfraSpec{Cloud: "aws", Account: "123456789012", Region: "eu-west-1", Name: "lab", Mode: "managed",
		Workers: 2, AdminCIDR: "203.0.113.8/32", Version: "1.34", NodeHourlyCents: 10, ControlHourlyCents: 5}
	if prompts != "" || json.Unmarshal([]byte(raw), &r) != nil || r.Command != "infra" || r.Status != "preview" ||
		r.Spec != want || strings.Contains(raw, "private project") || strings.Contains(raw, "plan_id") ||
		!strings.Contains(r.Files["main.tf"], want.Account) || r.Files[".gitignore"] == "" || r.Files["bootstrap.yml"] != "" {
		t.Fatal(raw, prompts)
	}
	for _, invalid := range []string{"--cloud yandex", "--account=", "--region bad", "--name bad/name", "--workers 0x2",
		"--admin-cidr 0.0.0.0/0", "--version latest", "--node-hourly-cents 0", "--control-hourly-cents -1",
		"--control-hourly-cents 0x10", "--output relative", "--snapshots missing", "--ask=question", "--yes", "--apply", "extra"} {
		out, prompts := compatRun(t, append(args, strings.Fields("--run "+invalid)...), "yes\n", 2)
		if out != "" || strings.Contains(prompts, "Type yes") {
			t.Fatal(invalid, out, prompts)
		}
	}
	out, prompts := compatRun(t, append(args, "--run", "--json"), "no\n", 2)
	preview, _, offered := strings.Cut(prompts, "Type yes")
	if out != "" || !offered || !strings.Contains(preview, strings.Split(text, "Add --run")[0]) || strings.Contains(prompts, "Type approve") {
		t.Fatal(out, prompts)
	}
	for _, dir := range []string{filepath.Dir(output), filepath.Dir(cfg)} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("preview or refusal created local state", dir, err)
		}
	}
}

func TestInfraReview(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	output := filepath.Join(t.TempDir(), "local project")
	args := append(strings.Fields("infra --json --cloud gcp --account lab-project --region us-central1-a --name lab --mode k3s --workers 2 --admin-cidr 203.0.113.8/32 --version v1.34.3+k3s1 --node-hourly-cents 10"), "--output", output)
	raw, _ := compatRun(t, args, "", 0)
	var preview deliveryReport[source.InfraSpec]
	if json.Unmarshal([]byte(raw), &preview) != nil || preview.Files["main.tf"] == "" || !strings.Contains(preview.Files["bootstrap.yml"], "v1.34.3+k3s1") {
		t.Fatal(raw)
	}
	for _, tc := range []struct {
		mode, status string
		exit         int
	}{{"decline", "declined", 2}, {"success", "exported", 0}} {
		var out, prompts bytes.Buffer
		in := incidentInput{prompt: &prompts, mode: tc.mode}
		code := run(t.Context(), append(args, "--run"), &in, &out, &prompts)
		var r deliveryReport[source.InfraSpec]
		if code != tc.exit || json.Unmarshal(out.Bytes(), &r) != nil || r.Status != tc.status || r.Spec != preview.Spec ||
			!maps.Equal(r.Files, preview.Files) || r.PlanID == "" || !strings.Contains(prompts.String(), "Type approve "+r.PlanID) {
			t.Fatal(code, out.String(), prompts.String())
		}
		if tc.mode == "decline" {
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatal("second yes approved the project", err)
			}
			continue
		}
		for name, content := range preview.Files {
			data, err := os.ReadFile(filepath.Join(output, name))
			if err != nil || string(data) != content {
				t.Fatal("export differs from preview", name, err)
			}
		}
	}
}
