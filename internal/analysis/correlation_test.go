package analysis

import "testing"

func TestCorrelationRequiresTheSamePod(t *testing.T) {
	rows := []Evidence{{Pod: "api"}, {Pod: "worker"}}
	findings := CorrelateTelemetry(rows, []Telemetry{
		{Kind: "prometheus", Signals: map[string]int{"api": 1}},
		{Kind: "loki", Signals: map[string]int{"worker": 3}},
		{Kind: "grafana", Signals: map[string]int{"api": 2, "unrelated": 10}},
	})
	if len(findings) != 2 || rows[0].DownTargets != 1 || rows[0].ErrorLines != 0 || rows[0].Annotations != 2 ||
		rows[1].DownTargets != 0 || rows[1].ErrorLines != 3 || rows[1].Annotations != 0 {
		t.Fatalf("cross-pod correlation: %+v %+v", rows, findings)
	}
}
