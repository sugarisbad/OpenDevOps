package analysis

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRecapPrivacy(t *testing.T) {
	b, e := os.ReadFile("../../examples/ansible/recap.json")
	if e != nil {
		t.Fatal(e)
	}
	r, e := ReviewRecap(b)
	out, _ := json.Marshal(r)
	if e != nil || r.InventoryHosts != 3 || r.Failed != 1 || r.Unreachable != 1 || !r.Blocked || r.Diffs != 1 || strings.Contains(string(out), "CANARY") {
		t.Fatal(r, e)
	}
	if _, e := ReviewRecap([]byte(strings.Replace(string(b), "app-01.example.test", "other", 1))); e == nil {
		t.Fatal("unscoped host")
	}
}
func TestRiskReview(t *testing.T) {
	b, e := os.ReadFile("../../examples/iac/risk.json")
	if e != nil {
		t.Fatal(e)
	}
	r, e := ReviewSavedPlan(b)
	out, _ := json.Marshal(r)
	if e != nil || r.Unexpected != 1 || r.Summary.Replace != 1 || r.Drift != 1 || len(r.Modules) != 2 || !r.Blocked || strings.Contains(string(out), "CANARY") {
		t.Fatal(r, e)
	}
	simple := `{"format_version":"1.2","resource_changes":[{"address":"thing.a","change":{"actions":["delete"]}}]}`
	r, e = ReviewSavedPlan([]byte(simple))
	if e != nil || r.Unexpected != 1 || !r.Blocked {
		t.Fatal("unreviewed delete")
	}
	r, e = ReviewSavedPlan([]byte(`{"baseline":` + simple + `,"plan":` + simple + `}`))
	if e != nil || r.Unexpected != 0 || r.Blocked {
		t.Fatal("matched delete")
	}
	for _, bad := range []string{simple + simple, strings.Replace(simple, "delete", "other", 1), strings.Replace(simple, "{", `{"complete":false,`, 1), strings.Replace(simple, "{", `{"errored":true,`, 1), strings.Replace(simple, "{", `{"RESOURCE_CHANGES":[],`, 1), strings.Replace(simple, "thing.a", "module.m.thing.a", 1)} {
		if _, e := ReviewSavedPlan([]byte(bad)); e == nil {
			t.Fatal("unsafe input accepted")
		}
	}
}
