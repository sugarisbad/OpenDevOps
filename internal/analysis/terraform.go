package analysis

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// TerraformSummary deliberately excludes addresses, variables, before/after
// values and outputs. A replacement counts once, regardless of action order.
type TerraformSummary struct {
	Create  int `json:"create"`
	Update  int `json:"update"`
	Delete  int `json:"delete"`
	Replace int `json:"replace"`
	Read    int `json:"read"`
	NoOp    int `json:"no_op"`
	Forget  int `json:"forget"`
}

// PlanComparison counts identical action sequences as matched and differing
// sequences on the same resource identity as changed.
type PlanComparison struct {
	Terraform     TerraformSummary `json:"terraform"`
	OpenTofu      TerraformSummary `json:"opentofu"`
	Matched       int              `json:"matched"`
	Changed       int              `json:"changed"`
	OnlyTerraform int              `json:"only_terraform"`
	OnlyOpenTofu  int              `json:"only_opentofu"`
}

func (c PlanComparison) Different() bool {
	return c.Changed != 0 || c.OnlyTerraform != 0 || c.OnlyOpenTofu != 0
}

type planIdentity struct {
	Address string `json:"address"`
	Deposed string `json:"deposed"`
}

func Terraform(raw string) (*TerraformSummary, error) {
	return summarizePlan(raw, "Terraform", nil)
}

func OpenTofu(raw string) (*TerraformSummary, error) {
	return summarizePlan(raw, "OpenTofu", nil)
}

// ComparePlans compares ordered actions by address and optional deposed key.
// Resource values are ignored, and identities stay local to the comparison.
func ComparePlans(terraform, opentofu string) (*PlanComparison, error) {
	tfActions := make(map[planIdentity][]string)
	tf, err := summarizePlan(terraform, "Terraform", tfActions)
	if err != nil {
		return nil, err
	}
	tofuActions := make(map[planIdentity][]string)
	tofu, err := summarizePlan(opentofu, "OpenTofu", tofuActions)
	if err != nil {
		return nil, err
	}

	result := &PlanComparison{Terraform: *tf, OpenTofu: *tofu}
	for id, actions := range tfActions {
		other, ok := tofuActions[id]
		if !ok {
			result.OnlyTerraform++
			continue
		}
		if slices.Equal(actions, other) {
			result.Matched++
		} else {
			result.Changed++
		}
		delete(tofuActions, id)
	}
	result.OnlyOpenTofu = len(tofuActions)
	return result, nil
}

var planFormat = regexp.MustCompile(`^1\.[0-9]+$`)

// A standalone summary needs no resource identities. When indexing actions
// for comparison, require an unambiguous identity for every entry.
func summarizePlan(raw, tool string, index map[planIdentity][]string) (*TerraformSummary, error) {
	var plan struct {
		Format  string `json:"format_version"`
		Changes []struct {
			planIdentity
			Change struct{ Actions []string }
		} `json:"resource_changes"`
	}
	if json.Unmarshal([]byte(raw), &plan) != nil || !planFormat.MatchString(plan.Format) || plan.Changes == nil {
		return nil, fmt.Errorf("expected %s show JSON with format_version 1.x and a resource_changes array", tool)
	}
	var s TerraformSummary
	for _, resource := range plan.Changes {
		actions := resource.Change.Actions
		if index != nil {
			id := resource.planIdentity
			if strings.TrimSpace(id.Address) == "" {
				return nil, fmt.Errorf("missing %s resource address", tool)
			}
			if _, exists := index[id]; exists {
				return nil, fmt.Errorf("duplicate %s resource identity", tool)
			}
			index[id] = actions
		}
		switch {
		case slices.Equal(actions, []string{"create"}):
			s.Create++
		case slices.Equal(actions, []string{"update"}):
			s.Update++
		case slices.Equal(actions, []string{"delete"}):
			s.Delete++
		case slices.Equal(actions, []string{"create", "delete"}), slices.Equal(actions, []string{"delete", "create"}):
			s.Replace++
		case slices.Equal(actions, []string{"read"}):
			s.Read++
		case slices.Equal(actions, []string{"no-op"}):
			s.NoOp++
		case slices.Equal(actions, []string{"forget"}):
			s.Forget++
		default:
			return nil, fmt.Errorf("unsupported %s resource action sequence", tool)
		}
	}
	return &s, nil
}
