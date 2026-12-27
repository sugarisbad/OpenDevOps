package taskapi

import (
	"context"
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testPolicy() SREPolicy {
	return SREPolicy{"lab", "demo", "api", "api-0", "release", "critical", 4, 10, 1, 60}
}
func sreJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func sampleSRE(at time.Time, n int) sreFrame {
	ready := true
	alerts := []any{}
	item := object{"fingerprint": "aaaaaaaaaaaaaaaa", "labels": object{"namespace": "demo", "alertname": "Down", "pod": "api-0", "service": "api", "severity": "critical", "environment": "lab", "incident": "release"}, "status": object{"state": "active"}, "startsAt": at.Add(-time.Minute), "endsAt": at.Add(time.Minute), "annotations": object{"summary": "CANARY"}}
	for range n {
		alerts = append(alerts, item)
	}
	prom := object{"status": "success", "data": object{"resultType": "matrix", "result": []any{object{"metric": object{"namespace": "demo", "pod": "api-0"}, "values": []any{[]any{at.Unix(), "1"}}}}}}
	return sreFrame{"lab", "api", "release", "api-0", 4, &ready, 200, analysis.AlertFrame{At: at, Namespace: "demo", Alerts: sreJSON(alerts), Prometheus: sreJSON(prom), Loki: json.RawMessage(`{"status":"success","data":{"resultType":"streams","result":[]}}`), Grafana: json.RawMessage("[]")}}
}
func TestSRERecovery(t *testing.T) {
	p := testPolicy()
	now := time.Unix(1800000000, 0).UTC()
	var history []SREEvent
	check := func(frame sreFrame, state string) SREEvent {
		t.Helper()
		e := p.evaluate(sreJSON(frame), now, history)
		if e.State != state || strings.Contains(string(sreJSON(e)), "CANARY") {
			t.Fatalf("%+v expected %s", e, state)
		}
		history = append(history, e)
		now = now.Add(10 * time.Second)
		return e
	}
	f := sampleSRE(now, 1000)
	f.HTTP = 502
	first := check(f, "degraded")
	if first.Groups != 1 || first.Duplicates != 999 || first.Proposal == "" {
		t.Fatal(first)
	}
	check(f, "stale")
	if check(sampleSRE(now, 1), "degraded").Proposal != "" {
		t.Fatal("cooldown")
	}
	f = sampleSRE(now, 0)
	f.Frame.Prometheus = nil
	check(f, "unknown")
	f = sampleSRE(now, 0)
	f.Revision++
	check(f, "scope_conflict")
	f = sampleSRE(now, 1)
	f.Frame.Alerts = []byte(strings.ReplaceAll(string(f.Frame.Alerts), "active", "suppressed"))
	check(f, "unknown")
	check(sampleSRE(now, 0), "confirming")
	check(sampleSRE(now, 0), "healthy")
	f = sampleSRE(now, 0)
	f.Frame.Loki = nil
	check(f, "unknown")
	p.Severity = "warning"
	f = sampleSRE(now, 0)
	f.HTTP = 502
	if check(f, "degraded").Proposal != "" {
		t.Fatal("severity")
	}
}
func TestSREDurable(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if os.Mkdir(dir, 0700) != nil {
		t.Fatal("mkdir")
	}
	put := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := testPolicy()
	p.Rounds = 2
	put("sre.json", sreJSON(p))
	put("sre-frame.json", sreJSON(sampleSRE(time.Now().UTC(), 1)))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := RunSRE(ctx, root, "demo", func(e SREEvent) error {
		if RunSRE(ctx, root, "demo", func(SREEvent) error { return nil }) == nil {
			t.Fatal("writer collision")
		}
		cancel()
		return nil
	}); err != context.Canceled {
		t.Fatal(err)
	}
	if v := SREStatus(root, "demo"); v.State != "degraded" || len(v.History) != 1 {
		t.Fatal(v)
	}
	put("sre.stop", nil)
	if RunSRE(t.Context(), root, "demo", func(SREEvent) error { return nil }) == nil || SREStatus(root, "demo").State != "stopped" {
		t.Fatal("stop ignored")
	}
	put("sre-history.json", []byte("{}"))
	if SREStatus(root, "demo").State != "unavailable" {
		t.Fatal("corrupt history")
	}
}
