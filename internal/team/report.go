package team

import (
	"slices"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

// Summary is the complete data boundary for one diagnostic tool. Never embed
// a planner.Result: even successful steps contain paths and target names.
type Summary struct {
	Assignment
	Rules  map[string]int `json:"rules"`
	Failed []planner.Kind `json:"failed,omitempty"`
}

func Summarize(o Observation) Summary {
	s := Summary{Assignment: Assignment{Role: o.Role}, Rules: map[string]int{}}
	for _, step := range o.Result.Steps {
		s.Checks = append(s.Checks, step.Kind)
		if step.Status != "ok" {
			s.Failed = append(s.Failed, step.Kind)
		}
	}
	for _, f := range o.Result.Findings {
		if analysis.RuleTitle(f.ID) != "" {
			s.Rules[f.ID]++
		}
	}
	return s
}

// Coordination describes only relationships within one approved batch.
// A deployed release and pod symptoms can coexist; neither overrides the other.
type Coordination struct {
	DeployedWithSymptoms int `json:"deployed_with_symptoms"`
	CorrelatedPods       int `json:"correlated_pods"`
}

func Coordinate(observations []Observation) Coordination {
	var rows []analysis.Evidence
	var signals []analysis.Telemetry
	for _, o := range observations {
		switch o.Role {
		case Rollout:
			rows = slices.Clone(o.Result.Evidence)
		case Telemetry:
			signals = o.Result.Telemetry
		}
	}
	var c Coordination
	for _, row := range rows {
		if row.Release != "" && strings.EqualFold(row.Status, "deployed") && (len(row.Containers) > 0 || len(row.Warnings) > 0) {
			c.DeployedWithSymptoms++
		}
	}
	// OBS001 and OBS002 belong to the telemetry specialist. Only count
	// the cross-specialist matches here, without duplicating either finding.
	for _, f := range analysis.CorrelateTelemetry(rows, signals) {
		if f.ID == "OBS003" {
			c.CorrelatedPods++
		}
	}
	return c
}
