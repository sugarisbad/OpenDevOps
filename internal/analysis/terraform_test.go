package analysis

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestTerraformStandaloneSummary(t *testing.T) {
	got, err := Terraform(`{"format_version":"1.10","resource_changes":[
		{"change":{"actions":["create"]}},
		{"change":{"actions":["update"]}},
		{"change":{"actions":["delete"]}},
		{"change":{"actions":["create","delete"]}},
		{"change":{"actions":["delete","create"]}},
		{"change":{"actions":["read"]}},
		{"change":{"actions":["no-op"]}},
		{"change":{"actions":["forget"]}}
	]}`)
	want := TerraformSummary{Create: 1, Update: 1, Delete: 1, Replace: 2, Read: 1, NoOp: 1, Forget: 1}
	if err != nil || *got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestComparePlansExamples(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		raw, err := os.ReadFile("../../examples/iac/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	tf := read("terraform")
	summary := TerraformSummary{Create: 1, Update: 1, Replace: 1, Delete: 1, NoOp: 1}
	match, err := ComparePlans(tf, read("opentofu"))
	want := PlanComparison{Terraform: summary, OpenTofu: summary, Matched: 5}
	if err != nil || *match != want || match.Different() {
		t.Fatalf("reordered plans: got %+v, %v; want %+v", match, err, want)
	}

	// Totals stay equal despite a swap, reversed replacement and renamed resource.
	drift, err := ComparePlans(tf, read("opentofu-drift"))
	want = PlanComparison{Terraform: summary, OpenTofu: summary, Matched: 1, Changed: 3, OnlyTerraform: 1, OnlyOpenTofu: 1}
	if err != nil || *drift != want || !drift.Different() {
		t.Fatalf("drift: got %+v, %v; want %+v", drift, err, want)
	}
}

func TestComparePlansDeposedAndPrivacy(t *testing.T) {
	const tf = `{"format_version":"1.0","resource_changes":[
		{"address":"private-address","change":{"actions":["update"],"before":{"key":"private-before"}}},
		{"address":"private-address","deposed":"private-key","change":{"actions":["delete"]}}
	],"variables":{"key":{"value":"private-variable"}}}`
	const tofu = `{"format_version":"1.2","resource_changes":[
		{"address":"private-address","change":{"actions":["update"],"after":{"key":"private-after"}}},
		{"address":"private-address","deposed":"private-other","change":{"actions":["delete"]}}
	],"output_changes":{"key":{"after":"private-output"}}}`
	got, err := ComparePlans(tf, tofu)
	if err != nil || got.Matched != 1 || got.Changed != 0 || got.OnlyTerraform != 1 || got.OnlyOpenTofu != 1 || !got.Different() {
		t.Fatalf("got %+v, %v", got, err)
	}
	for _, report := range []any{got, got.Terraform, got.OpenTofu} {
		raw, err := json.Marshal(report)
		if err != nil || strings.Contains(string(raw), "private-") {
			t.Fatal("expected a count-only JSON report")
		}
	}
}

func TestComparePlansDifferent(t *testing.T) {
	const empty = `{"format_version":"1.0","resource_changes":[]}`
	const create = `{"format_version":"1.0","resource_changes":[{"address":"a","change":{"actions":["create"]}}]}`
	const update = `{"format_version":"1.0","resource_changes":[{"address":"a","change":{"actions":["update"]}}]}`
	for _, tc := range []struct {
		tf, tofu string
		want     PlanComparison
	}{
		{empty, empty, PlanComparison{}},
		{create, empty, PlanComparison{Terraform: TerraformSummary{Create: 1}, OnlyTerraform: 1}},
		{empty, update, PlanComparison{OpenTofu: TerraformSummary{Update: 1}, OnlyOpenTofu: 1}},
		{create, update, PlanComparison{Terraform: TerraformSummary{Create: 1}, OpenTofu: TerraformSummary{Update: 1}, Changed: 1}},
	} {
		got, err := ComparePlans(tc.tf, tc.tofu)
		if err != nil || *got != tc.want || got.Different() != (tc.tf != tc.tofu) {
			t.Fatalf("got %+v, %v; want %+v", got, err, tc.want)
		}
	}
}

func TestTerraformInvalidPlans(t *testing.T) {
	const empty = `{"format_version":"1.0","resource_changes":[]}`
	const item = `{"address":"private-address","deposed":"private-key","change":{"actions":["update"]}}`
	for name, raw := range map[string]string{
		"malformed":          `{"private-json":`,
		"unsupported format": `{"format_version":"2.0","resource_changes":[]}`,
		"invalid minor":      `{"format_version":"1.private-minor","resource_changes":[]}`,
		"missing changes":    `{"format_version":"1.0"}`,
		"null changes":       `{"format_version":"1.0","resource_changes":null}`,
		"missing address":    `{"format_version":"1.0","resource_changes":[{"change":{"actions":["update"]}}]}`,
		"blank address":      `{"format_version":"1.0","resource_changes":[{"address":"  ","change":{"actions":["update"]}}]}`,
		"duplicate identity": `{"format_version":"1.0","resource_changes":[` + item + `,` + item + `]}`,
	} {
		t.Run(name, func(t *testing.T) {
			for _, inputs := range [][2]string{{raw, empty}, {empty, raw}} {
				got, err := ComparePlans(inputs[0], inputs[1])
				if got != nil || err == nil || strings.Contains(err.Error(), "private-") {
					t.Fatal("expected a redacted comparison error and no result")
				}
			}
		})
	}
}

func TestTerraformRejectsInvalidActions(t *testing.T) {
	for _, actions := range []string{
		`null`, `[]`, `"create"`, `[null]`, `["private-action"]`, `["create,delete"]`,
		`["create","create"]`, `["delete","update"]`, `["create","delete","create"]`,
	} {
		raw := `{"format_version":"1.0","resource_changes":[{"address":"private-address","change":{"actions":` + actions + `}}]}`
		if got, err := Terraform(raw); got != nil || err == nil || strings.Contains(err.Error(), "private-") {
			t.Fatalf("expected a redacted summary error for %s", actions)
		}
		if got, err := ComparePlans(raw, raw); got != nil || err == nil || strings.Contains(err.Error(), "private-") {
			t.Fatalf("expected a redacted comparison error for %s", actions)
		}
	}
}
