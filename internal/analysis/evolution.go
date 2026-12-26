package analysis

import (
	"encoding/json"
	"regexp"
	"slices"
)

var evolutionProject = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

type EvolutionVMReview struct {
	VMs            int  `json:"vms"`
	Destructive    int  `json:"destructive"`
	OtherResources int  `json:"other_resources"`
	PlanBlocked    bool `json:"plan_blocked"`
}

// ReviewEvolutionVMs scopes only the VM subset. The risk gate still sees the entire plan.
func ReviewEvolutionVMs(project string, b []byte) (EvolutionVMReview, error) {
	type values struct {
		Project string `json:"project_id"`
	}
	var input struct {
		Changes []struct {
			Type, Mode string
			Provider   string `json:"provider_name"`
			Change     struct {
				Actions       []string
				Before, After *values
				Unknown       json.RawMessage `json:"after_unknown"`
			}
		} `json:"resource_changes"`
	}
	risk, err := ReviewSavedPlan(b)
	if err != nil || !evolutionProject.MatchString(project) || json.Unmarshal(b, &input) != nil || risk.Compared {
		return EvolutionVMReview{}, invalidEvidence
	}
	r := EvolutionVMReview{PlanBlocked: risk.Blocked}
	for _, row := range input.Changes {
		if row.Type == "" {
			return EvolutionVMReview{}, invalidEvidence
		}
		if row.Type != "cloudru_evolution_compute_vm" {
			r.OtherResources++
			continue
		}
		if row.Mode != "managed" || row.Provider != "registry.terraform.io/cloudru/cloud" && row.Provider != "registry.opentofu.org/cloudru/cloud" {
			return EvolutionVMReview{}, invalidEvidence
		}
		c := row.Change
		var unknown struct {
			Project bool `json:"project_id"`
		}
		if len(c.Unknown) > 0 && string(c.Unknown) != "false" && (json.Unmarshal(c.Unknown, &unknown) != nil || unknown.Project) {
			return EvolutionVMReview{}, invalidEvidence
		}
		if c.Before != nil && c.Before.Project != project || c.After != nil && c.After.Project != project ||
			c.Before == nil && !slices.Equal(c.Actions, []string{"create"}) ||
			c.After == nil && !slices.Equal(c.Actions, []string{"delete"}) && !slices.Equal(c.Actions, []string{"forget"}) {
			return EvolutionVMReview{}, invalidEvidence
		}
		r.VMs++
		if slices.Contains(c.Actions, "delete") || slices.Contains(c.Actions, "forget") {
			r.Destructive++
		}
	}
	if r.VMs == 0 {
		return EvolutionVMReview{}, invalidEvidence
	}
	return r, nil
}
