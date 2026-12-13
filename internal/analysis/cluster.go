package analysis

import (
	"encoding/json"
	"fmt"
	"strings"
)

type containerState struct {
	Waiting    *struct{ Reason string }
	Terminated *struct {
		Reason   string
		ExitCode int
	}
}

type containerStatus struct {
	Name             string
	State, LastState containerState
}

type pod struct {
	Metadata struct {
		Name, Namespace, UID string
		Labels               map[string]string
	}
	Status struct {
		ContainerStatuses, InitContainerStatuses []containerStatus
	}
}

type event struct {
	Type, Reason   string
	InvolvedObject struct{ Kind, Name, Namespace, UID string }
}

type release struct {
	Name, Namespace, Status string
	Revision                json.Number
}

// Cluster keeps only the fields needed to correlate three independent snapshots.
type Cluster struct {
	pods     []pod
	events   []event
	releases []release
}

type Evidence struct {
	Pod         string   `json:"pod"`
	Containers  []string `json:"containers,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
	Release     string   `json:"release,omitempty"`
	Revision    string   `json:"revision,omitempty"`
	Status      string   `json:"status,omitempty"`
	DownTargets int      `json:"down_targets,omitempty"`
	ErrorLines  int      `json:"error_lines,omitempty"`
	Annotations int      `json:"annotations,omitempty"`
}

func (c *Cluster) Add(kind, raw string) error {
	switch kind {
	case "pods":
		var list struct{ Items []pod }
		if json.Unmarshal([]byte(raw), &list) == nil && list.Items != nil {
			c.pods = list.Items
			return nil
		}
	case "events":
		var list struct{ Items []event }
		if json.Unmarshal([]byte(raw), &list) == nil && list.Items != nil {
			c.events = list.Items
			return nil
		}
	case "releases":
		var list []release
		if json.Unmarshal([]byte(raw), &list) == nil && list != nil {
			c.releases = list
			return nil
		}
	}
	return fmt.Errorf("invalid %s JSON snapshot", kind)
}

func describeContainers(statuses []containerStatus) []string {
	var out []string
	for _, s := range statuses {
		if w := s.State.Waiting; w != nil {
			out = append(out, s.Name+" waiting: "+w.Reason)
		}
		for i, state := range []containerState{s.State, s.LastState} {
			if t := state.Terminated; t != nil && (t.ExitCode != 0 || t.Reason != "Completed") {
				label := []string{"terminated", "previous exit"}[i]
				out = append(out, fmt.Sprintf("%s %s: %s (%d)", s.Name, label, t.Reason, t.ExitCode))
			}
		}
	}
	return out
}

// Correlate joins by pod UID (not a potentially reused name), then by the
// conventional Helm instance label. The release association is not causal.
func (c *Cluster) Correlate(namespace string) ([]Evidence, []Finding) {
	warnings := map[string][]string{}
	for _, e := range c.events {
		obj := e.InvolvedObject
		if obj.Namespace == namespace && obj.Kind == "Pod" && obj.UID != "" && e.Type == "Warning" {
			warnings[obj.UID] = append(warnings[obj.UID], e.Reason)
		}
	}
	byName := map[string]release{}
	var signals strings.Builder
	for _, r := range c.releases {
		if r.Namespace != namespace || r.Name == "" {
			continue
		}
		byName[r.Name] = r
		fmt.Fprintf(&signals, "%s helm-status: %s\n", r.Name, r.Status)
	}
	var evidence []Evidence
	for _, p := range c.pods {
		m := p.Metadata
		if m.Namespace != namespace || m.Name == "" {
			continue
		}
		row := Evidence{Pod: m.Name, Warnings: warnings[m.UID]}
		row.Containers = describeContainers(p.Status.InitContainerStatuses)
		row.Containers = append(row.Containers, describeContainers(p.Status.ContainerStatuses)...)
		if len(row.Containers) == 0 && len(row.Warnings) == 0 {
			continue
		}
		if r, ok := byName[m.Labels["app.kubernetes.io/instance"]]; ok {
			row.Release, row.Revision, row.Status = r.Name, r.Revision.String(), r.Status
		}
		evidence = append(evidence, row)
		fmt.Fprintf(&signals, "%s %s %s\n", m.Name, strings.Join(row.Containers, " "), strings.Join(row.Warnings, " "))
	}
	return evidence, Diagnose(signals.String(), true)
}
