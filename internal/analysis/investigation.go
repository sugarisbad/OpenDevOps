package analysis

import (
	"context"
	"strings"
	"time"
)

// RankIncident receives catalog IDs only. No snapshot text crosses this boundary.
type RankIncident func(context.Context, []string) (string, error)
type IncidentTool string

const (
	scanIncident    IncidentTool = "diagnose"
	rankIncident    IncidentTool = "rank"
	inspectIncident IncidentTool = "catalog"
	verifyIncident  IncidentTool = "compare"
)

type IncidentEvent struct {
	Tool   IncidentTool `json:"tool"`
	Result string       `json:"result"`
}
type IncidentEvidence struct {
	Source string `json:"source"`
	Rule   string `json:"rule"`
	Line   int    `json:"line"`
}
type Investigation struct {
	Advice   string             `json:"advice,omitempty"`
	State    string             `json:"state"`
	Plan     []IncidentTool     `json:"plan"`
	Journal  []IncidentEvent    `json:"journal"`
	Evidence []IncidentEvidence `json:"evidence"`
	Priority string             `json:"priority,omitempty"`
	Title    string             `json:"title,omitempty"`
	Next     string             `json:"next,omitempty"`
}
type IncidentPolicy struct {
	Budget     int
	AllowLocal bool
}

// Investigate compares user-ordered, unverified snapshots. It never certifies health.
func Investigate(ctx context.Context, first, follow string, p IncidentPolicy, rank RankIncident) Investigation {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r := Investigation{Plan: []IncidentTool{scanIncident}, Evidence: []IncidentEvidence{}}
	if rank != nil {
		r.Plan = append(r.Plan, rankIncident)
	}
	r.Plan = append(r.Plan, inspectIncident, verifyIncident)
	stop := func(reason string) Investigation {
		r.State = "stopped"
		r.Next = reason
		r.Journal = append(r.Journal, IncidentEvent{"stop", reason})
		return r
	}
	if p.Budget < 1 || p.Budget > 5 || len(first)+len(follow) > 65536 || strings.Count(first, "\n")+strings.Count(follow, "\n") > 1024 || rank != nil && !p.AllowLocal {
		return stop("policy_denied")
	}
	remaining := p.Budget
	step := func(tool IncidentTool) bool {
		if ctx.Err() != nil {
			r = stop("cancelled")
			return false
		}
		if remaining == 0 {
			r = stop("budget_exhausted")
			return false
		}
		remaining--
		r.Journal = append(r.Journal, IncidentEvent{tool, "started"})
		return true
	}
	result := func(value string) { r.Journal[len(r.Journal)-1].Result = value }
	scan := func(source, raw string) []string {
		var ids []string
		for _, f := range Diagnose(raw, false) {
			if RuleTitle(f.ID) == "" {
				continue
			}
			ids = append(ids, f.ID)
			r.Evidence = append(r.Evidence, IncidentEvidence{source, f.ID, f.Line})
		}
		return ids
	}
	if !step(scanIncident) {
		return r
	}
	ids := scan("input", first)
	result("scanned")
	if ctx.Err() != nil {
		return stop("cancelled")
	}
	if len(ids) == 0 {
		result("no_match")
		r.State = "clarify"
		r.Next = "provide_incident_log"
		return r
	}
	r.Priority = ids[0]
	if rank != nil && len(ids) >= 2 && len(ids) <= 10 {
		for attempt := 0; attempt < 2; attempt++ {
			if !step(rankIncident) {
				return r
			}
			call, end := context.WithTimeout(ctx, time.Second)
			id, err := rank(call, append([]string(nil), ids...))
			expired := call.Err() != nil
			end()
			result("fallback")
			if ctx.Err() != nil {
				return stop("cancelled")
			}
			if err != nil || expired {
				if attempt == 0 && remaining >= 3 {
					result("retry")
					continue
				}
				break
			}
			for _, allowed := range ids {
				if id == allowed {
					r.Priority = id
					result("advisory")
					break
				}
			}
			break
		}
	}
	if !step(inspectIncident) {
		return r
	}
	r.Title = RuleTitle(r.Priority)
	for _, rule := range incidentRules {
		if rule.id == r.Priority {
			r.Advice = rule.action
			break
		}
	}
	result(r.Priority)
	if !step(verifyIncident) {
		return r
	}
	r.State = "clarify"
	if strings.TrimSpace(follow) == "" {
		result("missing")
		r.Next = "provide_followup_log"
		return r
	}
	after := scan("followup", follow)
	if ctx.Err() != nil {
		return stop("cancelled")
	}
	for _, id := range after {
		if id == r.Priority {
			result("signal_in_both")
			r.State = "persistent"
			r.Next = "inspect_affected_component"
			return r
		}
	}
	result("not_confirmed")
	r.Next = "verify_service_health"
	return r
}
