package analysis

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEvolutionVMs(t *testing.T) {
	const id = "405d8375-3514-45ef-a649-92f41d709523"
	const raw = `{"format_version":"1.2","resource_changes":[{"address":"cloudru_evolution_compute_vm.demo","mode":"managed","type":"cloudru_evolution_compute_vm","provider_name":"registry.terraform.io/cloudru/cloud","name":"demo","change":{"actions":["delete","create"],"before":{"project_id":"405d8375-3514-45ef-a649-92f41d709523"},"after":{"project_id":"405d8375-3514-45ef-a649-92f41d709523"}}}]}`
	r, e := ReviewEvolutionVMs(id, []byte(strings.Replace(raw, "{", `{"secret":"CANARY",`, 1)))
	b, _ := json.Marshal(r)
	if e != nil || !r.PlanBlocked || r.VMs != 1 || r.Destructive != 1 || strings.Contains(string(b), "CANARY") {
		t.Fatal(r, e)
	}
	for _, bad := range []string{strings.Replace(raw, id, "wrong", 1), strings.Replace(raw, "cloudru/cloud", "other/cloud", 1), strings.Replace(raw, "after", "renamed", 1), strings.Replace(raw, `"after":`, `"after_unknown":{"project_id":true},"after":`, 1), strings.Replace(raw, "project_id", "project", 1), strings.Replace(raw, "resource_changes", "rows", 1)} {
		if _, err := ReviewEvolutionVMs(id, []byte(bad)); err == nil {
			t.Error("accepted malformed plan")
		}
	}
}
