package analysis

import (
	"encoding/json"
	"strings"
)

type RecapRisk struct {
	InventoryHosts int  `json:"inventory_hosts"`
	Reported       int  `json:"reported"`
	Missing        int  `json:"missing"`
	Tasks          int  `json:"tasks"`
	Changed        int  `json:"changed"`
	Failed         int  `json:"failed"`
	Unreachable    int  `json:"unreachable"`
	Diffs          int  `json:"diff_records"`
	Blocked        bool `json:"blocked"`
}

// ReviewRecap never exports hostnames, variables, task descriptions or diffs.
// Inventory must be an already exported, scoped --list JSON document.
func ReviewRecap(b []byte) (RecapRisk, error) {
	var data struct {
		Inventory map[string]json.RawMessage
		Check     json.RawMessage
	}
	var r RecapRisk
	if !uniqueInput(b) || json.Unmarshal(b, &data) != nil {
		return r, invalidEvidence
	}
	hosts := map[string]bool{}
	for group, raw := range data.Inventory {
		if group == "_meta" {
			continue
		}
		var entry struct{ Hosts []string }
		if json.Unmarshal(raw, &entry) != nil {
			return r, invalidEvidence
		}
		for _, host := range entry.Hosts {
			if strings.TrimSpace(host) == "" {
				return r, invalidEvidence
			}
			hosts[host] = true
		}
	}
	summary, err := Ansible(string(data.Check))
	var report struct {
		Stats map[string]struct{ Ok, Changed, Failures, Unreachable *int }
		Plays []struct {
			Tasks []struct {
				Hosts map[string]struct{ Diff json.RawMessage }
			}
		}
	}
	if err != nil || len(hosts) == 0 || json.Unmarshal(data.Check, &report) != nil || len(report.Stats) == 0 {
		return r, invalidEvidence
	}
	r.InventoryHosts = len(hosts)
	r.Reported = len(report.Stats)
	r.Missing = r.InventoryHosts - r.Reported
	r.Tasks = summary.Tasks
	seen := map[string]bool{}
	for _, p := range report.Plays {
		for _, task := range p.Tasks {
			for host, v := range task.Hosts {
				if !hosts[host] {
					return RecapRisk{}, invalidEvidence
				}
				seen[host] = true
				if len(v.Diff) > 0 && string(v.Diff) != "null" {
					r.Diffs++
				}
			}
		}
	}
	for host, v := range report.Stats {
		if !seen[host] {
			return RecapRisk{}, invalidEvidence
		}
		for _, n := range []*int{v.Ok, v.Changed, v.Failures, v.Unreachable} {
			if n == nil || *n < 0 || *n > 100000 {
				return RecapRisk{}, invalidEvidence
			}
		}
		r.Changed += *v.Changed
		r.Failed += *v.Failures
		r.Unreachable += *v.Unreachable
	}
	r.Blocked = r.Missing > 0 || r.Failed > 0 || r.Unreachable > 0 || summary.Failed > 0 || summary.Unreachable > 0
	return r, nil
}
