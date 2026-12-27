package source

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

// Trace is an offline comparison. No field is copied from opaque cloud payloads.
type Trace struct {
	Cloud   string                   `json:"cloud,omitempty"`
	CI      string                   `json:"ci,omitempty"`
	State   string                   `json:"state"`
	At      time.Time                `json:"at"`
	Preview bool                     `json:"preview"`
	Checks  []analysis.RegionalCheck `json:"checks"`
}

type tracePolicy struct {
	Provider, Owner, Cluster, Context, Namespace, Deployment, Container, UID, Server string
}

func (r *Trace) add(name, state string) {
	r.Checks = append(r.Checks, check(name, state))
	if state != "ok" && r.State != "conflict" {
		r.State = "unknown"
	}
	switch state {
	case "scope_mismatch", "digest_mismatch", "invalid_signature", "failed", "not_ready", "unhealthy":
		r.State = "conflict"
	}
}

// TraceRelease never reserves a replay marker or accepts paths from the export.
func TraceRelease(dir string, policy, export, inventory []byte) Trace {
	r := Trace{At: time.Now().UTC(), State: "consistent", Preview: true}
	var p tracePolicy
	if !buildJSON(policy, &p) || !fleetKey.MatchString(p.Owner) || !fleetKey.MatchString(p.Cluster) {
		r.add("target", "invalid_policy")
		return r
	}
	switch p.Provider {
	case "yandex", "selectel", "cloudru", "vk", "timeweb", "mws":
		r.Cloud = p.Provider
	}
	var x releaseExport
	if !analysis.UniqueJSON(export) || json.Unmarshal(export, &x) != nil {
		r.add("export", "invalid_response")
		return r
	}
	s := x.Scope
	b := x.Build
	proof := verifyRecord(filepath.Join(dir, "expected.json"), filepath.Join(dir, "trusted.pem"), filepath.Join(dir, "signed.json"), filepath.Join(dir, "used"), nil, func(v CheckedBuild) bool {
		return v.Provider == b.Provider && v.Project == b.Project && v.Workflow == b.Workflow && v.Run == strconv.FormatInt(b.Run, 10) && v.SHA == b.SHA && v.Digest == b.Digest && s.Project == v.Project && s.SHA == v.SHA && s.Digest == v.Digest
	}, false)
	if proof.State == "source_changed" {
		proof.State = "scope_mismatch"
	}
	r.add(proof.Source, proof.State)
	state, _ := x.runState()
	switch x.CI.Provider {
	case "gitflic", "gitverse", "sourcecraft":
		r.CI = x.CI.Provider
	}
	if x.CI.Provider == "sourcecraft" {
		state = "unknown"
	}
	if x.CI.Provider == "gitflic" && state == "ok" && !x.explicitPipelineProject() {
		state = "project_unverified"
	}
	r.add("ci.run", state)
	if p.Provider != s.Provider || p.Cluster != s.Cluster || p.Context != s.Context || p.Namespace != s.Namespace || p.Deployment != s.Deployment || p.Container != s.Container || p.UID == "" || p.UID != x.Evidence.Deployment.Metadata.UID {
		r.add("target", "scope_mismatch")
		return r
	}
	r.add("target", "ok")
	if p.Server == "" || p.Server != x.Evidence.Server {
		r.add("cluster.endpoint", "scope_mismatch")
		return r
	}
	if p.Provider != "yandex" && p.Provider != "selectel" {
		r.add("cloud.membership", inventoryState(p, inventory))
		r.add("cluster.endpoint", "unverified")
		return r
	}
	var meta struct {
		Evidence struct {
			Cluster struct {
				FolderID string
				Project  string `json:"project_id"`
			}
		}
	}
	if json.Unmarshal(export, &meta) != nil {
		r.add("cloud.owner", "invalid_response")
		return r
	}
	owner := meta.Evidence.Cluster.FolderID
	if p.Provider == "selectel" {
		owner = meta.Evidence.Cluster.Project
	}
	switch {
	case owner == "":
		r.add("cloud.owner", "unknown")
	case owner != p.Owner:
		r.add("cloud.owner", "scope_mismatch")
	case p.Provider == "yandex" && !regionalID.MatchString(owner) || p.Provider == "selectel" && !regionalUUID.MatchString(owner):
		r.add("cloud.owner", "invalid_response")
	default:
		r.add("cloud.owner", "ok")
	}
	var pages []analysis.RegionalPage
	var groups []analysis.RegionalGroup
	valid := analysis.UniqueJSON(inventory) && json.Unmarshal(inventory, &pages) == nil && len(pages) > 0 && len(pages) <= 8
	seen := map[string]bool{}
	for i, page := range pages {
		token := page.NextPageToken
		if len(page.NodeGroups) == 0 || len(page.NodeGroups) > 50 || seen[token] || len(token) > 2048 || (token == "") != (i == len(pages)-1) || p.Provider == "selectel" && len(pages) != 1 {
			valid = false
			break
		}
		seen[token] = true
		groups = append(groups, page.NodeGroups...)
	}
	if !valid || !slices.Equal(groups, x.Evidence.Groups) {
		r.add("cloud.pages", "incomplete")
	} else {
		r.add("cloud.pages", "ok")
	}
	seenUID := map[string]bool{p.UID: true}
	unique := func(m analysis.RegionalMetadata) bool {
		if m.UID == "" || seenUID[m.UID] {
			return false
		}
		seenUID[m.UID] = true
		n := 0
		for _, owner := range m.OwnerReferences {
			if owner.Controller {
				n++
			}
		}
		return n <= 1
	}
	for _, rs := range x.Evidence.ReplicaSets.Items {
		if !unique(rs.Metadata) {
			r.add("replicaset.identity", "invalid_response")
			break
		}
	}
	for _, pod := range x.Evidence.Pods.Items {
		if !unique(pod.Metadata) {
			r.add("pod.identity", "invalid_response")
			break
		}
	}

	checks, err := ReviewRelease(export)
	if err != nil {
		r.add("export", "invalid_response")
		return r
	}
	for _, c := range checks {
		if c.Source != "ci.run" && c.Source != "release.consistency" {
			r.add(c.Source, c.State)
		}
	}
	if checks[len(checks)-1].State != "ok" || x.CI.Provider == "sourcecraft" {
		r.add("workload.link", "unverified")
	}
	return r
}

func inventoryState(p tracePolicy, raw []byte) string {
	if p.Provider == "cloudru" {
		v, e := analysis.ReviewEvolutionVMs(p.Owner, raw)
		if e != nil || v.PlanBlocked || v.Destructive > 0 || v.OtherResources > 0 {
			return "unverified"
		}
		return "vm_plan_only"
	}
	if p.Provider == "vk" {
		if _, err := NovaSnapshot(p.Owner, raw); err != nil {
			return "unverified"
		}
		return "vm_inventory_only"
	}
	var pages []json.RawMessage
	if !analysis.UniqueJSON(raw) || json.Unmarshal(raw, &pages) != nil || len(pages) == 0 || len(pages) > 10 {
		return "incomplete"
	}
	i := 0
	_, err := fleetPages(p.Provider, p.Owner, func(string) ([]byte, error) {
		if i >= len(pages) {
			return nil, badFleet
		}
		i++
		return pages[i-1], nil
	})
	if err != nil || i != len(pages) {
		return "incomplete"
	}
	for _, page := range pages {
		var data struct {
			Items    []struct{ Metadata struct{ ID string } }
			Clusters []struct {
				ID      int
				Project int `json:"project_id"`
			}
		}
		if json.Unmarshal(page, &data) != nil {
			return "invalid_response"
		}
		for _, v := range data.Items {
			if p.Provider == "mws" && v.Metadata.ID == "mk8s/projects/"+p.Owner+"/clusters/"+p.Cluster {
				return "ok"
			}
		}
		for _, v := range data.Clusters {
			if p.Provider == "timeweb" && strconv.Itoa(v.ID) == p.Cluster {
				if strconv.Itoa(v.Project) != p.Owner {
					return "scope_mismatch"
				}
				return "ok"
			}
		}
	}
	return "missing"
}
