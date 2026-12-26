package taskapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// Only exact recording-rule names are accepted, never arbitrary PromQL.
type TrendPolicy struct {
	Profile                                               string
	Port                                                  int
	Rollout                                               time.Time
	WindowSeconds, MaxGapSeconds                          int
	ErrorRatio, LatencySeconds, RestartCounter            string
	MaxErrorIncrease, MaxLatencyIncrease, MaxRestartDelta *float64
}
type Change struct {
	Metric string  `json:"metric"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
	Delta  float64 `json:"delta"`
}
type Trend struct {
	Start    time.Time `json:"start"`
	Rollout  time.Time `json:"rollout"`
	End      time.Time `json:"end"`
	Errors   Change    `json:"error_ratio"`
	Latency  Change    `json:"latency_seconds"`
	Restarts Change    `json:"restart_counter"`
}

var metricName = regexp.MustCompile("^[a-zA-Z_:][a-zA-Z0-9_:]{0,127}$")

func samples(raw object, name string, w Workload, p TrendPolicy, index int) (Change, bool) {
	fail := Change{}
	data := obj(raw["data"])
	rows := items(data["result"])
	if raw["status"] != "success" || raw["warnings"] != nil || data["resultType"] != "matrix" || len(rows) != 1 {
		return fail, false
	}
	series := obj(rows[0])
	labels := obj(series["metric"])
	if labels["__name__"] != name || labels["namespace"] != w.Namespace || labels["deployment"] != w.Name {
		return fail, false
	}
	if p.Profile != "" && (len(labels) != 4 || labels["profile"] != p.Profile) {
		return fail, false
	}
	values := items(series["values"])
	if len(values) < 4 || len(values) > 2048 {
		return fail, false
	}
	mid := float64(p.Rollout.Unix())
	width := float64(p.WindowSeconds)
	lastT := mid - width
	var sum, last [2]float64
	var counts [2]int
	prev := 0.0
	for _, point := range values {
		pair := items(point)
		if len(pair) != 2 {
			return fail, false
		}
		n, ok := pair[0].(json.Number)
		ts, e := n.Float64()
		if !ok || e != nil || ts <= lastT || ts > mid+width || ts-lastT > float64(p.MaxGapSeconds) {
			return fail, false
		}
		lastT = ts
		s, ok := pair[1].(string)
		v, e := strconv.ParseFloat(s, 64)
		if !ok || e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || index == 0 && v > 1 || index == 2 && (v < prev || v != math.Trunc(v) || v > 1<<53) {
			return fail, false
		}
		prev = v
		k := 0
		if ts > mid {
			k = 1
		}
		counts[k]++
		last[k] = v
		sum[k] += v
		if math.IsInf(sum[k], 0) {
			return fail, false
		}
	}
	if counts[0] < 2 || counts[1] < 2 || mid+width-lastT > float64(p.MaxGapSeconds) {
		return fail, false
	}
	before, after := sum[0]/float64(counts[0]), sum[1]/float64(counts[1])
	delta := after - before
	if index == 2 {
		before = last[0]
		after = last[1]
		delta = after - before
	}
	return Change{name, before, after, delta}, true
}

func trend(ctx context.Context, client *http.Client, w Workload, p TrendPolicy, now time.Time) (*Trend, string) {
	if p.Profile != "" {
		prefix := seriesPrefix(p.Profile)
		if prefix == "" || p.ErrorRatio != prefix+"error_ratio" || p.LatencySeconds != prefix+"latency_seconds" || p.RestartCounter != prefix+"restarts_total" {
			return nil, "invalid_series_policy"
		}
	}
	if p.Port < 1024 || p.Port > 65535 || p.WindowSeconds < 2 || p.WindowSeconds > 1800 || p.MaxGapSeconds < 1 || p.MaxGapSeconds > p.WindowSeconds/2 || p.Rollout.IsZero() || p.Rollout.Nanosecond() != 0 {
		return nil, "invalid_window"
	}
	width := time.Duration(p.WindowSeconds) * time.Second
	t := Trend{Start: p.Rollout.Add(-width), Rollout: p.Rollout, End: p.Rollout.Add(width)}
	if now.Before(t.End) || now.Sub(t.End) > time.Duration(p.MaxGapSeconds)*time.Second {
		return nil, "stale_window"
	}
	limits := []*float64{p.MaxErrorIncrease, p.MaxLatencyIncrease, p.MaxRestartDelta}
	seen := map[string]bool{}
	degraded := false
	for i, name := range []string{p.ErrorRatio, p.LatencySeconds, p.RestartCounter} {
		if !metricName.MatchString(name) || seen[name] || limits[i] != nil && *limits[i] < 0 {
			return nil, "invalid_series_policy"
		}
		seen[name] = true
		query := fmt.Sprintf("%s{namespace=%q,deployment=%q}[%ds]", name, w.Namespace, w.Name, 2*p.WindowSeconds)
		params := url.Values{"query": {query}, "time": {strconv.FormatInt(t.End.Unix(), 10)}, "limit": {"2"}}
		req, e := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+strconv.Itoa(p.Port)+"/api/v1/query?"+params.Encode(), nil)
		if e != nil {
			return nil, "invalid_series_policy"
		}
		res, e := client.Do(req)
		if e != nil {
			return nil, "prometheus_unavailable"
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, (512<<10)+1))
		res.Body.Close()
		if res.StatusCode != 200 || e != nil || len(b) > 512<<10 {
			return nil, "prometheus_unavailable"
		}
		change, ok := samples(parseObject(b), name, w, p, i)
		if !ok {
			return nil, "incomplete_series"
		}
		*([]*Change{&t.Errors, &t.Latency, &t.Restarts}[i]) = change
		if limits[i] != nil && change.Delta > *limits[i] {
			degraded = true
		}
	}
	if degraded {
		return &t, "trend_degraded"
	}
	return &t, ""
}
