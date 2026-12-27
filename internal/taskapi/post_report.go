package taskapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v3/internal/source"
)

type Report struct {
	Trend            *Trend            `json:"trend,omitempty"`
	Available        bool              `json:"available"`
	Progressing      bool              `json:"progressing"`
	State            string            `json:"state"`
	Reason           string            `json:"reason"`
	At               time.Time         `json:"at"`
	Project          string            `json:"project"`
	Commit           string            `json:"commit,omitempty"`
	Run              string            `json:"run,omitempty"`
	Plan             string            `json:"plan_sha256,omitempty"`
	Provenance       string            `json:"provenance"`
	Target           string            `json:"target,omitempty"`
	Expected         map[string]string `json:"expected,omitempty"`
	Images           []RuntimeImage    `json:"observed,omitempty"`
	Revision         int               `json:"revision,omitempty"`
	ExpectedRevision int               `json:"expected_revision,omitempty"`
	Ready            int               `json:"ready"`
	Desired          int               `json:"desired"`
	Endpoints        int               `json:"endpoints"`
	Restarts         int               `json:"restarts"`
	HTTP             int               `json:"http,omitempty"`
	Sources          []string          `json:"sources"`
}
type RuntimeImage struct {
	Name     string `json:"container"`
	Digest   string `json:"digest"`
	Platform string `json:"platform,omitempty"`
}
type postPolicy struct {
	Prometheus     *TrendPolicy
	Service        string
	Port, Revision int
	MaxRestarts    *int
}

func (r Report) stop(state, reason string) Report { r.State, r.Reason = state, reason; return r }
func (r Report) String() string {
	s := fmt.Sprintf("%s (%s) %s %s UTC\nBuild %s %s · revision %d/%d · ready %d/%d · endpoints %d · restarts %d · HTTP %d", r.State, r.Reason, r.Target, r.At.Format("2006-01-02 15:04:05"), r.Provenance, r.Commit, r.Revision, r.ExpectedRevision, r.Ready, r.Desired, r.Endpoints, r.Restarts, r.HTTP)
	for _, v := range r.Images {
		s += "\n" + v.Name + " " + v.Platform + " " + v.Digest + " expected " + r.Expected[v.Name]
	}
	if t := r.Trend; t != nil {
		s += fmt.Sprintf("\nPrometheus %s / %s / %s", t.Start.Format(time.RFC3339), t.Rollout.Format(time.RFC3339), t.End.Format(time.RFC3339))
		for _, v := range []Change{t.Errors, t.Latency, t.Restarts} {
			s += fmt.Sprintf("\n%s %g -> %g (%+g)", v.Metric, v.Before, v.After, v.Delta)
		}
	}
	return s + "\n" + strings.Join(r.Sources, ", ")
}
func field(o object, k string) string { s, _ := o[k].(string); return s }
func items(v any) []any               { a, _ := v.([]any); return a }
func num(v any) int {
	n, ok := v.(json.Number)
	if !ok {
		return -1
	}
	x, e := strconv.Atoi(string(n))
	if e != nil || x < 0 {
		return -1
	}
	return x
}
func revision(m object) int {
	n, _ := strconv.Atoi(field(obj(m["annotations"]), "deployment.kubernetes.io/revision"))
	return n
}
func owned(m object, kind, id string) bool {
	found := false
	for _, ref := range items(m["ownerReferences"]) {
		o := obj(ref)
		if o["controller"] != true {
			continue
		}
		if found || o["kind"] != kind || o["uid"] != id || id == "" {
			return false
		}
		found = true
	}
	return found
}
func positive(status object, kind string) bool {
	ok := false
	for _, v := range items(status["conditions"]) {
		c := obj(v)
		if c["type"] == kind {
			if ok || c["status"] != "True" {
				return false
			}
			ok = true
		}
	}
	return ok
}

// PostReport performs fresh, bounded reads only. Its result is not approval evidence.
func PostReport(ctx context.Context, root, name string) Report {
	r := Report{At: time.Now().UTC(), State: "unknown", Provenance: "unverified", Sources: []string{"local export"}}
	if !filepath.IsAbs(root) || !projectName.MatchString(name) {
		return r.stop("unknown", "invalid_scope")
	}
	r.Project = name
	dir := filepath.Join(root, name)
	w, ok := loadWorkload(dir)
	var p postPolicy
	cfg := boundedFile(dir, "post.json")
	decoder := json.NewDecoder(strings.NewReader(string(cfg)))
	decoder.DisallowUnknownFields()
	if !ok || !analysis.UniqueJSON(cfg) || decoder.Decode(&p) != nil || !dnsPart.MatchString(p.Service) || p.Port < 1 || p.Port > 65535 || p.Revision < 1 || p.MaxRestarts != nil && *p.MaxRestarts < 0 {
		return r.stop("unknown", "missing_or_invalid_policy")
	}
	r.Target = w.Namespace + "/" + w.Name
	r.ExpectedRevision = p.Revision
	plan := boundedFile(dir, "plan.json")
	state := boundedFile(dir, "state")
	read := func(k string) string { return strings.TrimSpace(string(boundedFile(dir, k))) }
	if digest(string(plan)) != read("plan.sha256") || digest(string(state)) != read("state.sha256") {
		return r.stop("failed", "bundle_changed")
	}
	var verified source.CheckedBuild
	result := source.CheckTaskBuild(dir, func(b source.CheckedBuild) bool {
		verified = b
		return read("commit") == b.SHA && matchSnapshot(filepath.Join(dir, "artifact"), b.Digest[7:]) && w.image(planned(plan)) == w.Repository+"@"+b.Digest
	}, false)
	// A consumed run is still valid for observation only. Never grant a lease here.
	if result != "ok" && result != "replay" {
		return r.stop("unknown", result)
	}
	artifact := boundedFile(dir, "artifact")
	kind := artifactKind(artifact, verified.Digest)
	if kind == "" {
		return r.stop("unknown", "unsupported_artifact")
	}
	r.Provenance = "signed_build_local_plan"
	r.Commit = verified.SHA
	r.Run = verified.Run
	r.Plan = digest(string(plan))
	r.Expected = map[string]string{w.Container: verified.Digest}
	for k, v := range w.Sidecars {
		_, pin, _ := strings.Cut(v, "@")
		r.Expected[k] = pin
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	budget := 16 << 20
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 8192}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path, label string) (object, int) {
		req, e := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+strconv.Itoa(w.Port)+path, nil)
		if e != nil {
			return nil, 0
		}
		res, e := client.Do(req)
		if e != nil {
			return nil, 0
		}
		defer res.Body.Close()
		r.Sources = append(r.Sources, label)
		if label == "HTTP" || res.StatusCode != 200 {
			return nil, res.StatusCode
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
		budget -= len(b)
		if e != nil || budget < 0 {
			return nil, 0
		}
		return parseObject(b), 200
	}
	apps := "/apis/apps/v1/namespaces/" + w.Namespace
	core := "/api/v1/namespaces/" + w.Namespace
	deploy := apps + "/deployments/" + w.Name
	d, _ := get(deploy, "Deployment")
	if d == nil {
		return r.stop("unknown", "deployment_unavailable")
	}
	m, status := obj(d["metadata"]), obj(d["status"])
	r.Revision = revision(m)
	r.Desired = num(obj(d["spec"])["replicas"])
	r.Ready = num(status["readyReplicas"])
	snap := parseObject(state)
	if field(m, "uid") == "" || m["uid"] != obj(snap["metadata"])["uid"] || w.image(snap) == "" || w.image(d) != w.Repository+"@"+verified.Digest {
		return r.stop("failed", "deployment_drift")
	}
	if r.Revision != p.Revision || num(m["generation"]) < 1 || num(status["observedGeneration"]) != num(m["generation"]) {
		return r.stop("failed", "stale_revision")
	}
	if num(obj(planned(plan)["spec"])["replicas"]) != r.Desired {
		return r.stop("failed", "replica_drift")
	}
	r.Available = positive(status, "Available")
	r.Progressing = positive(status, "Progressing")
	if r.Desired < 1 || r.Ready != r.Desired || num(status["updatedReplicas"]) != r.Desired || num(status["availableReplicas"]) != r.Desired || num(status["replicas"]) != r.Desired || !r.Available || !r.Progressing {
		return r.stop("failed", "rollout_incomplete")
	}
	selector := scopedSelector(obj(d["spec"]))
	if selector == "" {
		return r.stop("unknown", "unsupported_selector")
	}
	query := "?limit=200&labelSelector=" + selector
	nodes := map[string]platform{}
	rs := ""
	for _, v := range pages(get, apps+"/replicasets"+query, "ReplicaSet") {
		meta := obj(obj(v)["metadata"])
		if meta["namespace"] == w.Namespace && owned(meta, "Deployment", field(m, "uid")) && revision(meta) == p.Revision {
			if rs != "" || field(meta, "uid") == "" {
				return r.stop("unknown", "ambiguous_revision")
			}
			rs = field(meta, "uid")
		}
	}
	if rs == "" {
		return r.stop("unknown", "missing_revision")
	}
	pods := map[string]bool{}
	for _, v := range pages(get, core+"/pods"+query, "Pod") {
		pod := obj(v)
		meta, st := obj(pod["metadata"]), obj(pod["status"])
		if meta["namespace"] != w.Namespace || !owned(meta, "ReplicaSet", rs) {
			continue
		}
		uid := field(meta, "uid")
		if uid == "" || pods[uid] || meta["deletionTimestamp"] != nil || st["phase"] != "Running" || !positive(st, "Ready") {
			return r.stop("failed", "pod_not_ready")
		}
		pods[uid] = true
		seen := map[string]bool{}
		for _, row := range items(st["containerStatuses"]) {
			c := obj(row)
			n := field(c, "name")
			expected := r.Expected[n]
			if expected == "" || seen[n] || c["ready"] != true || num(c["restartCount"]) < 0 {
				return r.stop("failed", "container_not_ready")
			}
			seen[n] = true
			r.Restarts += num(c["restartCount"])
			id := field(c, "imageID")
			ref := strings.TrimPrefix(id, "docker-pullable://")
			if !pinned(ref) {
				return r.stop("unknown", "image_id_unavailable")
			}
			if _, v, found := strings.Cut(ref, "@"); found {
				id = v
			}
			if !strings.HasPrefix(id, "sha256:") || !tokenPattern.MatchString(id[7:]) {
				return r.stop("unknown", "image_id_unavailable")
			}
			observed := RuntimeImage{Name: n, Digest: id}
			if kind == "index" && expected == verified.Digest {
				platformInfo := nodePlatform(get, field(obj(pod["spec"]), "nodeName"), nodes)
				if platformInfo.os != "" {
					observed.Platform = platformInfo.os + "/" + platformInfo.arch
				}
				r.Images = append(r.Images, observed)
				switch platformMatch(artifact, w.Repository, expected, id, platformInfo) {
				case "matched":
					continue
				case "mismatch":
					return r.stop("failed", "digest_mismatch")
				default:
					return r.stop("unknown", "platform_unverified")
				}
			}
			r.Images = append(r.Images, observed)
			if id != expected {
				return r.stop("failed", "digest_mismatch")
			}
		}
		if len(seen) != len(r.Expected) || len(items(st["initContainerStatuses"])) != 0 || len(items(st["ephemeralContainerStatuses"])) != 0 {
			return r.stop("unknown", "container_set")
		}
	}
	if len(pods) != r.Desired {
		return r.stop("unknown", "pod_count")
	}
	if p.MaxRestarts != nil && r.Restarts > *p.MaxRestarts {
		return r.stop("failed", "restart_budget")
	}
	svcPath := core + "/services/" + p.Service
	svc, _ := get(svcPath, "Service")
	sm := obj(svc["metadata"])
	if field(sm, "uid") == "" || sm["namespace"] != w.Namespace || sm["name"] != p.Service {
		return r.stop("unknown", "service_unavailable")
	}
	serviceSpec := obj(svc["spec"])
	if serviceSpec["type"] == "ExternalName" || len(obj(serviceSpec["selector"])) == 0 {
		return r.stop("unknown", "unsupported_service")
	}
	matching := 0
	for _, port := range items(serviceSpec["ports"]) {
		if num(obj(port)["port"]) == p.Port && obj(port)["protocol"] == "TCP" {
			matching++
		}
	}
	if matching != 1 {
		return r.stop("unknown", "service_port")
	}
	endpoints := map[string]bool{}
	slices := pages(get, "/apis/discovery.k8s.io/v1/namespaces/"+w.Namespace+"/endpointslices?limit=200&labelSelector=kubernetes.io%2Fservice-name%3D"+p.Service, "EndpointSlice")
	if slices == nil {
		return r.stop("unknown", "slices_unavailable")
	}
	for _, v := range slices {
		slice := obj(v)
		meta := obj(slice["metadata"])
		if meta["namespace"] != w.Namespace || obj(meta["labels"])["kubernetes.io/service-name"] != p.Service || !owned(meta, "Service", field(sm, "uid")) {
			return r.stop("unknown", "slice_owner")
		}
		for _, v := range items(slice["endpoints"]) {
			ep := obj(v)
			ref := obj(ep["targetRef"])
			cond := obj(ep["conditions"])
			id := field(ref, "uid")
			if ref["kind"] != "Pod" || ref["namespace"] != w.Namespace || !pods[id] || cond["ready"] != true || cond["serving"] == false || cond["terminating"] == true || len(items(ep["addresses"])) == 0 {
				return r.stop("failed", "endpoint_not_ready")
			}
			endpoints[id] = true
		}
	}
	r.Endpoints = len(endpoints)
	if r.Endpoints != r.Desired {
		return r.stop("failed", "endpoint_count")
	}
	_, r.HTTP = get(svcPath+":"+strconv.Itoa(p.Port)+"/proxy/healthz", "HTTP")
	if r.HTTP == 0 {
		return r.stop("unknown", "probe_unavailable")
	}
	if r.HTTP != 200 {
		return r.stop("failed", "http_degraded")
	}
	if p.Prometheus != nil {
		r.Sources = append(r.Sources, "Prometheus")
		var reason string
		r.Trend, reason = trend(ctx, &client, w, *p.Prometheus, r.At)
		if reason == "trend_degraded" {
			return r.stop("failed", reason)
		}
		if reason != "" {
			return r.stop("unknown", reason)
		}
	}
	last, _ := get(deploy, "Deployment recheck")
	if field(m, "resourceVersion") == "" || obj(last["metadata"])["resourceVersion"] != m["resourceVersion"] {
		return r.stop("unknown", "changed_during_read")
	}
	return r.stop("ok", "observed")
}
