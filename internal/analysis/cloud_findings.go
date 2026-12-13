package analysis

// Findings counts affected provider scopes, not individual instances.
func (s Inventory) Findings() []Finding {
	var out []Finding
	if s.Failed > 0 {
		out = append(out, Finding{ID: "CLOUD001", Issue: s.Provider + ": " + summaryTitles["CLOUD001"],
			Action: "Check instance status details and provider events in the selected scope before considering recovery."})
	}
	if s.Unknown > 0 {
		out = append(out, Finding{ID: "CLOUD002", Issue: s.Provider + ": " + summaryTitles["CLOUD002"],
			Action: "Verify status visibility, provider state and pending checks before assessing availability."})
	}
	return out
}
