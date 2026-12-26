package analysis

import (
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"time"
)

type AlertFrame struct {
	At         time.Time       `json:"at"`
	Namespace  string          `json:"namespace"`
	Alerts     json.RawMessage `json:"alerts"`
	Prometheus json.RawMessage `json:"prometheus,omitempty"`
	Loki       json.RawMessage `json:"loki,omitempty"`
	Grafana    json.RawMessage `json:"grafana,omitempty"`
}
type alertRow struct {
	Fingerprint      string
	StartsAt, EndsAt time.Time
	Labels           struct{ Namespace, Alertname, Service, Pod, Cluster string }
	Status           struct{ State string }
}
type AlertIncident struct {
	Group       int    `json:"group"`
	Active      int    `json:"active"`
	Pods        int    `json:"pods"`
	Down        int    `json:"down_targets"`
	Errors      int    `json:"error_lines"`
	Annotations int    `json:"annotations"`
	Correlated  int    `json:"correlated_pods"`
	Quiet       bool   `json:"quiet"`
	Next        string `json:"next_check"`
}
type AlertReport struct {
	At         time.Time       `json:"at"`
	Incidents  []AlertIncident `json:"incidents"`
	Duplicates int             `json:"duplicates"`
	Suppressed int             `json:"suppressed"`
	Uncertain  int             `json:"uncertain"`
	Expired    int             `json:"expired"`
	AtLimit    bool            `json:"at_limit"`
	Sources    []string        `json:"sources"`
}
type groupKey struct{ cluster, name, service, pod string }
type groupRecord struct {
	index int
	last  time.Time
}
type AlertWindow struct {
	namespace string
	at        time.Time
	groups    map[groupKey]groupRecord
}

var badAlert = errors.New("invalid, out-of-scope or excessive alert evidence")
var alertFingerprint = regexp.MustCompile("^[a-f0-9]{16}$")

// Observe joins only co-scoped pod evidence. Never infer recovery from absence.
func (w *AlertWindow) Observe(f AlertFrame) (AlertReport, error) {
	r := AlertReport{At: f.At.UTC(), Incidents: []AlertIncident{}, Sources: []string{"alertmanager"}}
	if !telemetryLabel.MatchString(f.Namespace) || f.At.IsZero() || !f.At.After(w.at) || w.namespace != "" && w.namespace != f.Namespace {
		return r, badAlert
	}
	var rows []alertRow
	if len(f.Alerts) > 2<<20 || !uniqueInput(f.Alerts) || json.Unmarshal(f.Alerts, &rows) != nil || rows == nil || len(rows) > 1000 {
		return r, badAlert
	}
	var summaries []Telemetry
	for _, item := range []struct {
		name string
		raw  json.RawMessage
	}{{"prometheus", f.Prometheus}, {"loki", f.Loki}, {"grafana", f.Grafana}} {
		if item.raw == nil {
			continue
		}
		if !uniqueInput(item.raw) {
			return r, badAlert
		}
		v, e := ParseTelemetry(item.name, string(item.raw), f.Namespace, f.At.Add(-5*time.Minute), f.At, 100)
		if e != nil {
			return r, badAlert
		}
		summaries = append(summaries, v)
		r.Sources = append(r.Sources, item.name)
		r.AtLimit = r.AtLimit || v.AtLimit
	}
	seen := map[string]alertRow{}
	groups := map[groupKey]map[string]bool{}
	counts := map[groupKey]int{}
	var order []groupKey
	var cluster string
	for i, v := range rows {
		l := v.Labels
		if i == 0 {
			cluster = l.Cluster
		}
		if l.Cluster != cluster || l.Namespace != f.Namespace || l.Alertname == "" || len(l.Alertname) > 128 || len(l.Cluster) > 128 || len(l.Service) > 128 || !alertFingerprint.MatchString(v.Fingerprint) || v.StartsAt.IsZero() || v.StartsAt.After(f.At) || v.EndsAt.Before(v.StartsAt) || l.Pod != "" && !telemetryPod(l.Pod) {
			return r, badAlert
		}
		if prev, ok := seen[v.Fingerprint]; ok {
			if v != prev {
				return r, badAlert
			}
			r.Duplicates++
			continue
		}
		seen[v.Fingerprint] = v
		if !v.EndsAt.After(f.At) {
			r.Expired++
			continue
		}
		switch v.Status.State {
		case "suppressed":
			r.Suppressed++
			continue
		case "active":
		default:
			r.Uncertain++
			continue
		}
		k := groupKey{cluster: l.Cluster, name: l.Alertname, service: l.Service}
		if l.Service == "" {
			k.pod = l.Pod
			if k.pod == "" {
				r.Uncertain++
				continue
			}
		}
		if groups[k] == nil {
			groups[k] = map[string]bool{}
			order = append(order, k)
		}
		counts[k]++
		if l.Pod != "" {
			groups[k][l.Pod] = true
		}
	}
	next := make(map[groupKey]groupRecord, len(w.groups))
	for k, v := range w.groups {
		next[k] = v
	}
	for _, k := range order {
		rec, ok := next[k]
		if !ok {
			if len(next) >= 256 {
				return r, badAlert
			}
			rec.index = len(next) + 1
		}
		g := AlertIncident{Group: rec.index, Active: counts[k], Pods: len(groups[k]), Next: "inspect_alert"}
		g.Quiet = ok && f.At.Sub(rec.last) < 10*time.Minute
		if !g.Quiet {
			rec.last = f.At
		}
		next[k] = rec
		var pods []Evidence
		for pod := range groups[k] {
			pods = append(pods, Evidence{Pod: pod})
		}
		CorrelateTelemetry(pods, summaries)
		for _, p := range pods {
			g.Down += p.DownTargets
			g.Errors += p.ErrorLines
			g.Annotations += p.Annotations
			if p.DownTargets > 0 && p.ErrorLines > 0 {
				g.Correlated++
			}
		}
		switch {
		case g.Correlated > 0:
			g.Next = "align_pod_timeline"
		case g.Down > 0:
			g.Next = "check_scrape"
		case g.Errors > 0:
			g.Next = "review_logs"
		case g.Annotations > 0:
			g.Next = "review_deployment"
		}
		r.Incidents = append(r.Incidents, g)
	}
	sort.Slice(r.Incidents, func(i, j int) bool { return r.Incidents[i].Group < r.Incidents[j].Group })
	w.groups = next
	w.namespace = f.Namespace
	w.at = f.At
	return r, nil
}
func ReplayAlerts(raw []byte) ([]AlertReport, error) {
	var frames []AlertFrame
	if !uniqueInput(raw) || json.Unmarshal(raw, &frames) != nil || len(frames) == 0 || len(frames) > 60 {
		return nil, badAlert
	}
	var window AlertWindow
	var out []AlertReport
	for _, f := range frames {
		r, e := window.Observe(f)
		if e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, nil
}

func DecodeAlertFrame(b []byte) (AlertFrame, error) {
	var f AlertFrame
	if !uniqueInput(b) || json.Unmarshal(b, &f) != nil || f.At.IsZero() {
		return f, badAlert
	}
	return f, nil
}
