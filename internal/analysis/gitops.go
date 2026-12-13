package analysis

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// GitOpsSummary is a local snapshot of one Kubernetes resource. It excludes
// controller messages, conditions, annotations and application configuration.
type GitOpsSummary struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Sync      string `json:"sync"`
	Health    string `json:"health"`
	Revision  string `json:"revision"`
	Healthy   bool   `json:"healthy"`
}

type gitOpsCondition struct {
	Type, Status       string
	ObservedGeneration *int64
}

type gitOpsObject struct {
	APIVersion, Kind string
	Metadata         struct {
		Namespace, Name, DeletionTimestamp string
		Generation                         int64
	}
	Spec   struct{ Suspend bool }
	Status struct {
		Sync                                       struct{ Status, Revision string }
		Health                                     struct{ Status string }
		ObservedGeneration                         *int64
		Conditions                                 []gitOpsCondition
		LastAppliedRevision, LastAttemptedRevision string
	}
}

var gitOpsVersion = regexp.MustCompile(`^v[0-9]+((alpha|beta)[0-9]+)?$`)

// GitOps accepts a kubectl JSON object or List. The selector includes the
// resource's API group, since unrelated CRDs can share a kind.
func GitOps(raw, kind, namespace, name string) (*GitOpsSummary, error) {
	var resource, group string
	switch kind {
	case "argocd":
		resource, group = "Application", "argoproj.io"
	case "flux":
		resource, group = "Kustomization", "kustomize.toolkit.fluxcd.io"
	case "helmrelease":
		resource, group = "HelmRelease", "helm.toolkit.fluxcd.io"
	default:
		return nil, errors.New("expected argocd, flux or helmrelease")
	}
	if strings.TrimSpace(namespace) == "" || strings.TrimSpace(name) == "" {
		return nil, errors.New("GitOps namespace and name are required")
	}

	var snapshot struct {
		gitOpsObject
		Items []gitOpsObject
	}
	if json.Unmarshal([]byte(raw), &snapshot) != nil {
		return nil, errors.New("invalid GitOps JSON snapshot")
	}
	objects := snapshot.Items
	if snapshot.Kind == "List" {
		if snapshot.APIVersion != "v1" || objects == nil {
			return nil, errors.New("expected a Kubernetes v1 List with an items array")
		}
	} else if objects != nil {
		return nil, errors.New("expected a Kubernetes List")
	} else {
		objects = []gitOpsObject{snapshot.gitOpsObject}
	}

	var target *gitOpsObject
	for i := range objects {
		obj := &objects[i]
		apiGroup, version, _ := strings.Cut(obj.APIVersion, "/")
		if obj.Kind != resource || apiGroup != group || !gitOpsVersion.MatchString(version) ||
			obj.Metadata.Namespace != namespace || obj.Metadata.Name != name {
			continue
		}
		if target != nil {
			return nil, errors.New("multiple matching GitOps resources")
		}
		target = obj
	}
	if target == nil {
		return nil, errors.New("no matching GitOps resource for kind, API group, namespace and name")
	}

	s := &GitOpsSummary{Kind: resource, Namespace: namespace, Name: name}
	status := target.Status
	if kind == "argocd" {
		s.Sync = argoStatus(status.Sync.Status, "Synced", "OutOfSync")
		s.Health = argoStatus(status.Health.Status, "Healthy", "Degraded", "Progressing", "Suspended", "Missing")
		s.Revision = gitOpsRevision(status.Sync.Revision)
		s.Healthy = s.Sync == "Synced" && s.Health == "Healthy"
	} else {
		s.Sync = fluxReadiness(target)
		s.Health = "Unknown"
		switch s.Sync {
		case "Ready":
			s.Health, s.Healthy = "Healthy", true
		case "NotReady", "Stalled":
			s.Health = "Degraded"
		case "Reconciling":
			s.Health = "Progressing"
		case "Suspended", "Missing":
			s.Health = s.Sync
		}
		s.Revision = gitOpsRevision(status.LastAppliedRevision)
		if kind == "helmrelease" && status.LastAttemptedRevision != "" {
			s.Revision = gitOpsRevision(status.LastAttemptedRevision)
		}
	}
	if target.Metadata.DeletionTimestamp != "" {
		s.Health, s.Healthy = "Terminating", false
	}
	return s, nil
}

func argoStatus(value string, allowed ...string) string {
	if value == "" {
		return "Missing"
	}
	for _, status := range allowed {
		if value == status {
			return status
		}
	}
	return "Unknown"
}

func fluxReadiness(obj *gitOpsObject) string {
	if obj.Spec.Suspend {
		return "Suspended"
	}
	var ready *gitOpsCondition
	for i := range obj.Status.Conditions {
		c := &obj.Status.Conditions[i]
		switch c.Type {
		case "Ready":
			if ready != nil {
				return "Unknown"
			}
			ready = c
		case "Reconciling", "Stalled", "Suspended":
			if c.Status == "True" {
				return c.Type
			}
		}
	}
	if ready == nil || ready.Status == "" {
		return "Missing"
	}
	// Controllers may expose generation on the status, the Ready condition
	// or both. Every supplied observation must agree with the desired state.
	generation := obj.Metadata.Generation
	observed := obj.Status.ObservedGeneration
	if generation > 0 && ((observed != nil && *observed != generation) ||
		(ready.ObservedGeneration != nil && *ready.ObservedGeneration != generation)) {
		return "Stale"
	}
	if ready.Status == "False" {
		return "NotReady"
	}
	if ready.Status == "True" && generation > 0 && (observed != nil || ready.ObservedGeneration != nil) {
		return "Ready"
	}
	return "Unknown"
}

// Only display commit IDs, Flux digests and chart versions. Revisions can
// otherwise contain arbitrary text, including repository URLs or credentials.
var gitOpsRevisionPattern = regexp.MustCompile(`^([a-fA-F0-9]{7,64}|([a-zA-Z0-9._/-]+@)?sha(1|256):[a-fA-F0-9]{7,64}|v?[0-9]+\.[0-9]+\.[0-9]+([-+][a-zA-Z0-9.+-]+)?)$`)

func gitOpsRevision(value string) string {
	if len(value) <= 128 && gitOpsRevisionPattern.MatchString(value) {
		return value
	}
	return ""
}
