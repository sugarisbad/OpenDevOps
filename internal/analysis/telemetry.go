package analysis

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Telemetry retains pod names only for local correlation.
type Telemetry struct {
	Kind         string         `json:"kind"`
	Count        int            `json:"count"`
	AffectedPods int            `json:"affected_pods"`
	AtLimit      bool           `json:"at_limit"`
	Signals      map[string]int `json:"-"`
}

var (
	errTelemetryInvalid = errors.New("invalid or incomplete telemetry response")
	errTelemetryLimit   = errors.New("telemetry response exceeds the query limits")
	telemetryLabel      = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	telemetryLogMatch   = regexp.MustCompile(`(?i)error|fatal|panic`)
)

func telemetryPod(name string) bool {
	if len(name) == 0 || len(name) > 253 {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if !telemetryLabel.MatchString(label) {
			return false
		}
	}
	return true
}

type telemetryQuery struct {
	namespace  string
	start, end time.Time
	limit      int
}

func (q telemetryQuery) includes(t time.Time) bool {
	return !t.Before(q.start) && !t.After(q.end)
}

// ParseTelemetry validates the entire response, including out-of-scope samples.
// Only a complete result may contribute to the summary.
func ParseTelemetry(kind, raw, namespace string, start, end time.Time, limit int) (Telemetry, error) {
	if !telemetryLabel.MatchString(namespace) || end.Before(start) || limit <= 0 {
		return Telemetry{}, errors.New("invalid telemetry query")
	}
	q := telemetryQuery{namespace, start, end, limit}
	t := Telemetry{Kind: kind, Signals: make(map[string]int)}
	var err error
	switch kind {
	case "prometheus":
		err = q.parseRange([]byte(raw), "matrix", &t)
	case "loki":
		err = q.parseRange([]byte(raw), "streams", &t)
	case "grafana":
		err = q.parseAnnotations([]byte(raw), &t)
	default:
		return Telemetry{}, errors.New("unsupported telemetry source")
	}
	if err != nil {
		return Telemetry{}, err
	}
	t.AffectedPods = len(t.Signals)
	return t, nil
}

// Bound each array while decoding, before filtering by time, namespace or pod.
func telemetryArray[T any](raw []byte, limit int) ([]T, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
		return nil, errTelemetryInvalid
	}
	var rows []T
	for d.More() {
		if len(rows) >= limit {
			return nil, errTelemetryLimit
		}
		var row T
		if d.Decode(&row) != nil {
			return nil, errTelemetryInvalid
		}
		rows = append(rows, row)
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim(']') || d.Decode(new(any)) != io.EOF {
		return nil, errTelemetryInvalid
	}
	return rows, nil
}

type telemetryStatus struct {
	Complete                                  *bool
	Warnings                                  []string
	Error, ErrorType                          string
	Partial, IsPartial, Incomplete, Truncated bool
}

func (s telemetryStatus) failed() bool {
	return len(s.Warnings) != 0 || s.Error != "" || s.ErrorType != "" ||
		(s.Complete != nil && !*s.Complete) || s.Partial || s.IsPartial || s.Incomplete || s.Truncated
}

type telemetrySeries struct {
	Metric, Stream map[string]string
	Values         json.RawMessage
}

func (q telemetryQuery) parseRange(raw []byte, resultType string, t *Telemetry) error {
	var response struct {
		telemetryStatus
		Status string
		Data   struct {
			telemetryStatus
			ResultType string
			Result     json.RawMessage
		}
	}
	if json.Unmarshal(raw, &response) != nil || response.Status != "success" ||
		response.failed() || response.Data.failed() || response.Data.ResultType != resultType {
		return errTelemetryInvalid
	}
	series, err := telemetryArray[telemetrySeries](response.Data.Result, q.limit)
	if err != nil {
		return err
	}
	var total int
	for _, s := range series {
		if resultType == "matrix" {
			if err := q.parseUp(s, t); err != nil {
				return err
			}
			total++
		} else {
			lines, err := telemetryArray[[]any](s.Values, q.limit-total)
			if err != nil {
				return err
			}
			total += len(lines)
			if err := q.parseLogs(s.Stream, lines, t); err != nil {
				return err
			}
		}
	}
	t.AtLimit = total == q.limit
	return nil
}

func (q telemetryQuery) parseUp(s telemetrySeries, t *Telemetry) error {
	if s.Metric == nil {
		return errTelemetryInvalid
	}
	samples, err := telemetryArray[[]any](s.Values, 61)
	if err != nil {
		return err
	}
	var latest time.Time
	var down bool
	seen := make(map[time.Time]bool)
	for _, sample := range samples {
		if len(sample) != 2 || (sample[1] != "0" && sample[1] != "1") {
			return errTelemetryInvalid
		}
		// Preserve fractional seconds without rounding a Unix timestamp to float64.
		seconds, ok := sample[0].(json.Number)
		offset, err := time.ParseDuration(seconds.String() + "s")
		if !ok || err != nil {
			return errTelemetryInvalid
		}
		at := time.Unix(0, int64(offset))
		isDown := sample[1] == "0"
		if prior, exists := seen[at]; exists && prior != isDown {
			return errTelemetryInvalid
		}
		seen[at] = isDown
		if q.includes(at) && at.After(latest) {
			latest, down = at, isDown
		}
	}
	pod := s.Metric["pod"]
	if latest.IsZero() || s.Metric["namespace"] != q.namespace || !telemetryPod(pod) {
		return nil
	}
	if name, ok := s.Metric["__name__"]; ok && name != "up" {
		return nil
	}
	t.Count++
	if down {
		t.Signals[pod]++
	}
	return nil
}

func (q telemetryQuery) parseLogs(labels map[string]string, lines [][]any, t *Telemetry) error {
	if labels == nil {
		return errTelemetryInvalid
	}
	pod := labels["pod"]
	match := labels["namespace"] == q.namespace && telemetryPod(pod)
	for _, line := range lines {
		if len(line) != 2 && len(line) != 3 {
			return errTelemetryInvalid
		}
		if len(line) == 3 {
			if _, ok := line[2].(map[string]any); !ok {
				return errTelemetryInvalid
			}
		}
		stamp, _ := line[0].(string)
		nanos, err := strconv.ParseInt(stamp, 10, 64)
		text, ok := line[1].(string)
		if err != nil || !ok {
			return errTelemetryInvalid
		}
		if match && q.includes(time.Unix(0, nanos)) && telemetryLogMatch.MatchString(text) {
			t.Count++
			t.Signals[pod]++
		}
	}
	return nil
}

func (q telemetryQuery) parseAnnotations(raw []byte, t *Telemetry) error {
	type annotation struct {
		Time *int64
		Tags []*string
	}
	rows, err := telemetryArray[annotation](raw, q.limit)
	if err != nil {
		return err
	}
	t.AtLimit = len(rows) == q.limit
	for _, row := range rows {
		if row.Time == nil || row.Tags == nil {
			return errTelemetryInvalid
		}
		var pod string
		var matched, conflict bool
		for _, tag := range row.Tags {
			if tag == nil {
				return errTelemetryInvalid
			}
			key, value, ok := strings.Cut(*tag, ":")
			if !ok {
				continue
			}
			switch key {
			case "namespace":
				if value == q.namespace {
					matched = true
				} else {
					conflict = true
				}
			case "pod":
				if !telemetryPod(value) || (pod != "" && pod != value) {
					conflict = true
				}
				pod = value
			}
		}
		if matched && !conflict && q.includes(time.UnixMilli(*row.Time)) {
			t.Count++
			if pod != "" {
				t.Signals[pod]++
			}
		}
	}
	return nil
}
