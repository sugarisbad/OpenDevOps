package taskapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func seriesPrefix(profile string) string {
	switch profile {
	case "ingress-nginx":
		return "od_ingress_"
	case "istio":
		return "od_istio_"
	}
	return ""
}

// InitRelease creates inert examples only. A partial directory is never reused.
func InitRelease(root, project, profile string) error {
	if !filepath.IsAbs(root) || !projectName.MatchString(project) || !filepath.IsLocal(project) {
		return errors.New("use an absolute existing trusted root and a local project slug")
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("trusted root must be an existing directory")
	}
	files := map[string]string{
		"job.json.example":      `{"issuer":"local-test","provider":"github","project":"demo/app","workflow":"ci.yml","run":"REPLACE","sha":"COMMIT"}`,
		"workload.json.example": `{"namespace":"demo","name":"api","container":"app","repository":"registry.test/demo","port":8001}`,
	}
	files["expected.json.example"] = strings.TrimSuffix(files["job.json.example"], "}") + `,"digest":"sha256:REPLACE"}`
	post := map[string]any{"service": "api", "port": 80, "revision": 1}
	if profile != "none" {
		prefix := seriesPrefix(profile)
		if prefix == "" {
			return errors.New("unknown profile: choose none, istio or ingress-nginx")
		}
		post["prometheus"] = map[string]any{"profile": profile, "port": 9090, "rollout": "REPLACE_WITH_UTC_RFC3339", "windowSeconds": 600, "maxGapSeconds": 60, "errorRatio": prefix + "error_ratio", "latencySeconds": prefix + "latency_seconds", "restartCounter": prefix + "restarts_total"}
		files["prometheus.rules.yml.example"] = recordingRules(profile, prefix)
	}
	data, err := json.MarshalIndent(post, "", "  ")
	if err != nil {
		return err
	}
	files["post.json.example"] = string(data)
	dir := filepath.Join(root, project)
	if err = os.Mkdir(dir, 0700); err != nil {
		return errors.New("cannot create project: choose a new writable directory; existing paths are never reused")
	}
	for name, content := range files {
		f, e := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return errors.New("incomplete templates: inspect project before retrying")
		}
		_, e = f.WriteString(strings.TrimSpace(content) + "\n")
		if closeErr := f.Close(); e != nil || closeErr != nil {
			return errors.New("incomplete templates: inspect project before retrying")
		}
	}
	return nil
}

func recordingRules(profile, prefix string) string {
	requests, latency, scope, status, scale := "nginx_ingress_controller_requests", "nginx_ingress_controller_request_duration_seconds", `namespace="demo",ingress="api"`, "status", ""
	if profile == "istio" {
		requests, latency, scope, status, scale = "istio_requests_total", "istio_request_duration_milliseconds", `reporter="destination",destination_workload_namespace="demo",destination_workload="api"`, "response_code", " / 1000"
	}
	return fmt.Sprintf(`groups:
- name: %[1]srollout
  rules:
  - record: %[1]serror_ratio
    labels: {namespace: demo, deployment: api, profile: %[2]s}
    expr: |
      sum(rate(%[3]s{%[4]s,%[5]s=~"5[0-9][0-9]"}[5m]))
      / sum(rate(%[3]s{%[4]s,%[5]s=~"[1-5][0-9][0-9]"}[5m]))
  - record: %[1]slatency_seconds
    labels: {namespace: demo, deployment: api, profile: %[2]s}
    expr: |
      sum(rate(%[6]s_sum{%[4]s}[5m])) / sum(rate(%[6]s_count{%[4]s}[5m]))%[7]s
  - record: %[1]srestarts_total
    labels: {namespace: demo, deployment: api, profile: %[2]s}
    expr: |
      sum(kube_pod_container_status_restarts_total{namespace="demo"}
        * on(namespace,pod,uid) group_left(replicaset)
          label_replace(kube_pod_owner{namespace="demo",owner_kind="ReplicaSet",owner_is_controller="true"},"replicaset","$1","owner_name","(.+)")
        * on(namespace,replicaset) group_left()
          kube_replicaset_owner{namespace="demo",owner_kind="Deployment",owner_name="api",owner_is_controller="true"})
`, prefix, profile, requests, scope, status, latency, scale)
}
