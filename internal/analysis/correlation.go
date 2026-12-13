package analysis

// CorrelateTelemetry attaches only counts to already visible deployment
// evidence. All inputs must have been scoped to the same namespace and batch.
// The telemetry labels do not establish pod UID, chronology or causality.
func CorrelateTelemetry(evidence []Evidence, summaries []Telemetry) []Finding {
	var out []Finding
	for _, summary := range summaries {
		if len(summary.Signals) == 0 {
			continue
		}
		switch summary.Kind {
		case "prometheus":
			out = append(out, Finding{ID: "OBS001", Issue: summaryTitles["OBS001"],
				Action: "Check target discovery, scrape errors and the latest up samples before inferring an application outage."})
		case "loki":
			out = append(out, Finding{ID: "OBS002", Issue: summaryTitles["OBS002"],
				Action: "Review matching lines in the scoped log viewer and verify their severity and timestamps."})
		}
		for i := range evidence {
			row := &evidence[i]
			count := summary.Signals[row.Pod]
			switch summary.Kind {
			case "prometheus":
				row.DownTargets = count
			case "loki":
				row.ErrorLines = count
			case "grafana":
				row.Annotations = count
			}
		}
	}
	for _, row := range evidence {
		if row.DownTargets > 0 && row.ErrorLines > 0 {
			out = append(out, Finding{ID: "OBS003", Issue: summaryTitles["OBS003"], Resource: row.Pod,
				Action: "Verify the pod identity and align the deployment timeline, scrape errors and log timestamps. A name match alone does not establish a cause."})
		}
	}
	return out
}
