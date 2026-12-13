package source

import "path"

// Docker Hub multi-architecture indexes, including Linux amd64 and arm64.
const (
	observePrometheusImage   = "docker.io/prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c"   // v3.17.0
	observeAlertmanagerImage = "docker.io/prom/alertmanager@sha256:4e3d029e69c7f61dd53a2b31a3dc427a2b81736cffca185c0854075e07969e36" // v0.35.1
	observeLokiImage         = "docker.io/grafana/loki@sha256:4c86f2ad5003304c8da84d29da2279b04eb999d716f8089c88e4fa4a44b0781e"      // 3.7.11
	observeGrafanaImage      = "docker.io/grafana/grafana@sha256:0dcf4655bb133fe9f477dadc16c89b28d3da234b4598221ea693c391ac0d68b2"   // 13.4.0
)

type observeWorkload struct {
	component, image, readyPath string
	port                        int
	dataDir, dataLimit          string
	requests, limits            map[string]string
	configFiles, args           []string
}

func observeWorkloads(s ObserveSpec) []PlatformObject {
	workloads := []observeWorkload{
		{
			component: "prometheus", image: observePrometheusImage, port: 9090, readyPath: "/-/ready",
			dataDir: "/prometheus", dataLimit: "4Gi",
			requests:    map[string]string{"cpu": "100m", "memory": "256Mi", "ephemeral-storage": "256Mi"},
			limits:      map[string]string{"cpu": "1", "memory": "1Gi", "ephemeral-storage": "5Gi"},
			configFiles: []string{"/etc/prometheus/prometheus.yml", "/etc/prometheus/rules.yml"},
			args:        []string{"--config.file=/etc/prometheus/prometheus.yml", "--storage.tsdb.path=/prometheus", "--storage.tsdb.retention.time=24h"},
		},
		{
			component: "alertmanager", image: observeAlertmanagerImage, port: 9093, readyPath: "/-/ready",
			dataDir: "/alertmanager", dataLimit: "256Mi",
			requests:    map[string]string{"cpu": "25m", "memory": "64Mi", "ephemeral-storage": "64Mi"},
			limits:      map[string]string{"cpu": "250m", "memory": "256Mi", "ephemeral-storage": "512Mi"},
			configFiles: []string{"/etc/alertmanager/alertmanager.yml"},
			args:        []string{"--config.file=/etc/alertmanager/alertmanager.yml", "--storage.path=/alertmanager", "--cluster.listen-address="},
		},
		{
			component: "loki", image: observeLokiImage, port: 3100, readyPath: "/ready",
			dataDir: "/loki", dataLimit: "4Gi",
			requests:    map[string]string{"cpu": "100m", "memory": "256Mi", "ephemeral-storage": "256Mi"},
			limits:      map[string]string{"cpu": "1", "memory": "1Gi", "ephemeral-storage": "5Gi"},
			configFiles: []string{"/etc/loki/loki.yml"},
			args:        []string{"-config.file=/etc/loki/loki.yml"},
		},
		{
			component: "grafana", image: observeGrafanaImage, port: 3000, readyPath: "/api/health",
			dataDir: "/var/lib/grafana", dataLimit: "1Gi",
			requests: map[string]string{"cpu": "100m", "memory": "256Mi", "ephemeral-storage": "128Mi"},
			limits:   map[string]string{"cpu": "1", "memory": "768Mi", "ephemeral-storage": "2Gi"},
			configFiles: []string{
				"/etc/grafana/provisioning/datasources/datasources.yaml",
				"/etc/grafana/provisioning/dashboards/dashboards.yaml",
				"/var/lib/grafana/dashboards/overview.json",
			},
		},
	}
	var objects []PlatformObject
	for _, w := range workloads {
		name := s.Name + "-" + w.component
		selector := map[string]string{
			"app.kubernetes.io/part-of":   s.Name,
			"app.kubernetes.io/component": w.component,
		}
		service := platformObject(s.target(), "v1", "Service", name, PlatformObject{
			"type": "ClusterIP", "selector": selector,
			"ports": []PlatformObject{{"port": w.port, "targetPort": w.port, "protocol": "TCP"}},
		})
		deployment := platformObject(s.target(), "apps/v1", "Deployment", name, PlatformObject{
			"replicas": 1,
			"strategy": PlatformObject{"type": "Recreate"},
			"selector": PlatformObject{"matchLabels": selector},
			"template": PlatformObject{"metadata": PlatformObject{"labels": selector}, "spec": w.pod(s)},
		})
		objects = append(objects, service, deployment)
	}
	return objects
}

func (w observeWorkload) pod(s ObserveSpec) PlatformObject {
	mounts := []PlatformObject{
		{"name": "data", "mountPath": w.dataDir},
		{"name": "tmp", "mountPath": "/tmp"},
	}
	// The ConfigMap is immutable. File mounts preserve the image's other
	// provisioning directories and keep Grafana's data directory writable.
	var items []PlatformObject
	for _, file := range w.configFiles {
		key := path.Base(file)
		items = append(items, PlatformObject{"key": key, "path": key})
		mounts = append(mounts, PlatformObject{"name": "config", "mountPath": file, "subPath": key, "readOnly": true})
	}
	volumes := []PlatformObject{
		{"name": "data", "emptyDir": PlatformObject{"sizeLimit": w.dataLimit}},
		{"name": "tmp", "emptyDir": PlatformObject{"sizeLimit": "64Mi"}},
		{"name": "config", "configMap": PlatformObject{"name": s.Name + "-config", "items": items}},
	}
	if w.component == "alertmanager" {
		for _, r := range []struct{ name, secret, key string }{
			{"slack", s.SlackSecret, "webhook-url"},
			{"telegram", s.TelegramSecret, "bot-token"},
		} {
			if r.secret == "" {
				continue
			}
			volumes = append(volumes, PlatformObject{"name": r.name, "secret": PlatformObject{
				"secretName": r.secret, "defaultMode": 0440,
				"items": []PlatformObject{{"key": r.key, "path": r.key}},
			}})
			mounts = append(mounts, PlatformObject{"name": r.name, "mountPath": "/etc/receivers/" + r.name, "readOnly": true})
		}
	}
	container := PlatformObject{
		"name": w.component, "image": w.image,
		"ports": []PlatformObject{{"containerPort": w.port}},
		"readinessProbe": PlatformObject{
			"httpGet":        PlatformObject{"path": w.readyPath, "port": w.port},
			"timeoutSeconds": 3, "periodSeconds": 5,
		},
		"securityContext": PlatformObject{
			"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
			"capabilities": PlatformObject{"drop": []string{"ALL"}},
		},
		"resources":    PlatformObject{"requests": w.requests, "limits": w.limits},
		"volumeMounts": mounts,
	}
	if len(w.args) > 0 {
		container["args"] = w.args
	}
	if w.component == "grafana" {
		container["env"] = []PlatformObject{
			{"name": "GF_SECURITY_ADMIN_PASSWORD", "valueFrom": PlatformObject{
				"secretKeyRef": PlatformObject{"name": s.AdminSecret, "key": "password"},
			}},
			{"name": "GF_USERS_ALLOW_SIGN_UP", "value": "false"},
			{"name": "GF_AUTH_ANONYMOUS_ENABLED", "value": "false"},
			{"name": "GF_PLUGINS_PREINSTALL_DISABLED", "value": "true"},
		}
	}
	return PlatformObject{
		"automountServiceAccountToken": false,
		"securityContext": PlatformObject{
			"runAsNonRoot": true, "runAsUser": 10001, "runAsGroup": 10001, "fsGroup": 10001,
			"seccompProfile": PlatformObject{"type": "RuntimeDefault"},
		},
		"containers": []PlatformObject{container},
		"volumes":    volumes,
	}
}
