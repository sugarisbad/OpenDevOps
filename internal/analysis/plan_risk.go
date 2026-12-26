package analysis

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

var invalidEvidence = errors.New("invalid, ambiguous or unsupported review input")

// Reject duplicate keys (including case variants matched by encoding/json)
// and excessively deep inputs before interpreting security-sensitive actions.
// UniqueJSON checks bounded inputs for duplicate keys and invalid encoding.
func UniqueJSON(b []byte) bool { return uniqueInput(b) }

func uniqueInput(b []byte) bool {
	if len(b) > 2<<20 || !utf8.Valid(b) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 80 {
			return false
		}
		v, e := d.Token()
		if e != nil {
			return false
		}
		delim, ok := v.(json.Delim)
		if !ok {
			return true
		}
		keys := map[string]bool{}
		for d.More() {
			if delim == '{' {
				key, err := d.Token()
				k, ok := key.(string)
				k = strings.ToLower(k)
				if err != nil || !ok || keys[k] {
					return false
				}
				keys[k] = true
			}
			if !walk(depth + 1) {
				return false
			}
		}
		_, e = d.Token()
		return e == nil
	}
	if !walk(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

type ModuleImpact struct {
	Root        bool `json:"root"`
	Resources   int  `json:"resources"`
	Destructive int  `json:"destructive"`
	Unexpected  int  `json:"unexpected"`
}
type PlanRisk struct {
	Summary    TerraformSummary `json:"summary"`
	Modules    []ModuleImpact   `json:"modules"`
	Drift      int              `json:"drift"`
	Unexpected int              `json:"unexpected"`
	Compared   bool             `json:"compared"`
	Blocked    bool             `json:"blocked"`
}

func ReviewSavedPlan(b []byte) (PlanRisk, error) {
	var input struct{ Plan, Baseline json.RawMessage }
	if !uniqueInput(b) || json.Unmarshal(b, &input) != nil {
		return PlanRisk{}, invalidEvidence
	}
	if input.Plan != nil {
		var keys map[string]json.RawMessage
		if json.Unmarshal(b, &keys) != nil {
			return PlanRisk{}, invalidEvidence
		}
		for k := range keys {
			if k != "plan" && k != "baseline" {
				return PlanRisk{}, invalidEvidence
			}
		}
	}
	if input.Plan == nil {
		if input.Baseline != nil {
			return PlanRisk{}, invalidEvidence
		}
		input.Plan = b
	}
	type item struct {
		planIdentity
		Module string `json:"module_address"`
		Change struct{ Actions []string }
	}
	parse := func(raw []byte) (PlanRisk, map[planIdentity][]string, []item, error) {
		var plan struct {
			Changes  []item `json:"resource_changes"`
			Drift    []item `json:"resource_drift"`
			Errored  bool
			Complete *bool
			Deferred []json.RawMessage `json:"deferred_changes"`
		}
		idx := map[planIdentity][]string{}
		summary, err := summarizePlan(string(raw), "IaC", idx)
		if err != nil || json.Unmarshal(raw, &plan) != nil || plan.Errored || plan.Complete != nil && !*plan.Complete || len(plan.Deferred) > 0 {
			return PlanRisk{}, nil, nil, invalidEvidence
		}
		if len(plan.Drift) > 0 {
			d, _ := json.Marshal(map[string]any{"format_version": "1.0", "resource_changes": plan.Drift})
			if _, e := summarizePlan(string(d), "drift", map[planIdentity][]string{}); e != nil {
				return PlanRisk{}, nil, nil, invalidEvidence
			}
		}
		return PlanRisk{Summary: *summary, Drift: len(plan.Drift)}, idx, plan.Changes, nil
	}
	r, _, items, e := parse(input.Plan)
	if e != nil {
		return PlanRisk{}, e
	}
	var old map[planIdentity][]string
	if input.Baseline != nil {
		_, old, _, e = parse(input.Baseline)
		if e != nil {
			return PlanRisk{}, e
		}
		r.Compared = true
	}
	groups := map[string]int{}
	for _, v := range items {
		if v.Module != "" && (!strings.HasPrefix(v.Module, "module.") || !strings.HasPrefix(v.Address, v.Module+".")) || v.Module == "" && strings.HasPrefix(v.Address, "module.") {
			return PlanRisk{}, invalidEvidence
		}
		i, ok := groups[v.Module]
		if !ok {
			i = len(r.Modules)
			groups[v.Module] = i
			r.Modules = append(r.Modules, ModuleImpact{Root: v.Module == ""})
		}
		m := &r.Modules[i]
		m.Resources++
		a := v.Change.Actions
		if slices.Contains(a, "delete") || slices.Contains(a, "forget") {
			m.Destructive++
			if !slices.Equal(a, old[v.planIdentity]) {
				m.Unexpected++
				r.Unexpected++
			}
		}
	}
	r.Blocked = r.Unexpected != 0 || r.Drift != 0
	return r, nil
}
