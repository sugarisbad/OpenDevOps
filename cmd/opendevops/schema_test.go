package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
)

func TestReportSchema(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	data, err := os.ReadFile("../../docs/schema/report-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Draft string                 `json:"$schema"`
		Defs  map[string]*schemaNode `json:"$defs"`
		OneOf []*schemaNode          `json:"oneOf"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	if schema.Draft != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("unexpected schema dialect %q", schema.Draft)
	}

	const root = "../../examples/"
	const tf, tofu = root + "iac/terraform.json", root + "iac/opentofu-drift.json"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"review", []string{"review", "--json", "--file", root + "deployment.diff"}},
		{"diagnose", []string{"diagnose", "--json", "--file", root + "rollout.log"}},
		{"ci", []string{"ci", "--json", "--file", root + "ci/failed.json"}},
		{"checklist", []string{"checklist", "--json", "--version", "v1.2.3", "--file", root + "deployment.diff"}},
		{"preview", []string{"plan", "--json", "Check the rollout"}},
		{"observe", []string{"observe", "--json", "--kubeconfig", t.TempDir(), "--context", "lab", "--namespace", "staging", "--name", "demo", "--admin-secret", "grafana-auth", "--slack-secret", "slack-auth", "--telegram-secret", "bot-auth", "--telegram-chat-id", "-1234"}},
		{"ops", []string{"ops", "--json", "--kubeconfig", t.TempDir(), "--context", "lab", "--node", "node-1", "--target-version", "1.34", "--node-hourly-cents", "10"}},
		{"platform", []string{"platform", "--json", "--kubeconfig", t.TempDir(), "--context", "lab", "--namespace", "staging", "--name", "demo", "--port", "8080", "--replicas", "1", "--image", "example.org/demo@sha256:" + strings.Repeat("a", 64)}},
		{"provision", strings.Fields("provision --json --mode managed --profile lab --folder b1g0123456789abcdef0 --name demo --zone ru-central1-a --workers 2 --admin-cidr 203.0.113.8/32 --version 1.34")},
		{"snapshots", []string{"plan", "--json", "--run", "--namespace", "staging", "--snapshots", root + "rollout",
			"--terraform", tf, "--opentofu", tofu, "--ansible", root + "ansible/failed.json", "Check rollout, Terraform, OpenTofu and Ansible"}},
		{"partial", []string{"plan", "--json", "--run", "--snapshots", t.TempDir(), "Check pods"}},
		{"terraform", []string{"terraform", "--json", "--file", tf}},
		{"comparison", []string{"terraform", "--json", "--file", tf, "--compare", tofu}},
		{"opentofu", []string{"opentofu", "--json", "--file", tofu}},
		{"ansible", []string{"ansible", "--json", "--file", root + "ansible/failed.json"}},
		{"gitops", []string{"gitops", "--json", "--kind", "argocd", "--namespace", "staging", "--name", "checkout", "--file", root + "gitops/argocd-drift.json"}},
		{"scale", []string{"change", "scale", "--json", "--context", "lab", "--namespace", "staging", "--name", "checkout", "--from", "2", "--to", "3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := run(t.Context(), tc.args, strings.NewReader("yes\n"), &out, &stderr)
			want := 0
			if tc.name == "partial" {
				want = 2
			}
			if code != want {
				t.Fatalf("exit %d, want %d: %s", code, want, stderr.String())
			}
			var payload map[string]any
			if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
				t.Fatalf("invalid stdout: %v (exit %d, stderr: %s)", err, code, stderr.String())
			}
			cmd := tc.args[0]
			if payload["command"] != cmd {
				t.Fatalf("expected command %q, got %v", cmd, payload["command"])
			}
			var branch *schemaNode
			for _, candidate := range schema.OneOf {
				if selector := candidate.Properties["command"]; selector != nil && selector.matches(cmd) {
					if branch != nil {
						t.Fatalf("ambiguous schema for %s", cmd)
					}
					branch = candidate
				}
			}
			branch.check(t, schema.Defs, "$", payload)

			// Exercise optional live-only fields using their actual JSON encoders.
			var extra any
			switch tc.name {
			case "review", "diagnose", "ci", "snapshots":
				extra = map[string]advisor.Advice{
					"advice": {Text: "Check logs", Model: "example", InputTokens: 10, OutputTokens: 2},
				}
			case "scale":
				extra = change.Result{Status: "verified", PlanID: strings.Repeat("a", 64)}
			default:
				return
			}
			fields, err := json.Marshal(extra)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(fields, &payload); err != nil {
				t.Fatal(err)
			}
			branch.check(t, schema.Defs, "$", payload)
		})
	}
}

// Check the structural subset used by report-v1, not arbitrary JSON Schema.
// The public contract allows extensions, but every field we emit should be documented.
type schemaNode struct {
	Ref                  string `json:"$ref"`
	Type                 string
	Const                string
	Enum                 []string
	Required             []string
	Properties           map[string]*schemaNode
	AdditionalProperties *schemaNode
	Items                *schemaNode
}

func (s *schemaNode) matches(value string) bool {
	return (s.Const != "" && s.Const == value) || slices.Contains(s.Enum, value)
}

func (s *schemaNode) check(t *testing.T, defs map[string]*schemaNode, path string, value any) {
	t.Helper()
	if s != nil && s.Ref != "" {
		s = defs[strings.TrimPrefix(s.Ref, "#/$defs/")]
	}
	if s == nil {
		t.Fatalf("%s: missing schema", path)
	}
	// Explicit {} permits arbitrary nested fields (Kubernetes resource specs).
	if s.Type == "" && s.Const == "" && s.Enum == nil && s.Properties == nil && s.Ref == "" {
		return
	}
	switch v := value.(type) {
	case map[string]any:
		if s.Type != "object" && path != "$" {
			break
		}
		for _, k := range s.Required {
			if _, ok := v[k]; !ok {
				t.Errorf("%s: missing required field %s", path, k)
			}
		}
		for k, item := range v {
			field := s.Properties[k]
			if field == nil {
				field = s.AdditionalProperties
			}
			field.check(t, defs, path+"."+k, item)
		}
		return
	case []any:
		if s.Type != "array" {
			break
		}
		for i, item := range v {
			s.Items.check(t, defs, fmt.Sprintf("%s[%d]", path, i), item)
		}
		return
	case string:
		if s.Type == "string" || s.matches(v) {
			return
		}
	case bool:
		if s.Type == "boolean" {
			return
		}
	case float64:
		if s.Type == "integer" && math.Trunc(v) == v {
			return
		}
	}
	t.Errorf("%s: %v (%T) does not match type %q, const %q, enum %v", path, value, value, s.Type, s.Const, s.Enum)
}
