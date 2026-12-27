package taskapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

type SREPolicy struct {
	Environment, Namespace, Workload, Pod, Incident, Severity string
	Revision, IntervalSeconds, Rounds, CooldownSeconds        int
}
type sreFrame struct {
	Environment, Workload, Incident, Pod string
	Revision                             int
	Ready                                *bool
	HTTP                                 int
	Frame                                analysis.AlertFrame
}
type SREEvent struct {
	HTTP       int       `json:"http,omitempty"`
	At         time.Time `json:"at"`
	Sample     time.Time `json:"sample"`
	State      string    `json:"state"`
	Proposal   string    `json:"proposal,omitempty"`
	Groups     int       `json:"groups"`
	Correlated int       `json:"correlated"`
	Duplicates int       `json:"duplicates"`
	Suppressed int       `json:"suppressed"`
	Sources    []string  `json:"sources,omitempty"`
}
type SREView struct {
	LastProposal time.Time  `json:"last_proposal"`
	Policy       SREPolicy  `json:"policy"`
	State        string     `json:"state"`
	History      []SREEvent `json:"history"`
}

var errSRE = errors.New("check SRE scope, policy, stop file, audit integrity or writer lock")

func sreDecode(raw []byte, v any) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return analysis.UniqueJSON(raw) && d.Decode(v) == nil
}
func (p SREPolicy) valid() bool {
	return projectName.MatchString(p.Environment) && dnsPart.MatchString(p.Namespace) && dnsPart.MatchString(p.Workload) && dnsPart.MatchString(p.Pod) && projectName.MatchString(p.Incident) && (p.Severity == "warning" || p.Severity == "critical") && p.Revision > 0 && p.Rounds >= 1 && p.Rounds <= 60 && p.IntervalSeconds >= 10 && p.IntervalSeconds <= 3600 && p.CooldownSeconds >= 10 && p.CooldownSeconds <= 86400
}

func (p SREPolicy) evaluate(raw []byte, now time.Time, history []SREEvent) SREEvent {
	e := SREEvent{At: now, State: "unknown"}
	var f sreFrame
	if !sreDecode(raw, &f) || f.Ready == nil || f.HTTP < 100 || f.HTTP > 599 {
		return e
	}
	if f.Environment != p.Environment || f.Workload != p.Workload || f.Incident != p.Incident || f.Pod != p.Pod || f.Revision != p.Revision || f.Frame.Namespace != p.Namespace {
		e.State = "scope_conflict"
		return e
	}
	at := f.Frame.At
	var last, proposed time.Time
	for _, v := range history {
		if v.Sample.After(last) {
			last = v.Sample
		}
		if v.Proposal != "" {
			proposed = v.At
		}
	}
	if at.After(now) || now.Sub(at) > 90*time.Second || !at.After(last) {
		e.State = "stale"
		return e
	}
	e.HTTP = f.HTTP
	var alerts []struct {
		Labels struct{ Service, Pod, Environment, Severity, Incident string }
	}
	if json.Unmarshal(f.Frame.Alerts, &alerts) != nil {
		return e
	}
	for _, a := range alerts {
		l := a.Labels
		if l.Service != p.Workload || l.Pod != p.Pod || l.Environment != p.Environment || l.Severity != p.Severity || l.Incident != p.Incident {
			e.State = "scope_conflict"
			return e
		}
	}
	var window analysis.AlertWindow
	report, err := window.Observe(f.Frame)
	if err != nil {
		return e
	}
	e.Sample = at
	e.Groups = len(report.Incidents)
	e.Duplicates = report.Duplicates
	e.Suppressed = report.Suppressed
	e.Sources = report.Sources
	for _, g := range report.Incidents {
		e.Correlated += g.Correlated
	}
	if !*f.Ready || f.HTTP >= 500 || e.Groups > 0 {
		e.State = "degraded"
		if p.Severity == "critical" && now.Sub(proposed) >= time.Duration(p.CooldownSeconds)*time.Second {
			e.Proposal = "review_readiness_and_service_diff_dry_run"
		}
		return e
	}
	if f.HTTP != 200 || e.Suppressed > 0 || report.Uncertain > 0 || report.AtLimit || len(e.Sources) != 4 || !positiveSignals(f) {
		return e
	}
	e.State = "confirming"
	if n := len(history); n > 0 {
		prev := history[n-1]
		if (prev.State == "confirming" || prev.State == "healthy") && at.Sub(prev.Sample) >= time.Duration(p.IntervalSeconds)*time.Second && at.Sub(prev.Sample) <= 2*time.Duration(p.IntervalSeconds)*time.Second {
			e.State = "healthy"
		}
	}
	return e
}

func positiveSignals(f sreFrame) bool {
	var prom struct {
		Data struct {
			Result []struct {
				Metric struct{ Pod, Namespace string }
				Values [][]json.RawMessage
			}
		}
	}
	var logs struct {
		Data struct{ Result []json.RawMessage }
	}
	if json.Unmarshal(f.Frame.Prometheus, &prom) != nil || len(prom.Data.Result) != 1 || json.Unmarshal(f.Frame.Loki, &logs) != nil || logs.Data.Result == nil || len(logs.Data.Result) != 0 {
		return false
	}
	row := prom.Data.Result[0]
	if row.Metric.Pod != f.Pod || row.Metric.Namespace != f.Frame.Namespace || len(row.Values) == 0 {
		return false
	}
	last := int64(0)
	for _, v := range row.Values {
		if len(v) != 2 || string(v[1]) != "\"1\"" {
			return false
		}
		ts, err := strconv.ParseInt(string(v[0]), 10, 64)
		if err != nil || ts <= last || ts > f.Frame.At.Unix() {
			return false
		}
		last = ts
	}
	return f.Frame.At.Unix()-last < 10
}

type sreRecord struct {
	View SREView
	Hash string
}

func sreHash(v SREView) string { raw, _ := json.Marshal(v); return digest(string(raw)) }
func sreLoad(root, project string) (SREView, error) {
	v := SREView{State: "idle"}
	dir := filepath.Join(root, project)
	st, err := os.Lstat(dir)
	if !filepath.IsAbs(root) || !projectName.MatchString(project) || err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || !sreDecode(boundedFile(dir, "sre.json"), &v.Policy) || !v.Policy.valid() {
		return SREView{}, errSRE
	}
	if _, err := os.Lstat(filepath.Join(dir, "sre-history.json")); os.IsNotExist(err) {
		return v, nil
	}
	var rec sreRecord
	if !sreDecode(boundedFile(dir, "sre-history.json"), &rec) || rec.View.Policy != v.Policy || rec.Hash != sreHash(rec.View) || len(rec.View.History) > 256 {
		return SREView{}, errSRE
	}
	return rec.View, nil
}
func sreStopped(dir string) bool {
	_, e := os.Lstat(filepath.Join(dir, "sre.stop"))
	return !os.IsNotExist(e)
}
func SREStatus(root, project string) SREView {
	v, err := sreLoad(root, project)
	if err != nil {
		return SREView{State: "unavailable"}
	}
	dir := filepath.Join(root, project)
	if sreStopped(dir) {
		v.State = "stopped"
	} else if n := len(v.History); n > 0 && (time.Since(v.History[n-1].At) > 90*time.Second || v.History[n-1].At.After(time.Now()) || v.State == "healthy" && time.Since(v.History[n-1].Sample) > 90*time.Second) {
		v.State = "stale"
	}
	return v
}
func RunSRE(ctx context.Context, root, project string, emit func(SREEvent) error) error {
	if !projectName.MatchString(project) || !filepath.IsAbs(root) {
		return errSRE
	}
	dir := filepath.Join(root, project)
	if _, err := sreLoad(root, project); err != nil {
		return err
	}
	lock := filepath.Join(dir, "sre.lock")
	if os.Mkdir(lock, 0700) != nil {
		return errSRE
	}
	defer os.Remove(lock)
	v, err := sreLoad(root, project)
	if err != nil {
		return err
	}
	for i := 0; i < v.Policy.Rounds; i++ {
		if i > 0 {
			deadline := time.Now().Add(time.Duration(v.Policy.IntervalSeconds) * time.Second)
			for time.Now().Before(deadline) {
				if sreStopped(dir) {
					return errSRE
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(min(time.Second, time.Until(deadline))):
				}
			}
		}
		if emit == nil {
			return errSRE
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		cur, err := sreLoad(root, project)
		if err != nil || sreHash(cur) != sreHash(v) || sreStopped(dir) {
			return errSRE
		}
		event := v.Policy.evaluate(boundedFile(dir, "sre-frame.json"), time.Now().UTC(), v.History)
		if ctx.Err() != nil || sreStopped(dir) {
			return errSRE
		}
		if event.Proposal != "" {
			if event.At.Sub(v.LastProposal) < time.Duration(v.Policy.CooldownSeconds)*time.Second {
				event.Proposal = ""
			} else {
				v.LastProposal = event.At
			}
		}
		v.State = event.State
		v.History = append(v.History, event)
		if len(v.History) > 256 {
			v.History = v.History[1:]
		}
		if err := saveSRE(dir, v); err != nil {
			return err
		}
		if err := emit(event); err != nil {
			return err
		}
	}
	return nil
}
func saveSRE(dir string, v SREView) error {
	f, e := os.CreateTemp(dir, ".sre-*")
	if e != nil {
		return errSRE
	}
	defer os.Remove(f.Name())
	err := json.NewEncoder(f).Encode(sreRecord{v, sreHash(v)})
	if err == nil {
		err = f.Sync()
	}
	if f.Close() != nil || err != nil || os.Rename(f.Name(), filepath.Join(dir, "sre-history.json")) != nil {
		return errSRE
	}
	return nil
}
