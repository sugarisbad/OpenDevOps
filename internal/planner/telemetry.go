package planner

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

var telemetryTerms = map[Kind]*regexp.Regexp{
	Prometheus: words(`metrics?|метрик(и|у|ам|ах|ой)?`),
	Loki:       words(`logs?|лог(и|ов|ам|ах|а)?`),
	Grafana:    words(`annotations?|аннотаци(и|ю|ях|й)`),
}

func (o Options) HasTelemetry(k Kind) bool {
	if o.Snapshots != "" {
		return o.Until != ""
	}
	return o.Endpoint(k) != ""
}

func (o Options) Endpoint(k Kind) string {
	switch k {
	case Prometheus:
		return o.PrometheusURL
	case Loki:
		return o.LokiURL
	case Grafana:
		return o.GrafanaURL
	}
	return ""
}

func (p *Plan) scopeTelemetry(wanted map[Kind]bool) error {
	o := p.opts
	for _, k := range []Kind{Prometheus, Loki, Grafana} {
		endpoint := o.Endpoint(k)
		if o.Snapshots != "" {
			if endpoint != "" {
				return errors.New("choose --snapshots or live telemetry endpoints")
			}
			continue
		}
		if !wanted[k] {
			continue
		}
		if endpoint == "" {
			return fmt.Errorf("supply --%s URL or --snapshots DIR with --until for %s", k, k)
		}
		if err := source.ValidateEndpoint(endpoint); err != nil {
			return fmt.Errorf("--%s: %w", k, err)
		}
	}
	if !wanted[Prometheus] && !wanted[Loki] && !wanted[Grafana] {
		return nil
	}
	if o.Window < time.Minute || o.Window > time.Hour || o.Window%time.Minute != 0 {
		return errors.New("choose a whole-minute --window from 1m to 60m")
	}
	if o.Limit < 1 || o.Limit > 100 {
		return errors.New("choose a --limit from 1 to 100 per telemetry source")
	}
	if o.Until == "" {
		if o.Snapshots != "" {
			return errors.New("supply --until RFC3339 for telemetry snapshots")
		}
		return nil
	}
	end, err := time.Parse(time.RFC3339, o.Until)
	// Stay within Loki's signed nanosecond timestamp range.
	if err != nil || end.Nanosecond() != 0 || end.Unix() < int64(o.Window/time.Second) || end.Unix() > (1<<63-1)/1_000_000_000 {
		return errors.New("choose an RFC3339 --until with whole seconds in the supported Unix timestamp range")
	}
	p.end = end.UTC()
	return nil
}

func (p Plan) telemetryTarget(k Kind) string {
	o := p.opts
	target := o.Endpoint(k)
	if o.Snapshots != "" {
		target = filepath.Join(o.Snapshots, string(k)+".json")
	}
	until := "confirmation"
	if !p.end.IsZero() {
		until = p.end.Format(time.RFC3339)
	}
	return fmt.Sprintf("%s (namespace: %s, window: %dm, until: %s, limit: %d)", target, o.Namespace, o.Window/time.Minute, until, o.Limit)
}
