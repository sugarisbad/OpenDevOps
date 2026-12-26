package source

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestReleaseChecks(t *testing.T) {
	raw, err := os.ReadFile("../../examples/cloud/release-check.json")
	if err != nil {
		t.Fatal(err)
	}
	var original releaseExport
	if json.Unmarshal(raw, &original) != nil {
		t.Fatal("fixture")
	}
	for _, tc := range []struct {
		name, ci, link, node string
		mutate               func(*releaseExport)
	}{
		{"completed", "outcome_unknown", "ok", "ok", func(*releaseExport) {}},
		{"scope", "scope_mismatch", "unverified", "ok", func(x *releaseExport) { x.Build.Project = "other" }},
		{"namespace", "outcome_unknown", "unverified", "ok", func(x *releaseExport) { x.Scope.Namespace = "other" }},
		{"sha", "scope_mismatch", "unverified", "ok", func(x *releaseExport) { x.Build.SHA = strings.Repeat("a", 40) }},
		{"pressure", "outcome_unknown", "ok", "not_ready", func(x *releaseExport) { x.Nodes.List.Items[0].Status.Conditions[1].Status = "True" }},
		{"continued", "outcome_unknown", "ok", "incomplete", func(x *releaseExport) { x.Nodes.List.Metadata.Continue = "SECRET" }},
		{"page", "incomplete", "unverified", "ok", func(x *releaseExport) {
			x.CI.Pages[0] = json.RawMessage(strings.Replace(string(x.CI.Pages[0]), `"total_count": 1`, `"total_count": 2`, 1))
		}},
		{"empty", "missing", "unverified", "ok", func(x *releaseExport) { x.CI.Pages[0] = json.RawMessage(`{"total_count":0,"workflow_runs":[]}`) }},
		{"gitflic", "ok", "ok", "ok", func(x *releaseExport) {
			x.Scope.Project = "42"
			x.Build.Project = "42"
			x.CI.Project = "42"
			x.CI.Provider = "gitflic"
			x.Build.Provider = "gitflic"
			x.CI.Workflow = ""
			x.Build.Workflow = ""
			x.CI.Pages[0] = json.RawMessage(`[{"id":50,"sha":"` + x.Scope.SHA + `","status":"success"}]`)
		}},
		{"craft", "ok", "unverified", "ok", func(x *releaseExport) {
			x.CI.Provider = "sourcecraft"
			x.CI.Slug = "job"
			x.CI.Pages[0] = json.RawMessage(`{"id":"abc","slug":"job","status":"success"}`)
		}},
	} {
		var x releaseExport
		if err := json.Unmarshal(raw, &x); err != nil {
			t.Fatal(err)
		}
		tc.mutate(&x)
		b, _ := json.Marshal(x)
		checks, e := ReviewRelease(b)
		if e != nil {
			t.Fatal(tc.name, e)
		}
		states := map[string]string{}
		for _, c := range checks {
			states[c.Source] = c.State
		}
		if states["ci.run"] != tc.ci || states["release.consistency"] != tc.link || states["kubernetes.nodes"] != tc.node {
			t.Error(tc.name, states)
		}
	}
}
