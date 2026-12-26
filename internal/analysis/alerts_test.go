package analysis

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func alertSample(t *testing.T) AlertFrame {
	t.Helper()
	b, e := os.ReadFile("../../examples/cloud/alert-stream.json")
	if e != nil {
		t.Fatal(e)
	}
	rs, e := ReplayAlerts(b)
	if e != nil || len(rs) != 2 || rs[0].Duplicates != 1 || !rs[1].Incidents[0].Quiet {
		t.Fatal(rs, e)
	}
	var fs []AlertFrame
	if e = json.Unmarshal(b, &fs); e != nil {
		t.Fatal(e)
	}
	return fs[0]
}
func TestAlertMatrix(t *testing.T) {
	sample := alertSample(t)
	for scope := 0; scope < 3; scope++ {
		for mask := 0; mask < 8; mask++ {
			for state := 0; state < 6; state++ {
				f := sample
				var rows []json.RawMessage
				if e := json.Unmarshal(f.Alerts, &rows); e != nil {
					t.Fatal(e)
				}
				f.Alerts = append(append([]byte("["), rows[0]...), ']')
				switch state {
				case 1:
					f.Alerts = bytes.ReplaceAll(f.Alerts, []byte("active"), []byte("suppressed"))
				case 2:
					f.Alerts = bytes.ReplaceAll(f.Alerts, []byte("01:00:00Z"), []byte("00:05:00Z"))
				case 3:
					f.Alerts = bytes.ReplaceAll(f.Alerts, []byte("active"), []byte("unknown"))
				case 4:
					f.Alerts = []byte("[]")
				case 5:
					f.Alerts = sample.Alerts
				}
				for i, p := range []*json.RawMessage{&f.Prometheus, &f.Loki, &f.Grafana} {
					if mask&(1<<i) == 0 {
						*p = nil
						continue
					}
					if scope == 1 || scope == 2 && i == 1 {
						*p = bytes.ReplaceAll(*p, []byte("api-0"), []byte("api-1"))
					}
				}
				var w AlertWindow
				r, e := w.Observe(f)
				b, _ := json.Marshal(r)
				if e != nil || bytes.Contains(b, []byte("CANARY")) || bytes.Contains(b, []byte("recover")) {
					t.Fatal(scope, mask, state, e)
				}
				if state != 0 && state != 5 {
					if len(r.Incidents) != 0 || state == 1 && r.Suppressed != 1 || state == 2 && r.Expired != 1 || state == 3 && r.Uncertain != 1 {
						t.Fatal(r)
					}
					continue
				}
				effective := mask
				if scope == 1 {
					effective = 0
				} else if scope == 2 {
					effective &^= 2
				}
				want := []string{"inspect_alert", "check_scrape", "review_logs", "align_pod_timeline", "review_deployment", "check_scrape", "review_logs", "align_pod_timeline"}[effective]
				if len(r.Incidents) != 1 || r.Incidents[0].Next != want || r.Duplicates != state/5 {
					t.Fatal(scope, mask, state, r)
				}
			}
		}
	}
}
func TestAlertStorm(t *testing.T) {
	f := alertSample(t)
	var rows []json.RawMessage
	if err := json.Unmarshal(f.Alerts, &rows); err != nil {
		t.Fatal(err)
	}
	for len(rows) < 1000 {
		rows = append(rows, rows[0])
	}
	var w AlertWindow
	f.Alerts, _ = json.Marshal(append(rows, rows[0]))
	if _, e := w.Observe(f); e == nil {
		t.Fatal("oversize")
	}
	f.Alerts, _ = json.Marshal(rows)
	r, e := w.Observe(f)
	if e != nil || len(r.Incidents) != 1 || r.Duplicates != 999 {
		t.Fatal(r, e)
	}
	if _, e = w.Observe(f); e == nil {
		t.Fatal("stale")
	}
	f.At = f.At.Add(10 * time.Minute)
	f.Loki = nil
	f.Prometheus = nil
	f.Grafana = nil
	f.Namespace = "other"
	if _, e = w.Observe(f); e == nil {
		t.Fatal("scope")
	}
	f.Namespace = "demo"
	r, e = w.Observe(f)
	if e != nil || r.Incidents[0].Quiet {
		t.Fatal(r, e)
	}
}

// Replay accepts untrusted snapshots. Keep a bounded, deterministic projection.
func FuzzAlertReplay(f *testing.F) {
	sample, err := os.ReadFile("../../examples/cloud/alert-stream.json")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(sample)
	f.Add([]byte(`[{"alerts":[],"alerts":null}]`))
	f.Add([]byte("[]"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			return
		}
		rows, e := ReplayAlerts(b)
		if e != nil {
			return
		}
		if len(rows) == 0 || len(rows) > 60 {
			t.Fatal("frame count")
		}
		for _, r := range rows {
			if len(r.Incidents) > 256 {
				t.Fatal("group count")
			}
		}
		raw, err := json.Marshal(rows)
		if err != nil || bytes.Contains(raw, []byte("SECRET_CANARY")) {
			t.Fatal("projection")
		}
	})
}
