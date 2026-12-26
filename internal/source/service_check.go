package source

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

type ServiceSample struct {
	Cluster, Namespace, Service, Container, Release string
	At                                              time.Time
	Pod                                             struct {
		Kind     string
		Metadata struct {
			Name, Namespace, UID, DeletionTimestamp string
			Labels                                  map[string]string
		}
		Spec struct {
			NodeName   string
			Volumes    []struct{ PersistentVolumeClaim *struct{ ClaimName string } }
			Containers []struct {
				Name           string
				ReadinessProbe *struct{}
			}
		}
		Status struct {
			Phase             string
			Conditions        []struct{ Type, Status string }
			ContainerStatuses []struct {
				Name         string
				Ready        bool
				RestartCount int
				LastState    struct{ Terminated struct{ Reason string } }
			}
		}
	}
	Slices *struct {
		Items []struct {
			Metadata struct {
				Namespace string
				Labels    map[string]string
			}
			Endpoints []struct {
				Addresses  []string
				Conditions struct{ Ready, Terminating bool }
				TargetRef  struct{ Kind, UID string }
			}
		}
	}
	Events *struct {
		Items []struct {
			Type, Reason   string
			InvolvedObject struct{ Namespace, UID, Kind string }
		}
	}
	History []RevisionState
	Node    *struct {
		Kind     string
		Metadata struct{ Name string }
		Status   struct {
			Conditions []struct{ Type, Status string }
		}
	}
	Claims *struct {
		Items []struct {
			Metadata struct{ Name, Namespace string }
			Status   struct{ Phase string }
		}
	}
	Ingress *struct {
		Metadata struct{ Namespace string }
		Spec     struct {
			Rules []struct {
				HTTP struct {
					Paths []struct {
						Backend struct{ Service struct{ Name string } }
					}
				}
			}
		}
		Status struct {
			LoadBalancer struct {
				Ingress []struct{ IP, Hostname string }
			}
		}
	}
	Access *struct {
		Kind string
		Spec struct {
			ResourceAttributes struct{ Namespace, Verb, Resource string }
		}
		Status struct {
			Allowed         *bool
			Denied          bool
			EvaluationError string
		}
	}
	DNS       json.RawMessage
	Previous  *string
	Indicator *bool
}

type RevisionState struct {
	Revision int    `json:"revision"`
	Status   string `json:"status"`
}
type ServiceReport struct {
	Pressure    []string        `json:"node_pressure,omitempty"`
	Unbound     *int            `json:"unbound_claims,omitempty"`
	Ingress     string          `json:"ingress,omitempty"`
	Access      string          `json:"pod_get_access,omitempty"`
	PodReady    bool            `json:"pod_ready"`
	Probe       bool            `json:"readiness_configured"`
	Restarts    int             `json:"restarts"`
	Endpoint    string          `json:"endpoint"`
	DNS         string          `json:"dns_endpoint"`
	History     []RevisionState `json:"history,omitempty"`
	Warnings    []string        `json:"warning_reasons,omitempty"`
	Previous    []string        `json:"previous_signals,omitempty"`
	Observation string          `json:"observation"`
}
type ServiceComparison struct {
	Before     *ServiceReport `json:"before,omitempty"`
	After      ServiceReport  `json:"after"`
	Transition string         `json:"transition"`
}

var badService = errors.New("invalid or mismatched service observation")

func CompareService(before *ServiceSample, after ServiceSample) (ServiceComparison, error) {
	var out ServiceComparison
	a, err := after.report()
	if err != nil {
		return out, err
	}
	out.After = a
	out.Transition = "single_sample"
	if before == nil {
		return out, nil
	}
	if before.Cluster != after.Cluster || before.Namespace != after.Namespace || before.Service != after.Service || before.Container != after.Container || before.Release != after.Release || !after.At.After(before.At) {
		return ServiceComparison{}, badService
	}
	b, err := before.report()
	if err != nil {
		return ServiceComparison{}, err
	}
	out.Before = &b
	out.Transition = b.Observation + "_to_" + a.Observation
	return out, nil
}

func (s ServiceSample) report() (ServiceReport, error) {
	p := s.Pod
	m := p.Metadata
	r := ServiceReport{DNS: "unknown", Endpoint: "unknown", Observation: "unknown"}
	if s.Cluster == "" || s.At.IsZero() || !ValidNamespace(s.Namespace) || !ValidNamespace(s.Service) || s.Container == "" || p.Kind != "Pod" || m.Namespace != s.Namespace || m.UID == "" || m.Name == "" || len(s.History) > 32 {
		return r, badService
	}
	found := 0
	for _, c := range p.Spec.Containers {
		if c.Name == s.Container {
			found++
			r.Probe = c.ReadinessProbe != nil
		}
	}
	if found != 1 {
		return r, badService
	}
	ready := false
	for _, c := range p.Status.Conditions {
		if c.Type == "Ready" {
			ready = c.Status == "True"
		}
	}
	for _, c := range p.Status.ContainerStatuses {
		if c.Name == s.Container {
			r.PodReady = ready && c.Ready && p.Status.Phase == "Running" && m.DeletionTimestamp == ""
			r.Restarts = c.RestartCount
			if c.LastState.Terminated.Reason == "OOMKilled" {
				r.Previous = append(r.Previous, "oom_killed")
			}
		}
	}
	if s.Slices != nil {
		if s.Slices.Items == nil {
			return r, badService
		}
		r.Endpoint = "no_ready_match"
		for _, slice := range s.Slices.Items {
			if slice.Metadata.Namespace != s.Namespace || slice.Metadata.Labels["kubernetes.io/service-name"] != s.Service {
				return r, badService
			}
			for _, ep := range slice.Endpoints {
				if ep.TargetRef.Kind == "Pod" && ep.TargetRef.UID == m.UID && ep.Conditions.Ready && !ep.Conditions.Terminating && len(ep.Addresses) > 0 && ep.Addresses[0] != "" {
					r.Endpoint = "ready"
				}
			}
		}
	}
	if s.DNS != nil {
		var list struct {
			Items []struct {
				Metadata struct {
					Namespace string
					Labels    map[string]string
				}
			}
		}
		if json.Unmarshal(s.DNS, &list) != nil || list.Items == nil {
			return r, badService
		}
		for _, v := range list.Items {
			if v.Metadata.Namespace != "kube-system" || v.Metadata.Labels["kubernetes.io/service-name"] != "kube-dns" {
				return r, badService
			}
		}
		r.DNS = "no_ready_match"
		if bootstrapDNSReady(s.DNS) {
			r.DNS = "ready"
		}
	}
	if s.Node != nil {
		if s.Node.Kind != "Node" || p.Spec.NodeName == "" || s.Node.Metadata.Name != p.Spec.NodeName {
			return r, badService
		}
		for _, v := range s.Node.Status.Conditions {
			switch v.Type {
			case "MemoryPressure", "DiskPressure", "PIDPressure":
				if v.Status == "True" {
					r.Pressure = append(r.Pressure, v.Type)
				}
			}
		}
	}
	if s.Claims != nil {
		needed := map[string]bool{}
		for _, v := range p.Spec.Volumes {
			if v.PersistentVolumeClaim != nil {
				needed[v.PersistentVolumeClaim.ClaimName] = true
			}
		}
		n := 0
		for _, v := range s.Claims.Items {
			if v.Metadata.Namespace != s.Namespace || !needed[v.Metadata.Name] {
				return r, badService
			}
			delete(needed, v.Metadata.Name)
			if v.Status.Phase != "Bound" {
				n++
			}
		}
		if len(needed) > 0 {
			return r, badService
		}
		r.Unbound = &n
	}
	if s.Ingress != nil {
		if s.Ingress.Metadata.Namespace != s.Namespace {
			return r, badService
		}
		linked := false
		for _, rule := range s.Ingress.Spec.Rules {
			for _, path := range rule.HTTP.Paths {
				if path.Backend.Service.Name == s.Service {
					linked = true
				}
			}
		}
		if !linked {
			return r, badService
		}
		r.Ingress = "no_address"
		for _, addr := range s.Ingress.Status.LoadBalancer.Ingress {
			if addr.IP != "" || addr.Hostname != "" {
				r.Ingress = "address_assigned"
			}
		}
	}
	if s.Access != nil {
		attr := s.Access.Spec.ResourceAttributes
		if s.Access.Kind != "SelfSubjectAccessReview" || attr.Namespace != s.Namespace || attr.Verb != "get" || attr.Resource != "pods" {
			return r, badService
		}
		v := s.Access.Status
		r.Access = "unknown"
		if v.EvaluationError == "" && v.Allowed != nil {
			if !*v.Allowed {
				r.Access = "not_allowed"
			} else if !v.Denied {
				r.Access = "allowed"
			}
		}
	}
	warnings := map[string]bool{}
	if s.Events != nil {
		for _, e := range s.Events.Items {
			o := e.InvolvedObject
			if o.Namespace != s.Namespace || o.Kind != "Pod" || o.UID != m.UID || e.Type != "Warning" {
				continue
			}
			switch e.Reason {
			case "FailedScheduling", "FailedMount", "FailedAttachVolume", "Unhealthy", "BackOff", "Evicted", "DNSConfigForming", "FailedCreatePodSandBox", "Failed":
				warnings[e.Reason] = true
			default:
				warnings["other"] = true
			}
		}
	}
	for reason := range warnings {
		r.Warnings = append(r.Warnings, reason)
	}
	sort.Strings(r.Warnings)
	if s.Previous != nil {
		if len(*s.Previous) > 16384 || strings.Count(strings.TrimSuffix(*s.Previous, "\n"), "\n") >= 100 {
			return r, badService
		}
		for _, f := range analysis.Diagnose(*s.Previous, false) {
			r.Previous = append(r.Previous, f.ID)
		}
	}
	if len(s.History) > 0 && (s.Release == "" || m.Labels["app.kubernetes.io/instance"] != s.Release) {
		return r, badService
	}
	seen := map[int]bool{}
	for _, v := range s.History {
		if seen[v.Revision] || v.Revision <= 0 {
			return r, badService
		}
		seen[v.Revision] = true
		switch v.Status {
		case "deployed", "superseded", "failed", "uninstalled", "uninstalling", "pending-install", "pending-upgrade", "pending-rollback":
		default:
			v.Status = "unknown"
		}
		r.History = append(r.History, RevisionState{v.Revision, v.Status})
	}
	sort.Slice(r.History, func(i, j int) bool { return r.History[i].Revision < r.History[j].Revision })
	switch {
	case s.Indicator != nil && !*s.Indicator:
		r.Observation = "indicator_failed"
	case !r.PodReady || r.Endpoint == "no_ready_match":
		r.Observation = "target_not_ready"
	case r.Endpoint == "ready" && s.Indicator != nil && *s.Indicator:
		r.Observation = "target_and_indicator_ready"
	}
	return r, nil
}

// Read only one pod and its associated namespaced evidence. Never fetch logs implicitly.
func ReadService(ctx context.Context, kube, contextName, ns, service, pod, container string, previous bool, release string) (sample ServiceSample, err error) {
	spec := PlatformSpec{Kubeconfig: kube, Context: contextName, Namespace: ns, Name: service}
	if spec.validateContext() != nil || spec.validateName() != nil || !ValidNamespace(pod) || !ValidNamespace(container) {
		return sample, badService
	}
	c, err := openPlatformClient(ctx, spec, nil)
	if err != nil {
		return sample, badService
	}
	defer func() { err = errors.Join(err, c.Close()) }()
	sample, err = collectService(ctx, c, contextName, ns, service, pod, container, previous)
	if err == nil && release != "" {
		if collectHistory(ctx, &sample, release, c.path(), helmHistoryCommand) != nil || c.Recheck(ctx) != nil {
			return ServiceSample{}, badService
		}
	}
	return sample, err
}
func collectService(ctx context.Context, c opsReader, cluster, ns, service, pod, container string, previous bool) (ServiceSample, error) {
	s := ServiceSample{Cluster: cluster, Namespace: ns, Service: service, Container: container, At: time.Now()}
	read := func(dst any, args ...string) bool {
		b, e := c.command(ctx, nil, append([]string{"get"}, append(args, "-o", "json")...)...)
		return e == nil && json.Unmarshal(b, dst) == nil
	}
	if !read(&s.Pod, "pod", pod) || s.Pod.Metadata.Name != pod || s.Pod.Metadata.Namespace != ns || !bootstrapResourceID.MatchString(s.Pod.Metadata.UID) {
		return ServiceSample{}, badService
	}
	uid := s.Pod.Metadata.UID
	if !read(&s.Slices, "endpointslices.discovery.k8s.io", "--selector=kubernetes.io/service-name="+service) || !read(&s.Events, "events", "--field-selector=involvedObject.uid="+uid) {
		return ServiceSample{}, errors.New("cannot read selected EndpointSlices or events; check namespace RBAC")
	}
	if previous {
		raw, e := c.command(ctx, nil, "logs", pod, "--container="+container, "--previous", "--tail=100", "--limit-bytes=16384", "--since=1h")
		if e != nil || len(raw) > 16384 {
			return ServiceSample{}, errors.New("bounded previous logs unavailable")
		}
		value := string(raw)
		s.Previous = &value
	}
	var last platformIdentity
	if !read(&last, "pod", pod) || last.Metadata.UID != uid || c.Recheck(ctx) != nil {
		return ServiceSample{}, badService
	}
	return s, nil
}
