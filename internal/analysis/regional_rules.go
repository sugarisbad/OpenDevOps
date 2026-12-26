package analysis

import "strings"

type RegionalCheck struct {
	Source string `json:"source"`
	State  string `json:"state"`
	Next   string `json:"next,omitempty"`
}

func (r RegionalEvidence) InspectCloud(provider, id string) []RegionalCheck {
	yc := provider == "yandex"
	state := func(status string) string {
		if yc {
			switch status {
			case "RUNNING":
				return "ok"
			case "PROVISIONING", "RECONCILING", "STOPPING", "STOPPED", "DELETING", "STARTING":
				return "not_ready"
			}
		} else {
			switch status {
			case "ACTIVE":
				return "ok"
			case "ERROR", "DELETING", "CREATING", "UPDATING":
				return "not_ready"
			}
		}
		return "unknown"
	}
	if r.CloudError != "" {
		return []RegionalCheck{{provider, r.CloudError, "Check endpoint, scope and read permissions."}}
	}
	if !strings.EqualFold(r.Cluster.ID, id) {
		return []RegionalCheck{{provider, "scope_mismatch", "Check cluster identity."}}
	}
	control := state(r.Cluster.Status)
	if yc {
		if r.Cluster.Health == "UNHEALTHY" {
			control = "unhealthy"
		} else if control == "ok" && r.Cluster.Health != "HEALTHY" {
			control = "unknown"
		}
	}
	groups := "ok"
	if len(r.Groups) == 0 {
		groups = "empty"
	}
	seen := map[string]bool{}
	for _, g := range r.Groups {
		parent := g.Parent
		if yc {
			parent = g.ClusterID
		}
		if g.ID == "" || seen[g.ID] || !strings.EqualFold(parent, id) {
			groups = "invalid_response"
			break
		}
		seen[g.ID] = true
		if v := state(g.Status); v == "not_ready" || groups == "ok" {
			groups = v
		}
	}
	if r.GroupError != "" {
		groups = r.GroupError
	}
	return []RegionalCheck{regionalResult(provider+".cluster", control, "Check control plane state and maintenance."), regionalResult(provider+".groups", groups, "Check node group operations and capacity.")}
}
func regionalResult(name, state, next string) RegionalCheck {
	if state == "ok" {
		next = ""
	}
	return RegionalCheck{name, state, next}
}
func (r RegionalEvidence) InspectPipeline(sha string) RegionalCheck {
	status := "missing"
	var latest int64
	seen := map[int64]string{}
	for _, p := range r.Pipelines {
		id, e := p.ID.Int64()
		if previous, exists := seen[id]; exists && (previous == sha || p.SHA == sha) {
			status = "invalid_response"
			break
		}
		seen[id] = p.SHA
		if p.SHA != sha {
			continue
		}
		if e != nil || id <= 0 {
			status = "invalid_response"
			break
		}
		if id < latest {
			continue
		}
		latest = id
		switch p.Status {
		case "success":
			status = "ok"
		case "failed", "canceled", "skipped", "manual", "running", "pending", "created", "preparing", "waiting_for_resource", "scheduled":
			status = p.Status
		default:
			status = "unknown"
		}
	}
	if r.CIError != "" {
		status = r.CIError
	}
	return regionalResult("gitflic.pipeline", status, "Check the latest pipeline for the exact commit and project.")
}
func (r RegionalEvidence) InspectWorkload(yc bool, namespace, deployment, container, digest string) []RegionalCheck {
	if r.KubeError != "" {
		return []RegionalCheck{{"kubectl", r.KubeError, "Check context, API endpoint and namespace RBAC."}}
	}
	d := r.Deployment.Metadata
	if !r.Matches(r.Server, yc) || d.Name != deployment || d.Namespace != namespace || d.UID == "" {
		return []RegionalCheck{{"kubectl", "scope_mismatch", "Check context and deployment identity."}}
	}
	desired := "missing"
	for _, c := range r.Deployment.Spec.Template.Spec.Containers {
		if c.Name != container {
			continue
		}
		desired = "unpinned"
		if _, pin, ok := strings.Cut(c.Image, "@"); ok {
			desired = "digest_mismatch"
			if pin == digest {
				desired = "ok"
			}
		}
	}
	owned := map[string]bool{}
	for _, rs := range r.ReplicaSets.Items {
		m := rs.Metadata
		if m.Namespace == namespace && m.UID != "" && m.Owner("Deployment") == d.UID {
			owned[m.UID] = true
		}
	}
	total, ready, matched, pull := 0, 0, 0, false
	for _, p := range r.Pods.Items {
		if p.Metadata.Namespace != namespace || !owned[p.Metadata.Owner("ReplicaSet")] {
			continue
		}
		total++
		for _, c := range p.Status.ContainerStatuses {
			if c.Name != container {
				continue
			}
			if c.State.Waiting.Reason == "ImagePullBackOff" || c.State.Waiting.Reason == "ErrImagePull" {
				pull = true
			}
			if c.Ready {
				ready++
			}
			if c.ImageID == digest || strings.HasSuffix(c.ImageID, "@"+digest) {
				matched++
			}
			break
		}
	}
	pods, runtime := "ok", "ok"
	if total == 0 {
		pods = "missing"
		runtime = "unknown"
	} else {
		if ready != total {
			pods = "not_ready"
		}
		if pull {
			pods = "image_pull_failed"
		}
		if matched != total {
			runtime = "unverified"
		}
	}
	return []RegionalCheck{regionalResult("deployment.image", desired, "Compare the pinned image with the supplied release digest."), regionalResult("pods.container", pods, "Check scheduling, pull access and container events."), regionalResult("pods.image", runtime, "Check runtime image IDs and architecture-specific manifests.")}
}
