package source

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

type releaseExport struct {
	Scope    RegionalScope
	Evidence analysis.RegionalEvidence
	// Path parameters are recorded by the exporter, never inferred from a commit.
	CI struct {
		Provider, Project, Workflow, Slug string
		Pages                             []json.RawMessage
	}
	Build struct {
		Provider, Project, Workflow, SHA, Digest string
		Run                                      int64
	}
	Nodes *struct {
		Server string
		List   struct {
			Kind     string
			Metadata struct{ Continue string }
			Items    []struct {
				Metadata struct{ UID, Name string }
				Spec     struct{ Unschedulable bool }
				Status   struct {
					Conditions []struct{ Type, Status string }
				}
			}
		}
	}
}

func check(name, state string) analysis.RegionalCheck {
	return analysis.RegionalCheck{Source: name, State: state}
}

func (x releaseExport) nodeState() string {
	n := x.Nodes
	if n.Server != x.Evidence.Server || n.List.Kind != "NodeList" {
		return "scope_mismatch"
	}
	if n.List.Metadata.Continue != "" {
		return "incomplete"
	}
	if len(n.List.Items) == 0 {
		return "empty"
	}
	names, ids := map[string]bool{}, map[string]bool{}
	state := "ok"
	for _, node := range n.List.Items {
		m := node.Metadata
		if m.Name == "" || m.UID == "" || names[m.Name] || ids[m.UID] {
			return "invalid_response"
		}
		names[m.Name], ids[m.UID] = true, true
		cond := map[string]string{}
		for _, c := range node.Status.Conditions {
			if _, ok := cond[c.Type]; ok {
				return "invalid_response"
			}
			cond[c.Type] = c.Status
		}
		if node.Spec.Unschedulable && state == "ok" {
			state = "cordoned"
		}
		for _, key := range []string{"Ready", "DiskPressure", "MemoryPressure", "PIDPressure", "NetworkUnavailable"} {
			v, ok := cond[key]
			if !ok && key == "NetworkUnavailable" {
				continue
			}
			if v != "True" && v != "False" {
				if state != "not_ready" {
					state = "unknown"
				}
				continue
			}
			if (key == "Ready") != (v == "True") {
				state = "not_ready"
			}
		}
	}
	return state
}

func (x releaseExport) runState() (string, bool) {
	c, b := x.CI, x.Build
	if c.Project != x.Scope.Project {
		return "scope_mismatch", false
	}
	if c.Project == "" || c.Project != b.Project || c.Provider != b.Provider || b.Run < 1 || b.SHA != x.Scope.SHA || b.Digest != x.Scope.Digest || b.Workflow != c.Workflow {
		return "scope_mismatch", false
	}
	if len(c.Pages) == 0 || len(c.Pages) > 10 {
		return "incomplete", false
	}
	seen := map[int64]bool{}
	state := "missing"
	total := -1
	for i, p := range c.Pages {
		switch c.Provider {
		case "gitverse":
			if c.Workflow == "" || strings.Count(c.Project, "/") != 1 || strings.HasPrefix(c.Project, "/") || strings.HasSuffix(c.Project, "/") {
				return "invalid_scope", false
			}
			var page struct {
				Total *int `json:"total_count"`
				Runs  []struct {
					ID       int64
					SHA      string `json:"commit_sha"`
					Status   string
					Fork     *bool `json:"is_fork_pull_request"`
					Approval *bool `json:"need_approval"`
				} `json:"workflow_runs"`
			}
			if json.Unmarshal(p, &page) != nil || page.Total == nil || *page.Total < 0 || page.Runs == nil || i > 0 && total != *page.Total || len(page.Runs) > 100 || len(page.Runs) == 0 && *page.Total != 0 {
				return "invalid_response", false
			}
			total = *page.Total
			for _, r := range page.Runs {
				if r.ID < 1 || seen[r.ID] {
					return "invalid_response", false
				}
				seen[r.ID] = true
				if r.ID != b.Run {
					continue
				}
				if r.SHA != b.SHA || r.Fork == nil || *r.Fork || r.Approval == nil || *r.Approval {
					return "unverified", false
				}
				switch r.Status {
				case "success":
					state = "ok"
				case "completed":
					state = "outcome_unknown"
				case "failed", "running", "pending":
					state = r.Status
				default:
					state = "unknown"
				}
			}
		case "gitflic":
			if c.Project != x.Scope.Project || c.Workflow != "" {
				return "scope_mismatch", false
			}
			var rows []struct {
				ID          int64
				Project     int64 `json:"project_id"`
				SHA, Status string
			}
			if json.Unmarshal(p, &rows) != nil || rows == nil || len(rows) > 50 || i < len(c.Pages)-1 && len(rows) != 50 {
				return "invalid_response", false
			}
			for _, r := range rows {
				if r.ID < 1 || seen[r.ID] || r.Project != 0 && strconv.FormatInt(r.Project, 10) != c.Project {
					return "invalid_response", false
				}
				seen[r.ID] = true
				if r.ID != b.Run {
					continue
				}
				if r.SHA != b.SHA {
					return "scope_mismatch", false
				}
				ev := analysis.RegionalEvidence{Pipelines: []analysis.RegionalPipeline{{ID: json.Number(strconv.FormatInt(r.ID, 10)), SHA: r.SHA, Status: r.Status}}}
				state = ev.InspectPipeline(b.SHA).State
			}
			if i == len(c.Pages)-1 && len(rows) == 50 {
				return "incomplete", false
			}
		default:
			return "unsupported", false
		}
	}
	if total >= 0 && total != len(seen) {
		return "incomplete", false
	}
	return state, state != "missing" && state != "unknown"
}

// For signed release verification, the exporter-supplied path alone is
// insufficient. The selected row must also identify the expected project.
func (x releaseExport) explicitPipelineProject() bool {
	for _, page := range x.CI.Pages {
		var rows []struct {
			ID      int64
			Project int64 `json:"project_id"`
		}
		if json.Unmarshal(page, &rows) != nil {
			return false
		}
		for _, row := range rows {
			if row.ID == x.Build.Run {
				return row.Project > 0 && strconv.FormatInt(row.Project, 10) == x.Scope.Project
			}
		}
	}
	return false
}

func (x releaseExport) validScope() bool {
	s := x.Scope
	if s.Project == "" || s.SHA == "" {
		return false
	}
	if x.CI.Provider != "gitflic" {
		if !fleetKey.MatchString(strings.ReplaceAll(s.Project, "/", "-")) {
			return false
		}

	}
	return s.validForCI(x.CI.Provider == "gitflic")
}

// ReviewRelease checks consistency of operator exports. It cannot authenticate the exporter.
func ReviewRelease(raw []byte) ([]analysis.RegionalCheck, error) {
	var x releaseExport

	if !analysis.UniqueJSON(raw) || json.Unmarshal(raw, &x) != nil || x.Scope.Context == "" || !x.validScope() || len(x.Evidence.Pipelines) != 0 {
		return nil, errors.New("invalid release export")
	}
	type list struct{ Metadata struct{ Continue string } }
	var paging struct {
		Evidence struct{ Pods, ReplicaSets list }
	}
	if json.Unmarshal(raw, &paging) != nil || paging.Evidence.Pods.Metadata.Continue != "" || paging.Evidence.ReplicaSets.Metadata.Continue != "" {
		return nil, errors.New("incomplete workload export")
	}
	s, r := x.Scope, x.Evidence
	checks := r.InspectCloud(s.Provider, s.Cluster)
	workload := r.InspectWorkload(s.Provider == "yandex", s.Namespace, s.Deployment, s.Container, s.Digest)
	checks = append(checks, workload...)
	if x.Nodes != nil {
		checks = append(checks, check("kubernetes.nodes", x.nodeState()))
	}
	state, linked := x.runState()
	if x.CI.Provider == "sourcecraft" && len(x.CI.Pages) == 1 {
		if x.CI.Project != s.Project {
			return append(checks, check("ci.run", "scope_mismatch"), check("release.consistency", "unverified")), nil
		}
		state = CraftSnapshot(x.CI.Slug, x.CI.Pages[0]).State
		if state == "success" {
			state = "ok"
		}
		linked = false
	}
	checks = append(checks, check("ci.run", state))
	link := "unverified"
	matches := 0
	for _, c := range r.Deployment.Spec.Template.Spec.Containers {
		if c.Name == s.Container {
			matches++
		}
	}
	for _, pod := range r.Pods.Items {
		count := 0
		for _, c := range pod.Status.ContainerStatuses {
			if c.Name == s.Container {
				count++
			}
		}
		if count > 1 {
			linked = false
		}
	}
	if linked && matches == 1 && s.Cluster == r.Cluster.ID && len(workload) == 3 && workload[0].State == "ok" && workload[2].State == "ok" {
		link = "ok"
	}
	return append(checks, check("release.consistency", link)), nil
}
