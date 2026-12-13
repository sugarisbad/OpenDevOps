package analysis

import (
	"encoding/json"
	"errors"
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

func Terraform(input string) (*TerraformSummary, error) {
	var plan struct {
		Format  string `json:"format_version"`
		Changes []struct {
			Change struct{ Actions []string }
		} `json:"resource_changes"`
	}
	if json.Unmarshal([]byte(input), &plan) != nil || !strings.HasPrefix(plan.Format, "1.") || plan.Changes == nil {
		return nil, errors.New("expected Terraform show JSON with format_version 1.x and a resource_changes array")
	}
	var s TerraformSummary
	for _, resource := range plan.Changes {
		switch strings.Join(resource.Change.Actions, ",") {
		case "create":
			s.Create++
		case "update":
			s.Update++
		case "delete":
			s.Delete++
		case "create,delete", "delete,create":
			s.Replace++
		case "read":
			s.Read++
		case "no-op":
			s.NoOp++
		case "forget":
			s.Forget++
		default:
			return nil, errors.New("unsupported Terraform resource action sequence")
		}
	}
	return &s, nil
}
