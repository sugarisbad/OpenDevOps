package source

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

var badRuntime = errors.New("invalid or incomplete runtime evidence")
var runtimeName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$")
var memLine = regexp.MustCompile("^(MemTotal|MemAvailable): +([0-9]+) kB$")

type HostReport struct {
	Kind             string               `json:"kind"`
	State            string               `json:"state"`
	Measurement      *analysis.LinuxCheck `json:"measurement,omitempty"`
	AvailablePercent *int                 `json:"available_percent,omitempty"`
	ExpiresUTC       string               `json:"expires_utc,omitempty"`
}

func HostEvidence(kind, raw string, now time.Time) (HostReport, error) {
	r := HostReport{Kind: kind, State: "ok"}
	switch kind {
	case "memory":
		vals := map[string]int64{}
		for _, line := range strings.Split(strings.TrimSuffix(strings.ReplaceAll(raw, "\r\n", "\n"), "\n"), "\n") {
			m := memLine.FindStringSubmatch(line)
			if m == nil {
				return HostReport{}, badRuntime
			}
			n, e := strconv.ParseInt(m[2], 10, 54)
			if _, ok := vals[m[1]]; ok || e != nil {
				return HostReport{}, badRuntime
			}
			vals[m[1]] = n
		}
		if len(vals) != 2 || vals["MemTotal"] <= 0 || vals["MemAvailable"] > vals["MemTotal"] {
			return HostReport{}, badRuntime
		}
		p := int(vals["MemAvailable"] * 100 / vals["MemTotal"])
		r.AvailablePercent = &p
		if p < 10 {
			r.State = "low_available_memory"
		}
	case "certificate":
		expiry, err := time.Parse("notAfter=Jan _2 15:04:05 2006 GMT", strings.TrimSpace(raw))
		if err != nil {
			return HostReport{}, badRuntime
		}
		r.ExpiresUTC = expiry.Format(time.RFC3339)
		if !expiry.After(now) {
			r.State = "expired"
		} else if expiry.Sub(now) <= 30*24*time.Hour {
			r.State = "expires_soon"
		}
	case "service", "disk", "pressure":
		check, err := analysis.ParseLinux(kind, raw)
		if err != nil {
			return HostReport{}, badRuntime
		}
		r.Measurement = &check
		for _, f := range check.Findings() {
			r.State = f.ID
		}
	default:
		return HostReport{}, badRuntime
	}
	return r, nil
}

// Select only fields needed for a single Compose project's container checks.
// Do not request Config.Env, health logs, command lines or mount details.
const composeFormat = `{"id":{{json .Id}},"project":{{json (index .Config.Labels "com.docker.compose.project")}},"service":{{json (index .Config.Labels "com.docker.compose.service")}},"state":{{json .State.Status}},"health":{{if .State.Health}}{{json .State.Health.Status}}{{else}}""{{end}},"restarts":{{.RestartCount}},"networks":[{{range $k,$v := .NetworkSettings.Networks}}{{json $k}},{{end}}""]}`

type ComposeReport struct {
	Index    int      `json:"index"`
	State    string   `json:"state"`
	Health   string   `json:"health"`
	Restarts int      `json:"restarts"`
	Networks int      `json:"networks"`
	Signals  []string `json:"signals,omitempty"`
}

func ComposeEvidence(raw string, targets []string) ([]ComposeReport, error) {
	var rows []struct {
		ID, Project, Service, State string
		Health                      *string
		Restarts                    *int
		Networks                    []string
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	if dec.Decode(&rows) != nil || dec.Decode(new(any)) != io.EOF || len(rows) < 1 || len(rows) > 32 || len(targets) > 0 && len(rows) != len(targets) {
		return nil, badRuntime
	}
	seen := map[string]bool{}
	var reports []ComposeReport
	for i, v := range rows {
		if !runtimeName.MatchString(v.Project) || v.Project != rows[0].Project || !runtimeName.MatchString(v.Service) || !containerID.MatchString(v.ID) || seen[v.ID] || v.Restarts == nil || *v.Restarts < 0 || v.Networks == nil || v.Health == nil || len(targets) > 0 && v.ID != targets[i] {
			return nil, badRuntime
		}
		seen[v.ID] = true
		r := ComposeReport{Index: i, State: v.State, Health: *v.Health, Restarts: *v.Restarts}
		switch r.State {
		case "running", "restarting", "paused", "created", "removing", "exited", "dead":
		default:
			r.State = "unknown"
		}
		switch r.Health {
		case "healthy", "unhealthy", "starting":
		case "":
			r.Health = "unconfigured"
		default:
			r.Health = "unknown"
		}
		networks := map[string]bool{}
		for _, network := range v.Networks {
			if network != "" && network != "none" {
				networks[network] = true
			}
		}
		r.Networks = len(networks)
		if r.State != "running" {
			r.Signals = append(r.Signals, "not_confirmed_running")
		}
		if r.Health == "unhealthy" {
			r.Signals = append(r.Signals, "unhealthy")
		}
		if r.Restarts > 0 {
			r.Signals = append(r.Signals, "restart_history")
		}
		if r.Networks == 0 {
			r.Signals = append(r.Signals, "no_network_attachment")
		}
		reports = append(reports, r)
	}
	return reports, nil
}

var containerID = regexp.MustCompile("^[0-9a-f]{64}$")

func ComposeArgs(name string, ids []string) ([]string, error) {
	if ValidateDockerContext(name) != nil || len(ids) == 0 || len(ids) > 32 {
		return nil, badRuntime
	}
	for _, id := range ids {
		if !containerID.MatchString(id) {
			return nil, badRuntime
		}
	}
	return append([]string{"--context", name, "container", "inspect", "--format", composeFormat}, ids...), nil
}
func ReadCompose(ctx context.Context, name string, ids []string) ([]ComposeReport, error) {
	args, err := ComposeArgs(name, ids)
	if err != nil {
		return nil, err
	}
	raw, err := run(ctx, "docker", args...)
	if err != nil {
		return nil, errors.New("cannot inspect selected containers")
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n")), "\n")
	if len(lines) != len(ids) {
		return nil, badRuntime
	}
	return ComposeEvidence("["+strings.Join(lines, ",")+"]", ids)
}
