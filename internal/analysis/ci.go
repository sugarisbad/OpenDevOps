package analysis

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// CISummary counts each job once. Problems are in report order.
type CISummary struct {
	Total     int     `json:"total"`
	Passed    int     `json:"passed"`
	Failed    int     `json:"failed"`
	Cancelled int     `json:"cancelled"`
	Skipped   int     `json:"skipped"`
	Pending   int     `json:"pending"`
	Problems  []CIJob `json:"problems"`
}

type CIJob struct {
	Name       string   `json:"name"`
	Conclusion string   `json:"conclusion"`
	Steps      []string `json:"steps"`
}

// CI accepts a GitHub Actions REST job list, gh run view --json jobs,
// or the jobs array itself. Never decode logs, annotations or runner details.
func CI(raw string) (*CISummary, error) {
	var report struct {
		TotalCount *int `json:"total_count"`
		Jobs       []struct {
			Name, Status, Conclusion string
			Steps                    []struct{ Name, Conclusion string }
		}
	}
	raw = strings.TrimSpace(raw)
	var target any = &report
	if strings.HasPrefix(raw, "[") {
		target = &report.Jobs
	}
	invalid := errors.New("expected GitHub Actions JSON with a non-empty array of named jobs")
	if json.Unmarshal([]byte(raw), target) != nil || report.Jobs == nil {
		return nil, invalid
	}
	if report.TotalCount != nil && *report.TotalCount != len(report.Jobs) {
		return nil, errors.New("incomplete GitHub Actions report: jobs do not match total_count; include all pages")
	}
	if len(report.Jobs) == 0 {
		return nil, invalid
	}

	s := &CISummary{Total: len(report.Jobs), Problems: []CIJob{}}
	for _, job := range report.Jobs {
		if strings.TrimSpace(job.Name) == "" {
			return nil, invalid
		}
		// Simple arrays can omit status. An explicit nonterminal status
		// takes precedence over a stale conclusion.
		result := job.Conclusion
		if job.Status != "" && job.Status != "completed" {
			result = "pending"
		}
		steps := []string{}
		switch result {
		case "success":
			s.Passed++
			continue
		case "skipped", "neutral":
			s.Skipped++
			continue
		case "failure", "timed_out", "startup_failure":
			s.Failed++
			for _, step := range job.Steps {
				if step.Conclusion == "failure" || step.Conclusion == "timed_out" {
					steps = append(steps, ciLabel(step.Name))
				}
			}
		case "cancelled":
			s.Cancelled++
		default:
			// Includes null, action_required, stale and unfamiliar values.
			result = "pending"
			s.Pending++
		}
		s.Problems = append(s.Problems, CIJob{Name: ciLabel(job.Name), Conclusion: result, Steps: steps})
	}
	return s, nil
}

// Step names can be generated from shell commands. Hide the whole label for
// assignments, URLs, workflow expressions, credentials and workflow commands.
var ciSensitive = regexp.MustCompile(`(?i)=|://|::|\$\{|[^\s:]+:[^\s@]+@|` +
	`gh[pousr]_|github_pat_|\bsk-|AKIA[A-Z0-9]{16}|bearer|password|passwd|secret|token|credential|authorization|api[-_ ]?key|private[-_ ]?key`)

func ciLabel(name string) string {
	if ciSensitive.MatchString(name) {
		return "[redacted]"
	}
	const limit = 120
	var display []rune
	for _, r := range name {
		if len(display) == limit {
			display[limit-1] = '…'
			break
		}
		if !unicode.IsPrint(r) {
			r = ' '
		}
		display = append(display, r)
	}
	if label := strings.TrimSpace(string(display)); label != "" {
		return label
	}
	return "[redacted]"
}

// Findings deliberately keeps local job and step names out of advisor input.
func (s CISummary) Findings() []Finding {
	out := []Finding{}
	if s.Failed > 0 {
		out = append(out, Finding{ID: "CI002", Issue: "CI jobs failed or timed out",
			Action: "Inspect the first failing step and its logs, then fix the failure or investigate the timeout before rerunning."})
	}
	if s.Cancelled > 0 {
		out = append(out, Finding{ID: "CI003", Issue: "CI jobs were cancelled",
			Action: "Check for a newer run or a concurrency cancellation before rerunning required jobs."})
	}
	if s.Pending > 0 {
		out = append(out, Finding{ID: "CI004", Issue: "CI jobs are incomplete",
			Action: "Check runner availability and pending approvals, then refresh the report after the jobs finish."})
	}
	return out
}
