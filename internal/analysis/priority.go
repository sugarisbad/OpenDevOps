package analysis

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Priority is a recommendation for further inspection, never a recovery verdict.
type Priority struct {
	State    string `json:"state"`
	ID       string `json:"id,omitempty"`
	Reason   string `json:"reason"`
	Request  string `json:"request,omitempty"`
	Excluded int    `json:"excluded"`
}

type observation struct {
	Scope    string
	Revision string
	Source   string
	At       time.Time
	State    string
	Line     string
}

var evidenceID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_./:-]{0,127}$")

// Prioritize compares a single immutable workload identity and revision at a
// caller-selected reference time. A later sample never silently resolves a conflict.
func Prioritize(raw []byte, now time.Time) (Priority, []Finding, error) {
	var frame struct {
		Scope        string
		Revision     string
		Observations []observation
	}
	invalid := errors.New("expected a bounded priority snapshot with scope, revision and observations")
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !uniqueInput(raw) || decoder.Decode(&frame) != nil || now.IsZero() || !evidenceID.MatchString(frame.Scope) || !evidenceID.MatchString(frame.Revision) || frame.Observations == nil || len(frame.Observations) > 128 {
		return Priority{}, nil, invalid
	}
	out := Priority{State: "needs_evidence"}
	candidates := map[string]Finding{}
	healthy, missing, unknown, future := false, false, false, false
	for _, v := range frame.Observations {
		if len(v.Line) > 2048 || strings.ContainsAny(v.Line, "\r\n\x00") {
			return Priority{}, nil, invalid
		}
		if !evidenceID.MatchString(v.Scope) || !evidenceID.MatchString(v.Revision) || !evidenceID.MatchString(v.Source) || v.At.IsZero() {
			missing = true
			out.Excluded++
			continue
		}
		if v.Scope != frame.Scope || v.Revision != frame.Revision || now.Sub(v.At) > 5*time.Minute {
			out.Excluded++
			continue
		}
		if v.At.After(now) {
			future = true
			out.Excluded++
			continue
		}
		findings := Diagnose(v.Line, false)
		switch v.State {
		case "healthy":
			healthy = true
			if len(findings) > 0 {
				unknown = true
			}
		case "active":
			if len(findings) == 0 {
				unknown = true
			}
			for _, f := range findings {
				f.Line = 0
				candidates[f.ID] = f
			}
		default:
			unknown = true
		}
	}
	ids := make([]string, 0, len(candidates))
	for id := range candidates {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	findings := make([]Finding, 0, len(ids))
	for _, id := range ids {
		findings = append(findings, candidates[id])
	}
	switch {
	case missing:
		out.Reason = "unattributed"
		out.Request = "Provide a source, collection time, workload UID and revision for every observation."
	case future:
		out.Reason = "clock_skew"
		out.Request = "Check the source clock and collect another snapshot."
	case unknown:
		out.Reason = "incomplete"
		out.Request = "Check the raw status and collect a recognized event or explicit health observation."
	case healthy && len(ids) > 0:
		out.Reason = "conflict"
		out.Request = "Recheck health and active events for the same workload and revision."
	case len(ids) == 0 && healthy:
		out.State = "no_priority"
		out.Reason = "healthy_sample"
	case len(ids) == 0:
		out.Reason = "no_current_sample"
		out.Request = "Collect a sample for this UID and revision within five minutes of the reference time."
	default:
		// Suppress wrappers only when a more specific finding exists. Distinct
		// blockers cannot be ordered without ownership or causal evidence.
		var specific []string
		for _, id := range ids {
			if len(ids) > 1 && (id == "HELM001" || id == "HELM002") {
				continue
			}
			if _, oom := candidates["POD003"]; oom && (id == "POD001" || id == "CTR001") {
				continue
			}
			specific = append(specific, id)
		}
		if len(specific) == 1 {
			out.State = "check"
			out.ID = specific[0]
			out.Reason = "scoped_signal"
			out.Request = candidates[out.ID].Action
		} else {
			out.Reason = "competing_signals"
			out.Request = "Collect container identity, termination reason and a timestamped event sequence to separate blockers."
		}
	}
	return out, findings, nil
}
