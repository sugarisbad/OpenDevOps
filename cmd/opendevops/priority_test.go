package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestPriorityCLI(t *testing.T) {
	type row map[string]string
	event := func(line string) row {
		return row{"scope": "ops/payment/uid3", "revision": "r43", "source": "watch", "at": "2026-04-01T02:00:00Z", "state": "active", "line": line}
	}
	stale := event("ImagePullBackOff")
	stale["at"] = "2026-04-01T01:59:59Z"
	other := event("ErrImagePull")
	other["scope"] = "ops/payment/uid4"
	skew := event("Readiness probe failed")
	skew["at"] = "2026-04-01T02:05:01Z"
	missing := event("FailedScheduling")
	delete(missing, "source")
	healthy := event("")
	healthy["state"] = "healthy"
	problem := event("FailedScheduling CANARY")
	for _, tc := range []struct {
		obs        []row
		reason, id string
	}{
		{[]row{stale, other}, "no_current_sample", ""},
		{[]row{skew}, "clock_skew", ""},
		{[]row{healthy}, "healthy_sample", ""},
		{[]row{healthy, problem}, "conflict", ""},
		{[]row{problem, missing}, "unattributed", ""},
		{[]row{problem, event("Liveness probe failed")}, "competing_signals", ""},
		{[]row{problem, problem, other, stale, event("ROLLBACK FAILED: wait")}, "scoped_signal", "POD004"},
		{[]row{event("unknown status")}, "incomplete", ""},
	} {
		raw, _ := json.Marshal(map[string]any{"scope": "ops/payment/uid3", "revision": "r43", "observations": tc.obs})
		var out, err bytes.Buffer
		code := run(context.Background(), []string{"diagnose", "--priority", "--file", "-", "--as-of", "2026-04-01T02:05:00Z", "--json"}, bytes.NewReader(raw), &out, &err)
		var r report
		if code != 0 || json.Unmarshal(out.Bytes(), &r) != nil || r.Priority == nil || r.Priority.Reason != tc.reason || r.Priority.ID != tc.id || strings.Contains(out.String()+err.String(), "CANARY") {
			t.Fatal(code, tc.reason, out.String(), err.String())
		}
	}
	for _, raw := range []string{`{"scope":"x","scope":"y","observations":[],"revision":"1"}`, `{"scope":"x","revision":"1","observations":[],"extra":1}`, `CANARY`} {
		var b bytes.Buffer
		if run(context.Background(), []string{"diagnose", "--priority", "--file", "-"}, strings.NewReader(raw), &b, &b) != 2 || strings.Contains(b.String(), "CANARY") {
			t.Fatal("invalid accepted")
		}
	}
}
