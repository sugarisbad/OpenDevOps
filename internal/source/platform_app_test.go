package source

import (
	"maps"
	"reflect"
	"strings"
	"testing"
)

func platformAppTestSpec() PlatformSpec {
	return PlatformSpec{
		Namespace: "demo", Name: "api", Port: 8081, Replicas: 2,
		Image: "registry.example.com/api@sha256:" + strings.Repeat("a", 64),
	}
}

func TestPlatformAppDeployment(t *testing.T) {
	s := platformAppTestSpec()
	objects := platformApp(s)
	if len(objects) != 2 || objects[0]["kind"] != "Service" || objects[0]["apiVersion"] != "v1" ||
		objects[1]["kind"] != "Deployment" || objects[1]["apiVersion"] != "apps/v1" {
		t.Fatalf("unexpected default objects: %v", objects)
	}
	service, deployment := objects[0]["spec"].(PlatformObject), objects[1]["spec"].(PlatformObject)
	template := deployment["template"].(PlatformObject)
	labels := template["metadata"].(PlatformObject)["labels"].(map[string]string)
	if labels["app.kubernetes.io/part-of"] != s.Name || labels["app.kubernetes.io/component"] != "app" ||
		!maps.Equal(labels, service["selector"].(map[string]string)) ||
		!maps.Equal(labels, deployment["selector"].(PlatformObject)["matchLabels"].(map[string]string)) {
		t.Fatal("selectors must match only this application's pods")
	}
	pod := template["spec"].(PlatformObject)
	container := pod["containers"].([]PlatformObject)[0]
	if deployment["replicas"] != s.Replicas || container["image"] != s.Image ||
		container["command"] != nil || container["args"] != nil || container["env"] != nil || pod["imagePullSecrets"] != nil {
		t.Fatalf("unexpected default workload: %v", deployment)
	}
	port := service["ports"].([]PlatformObject)[0]
	probe := container["readinessProbe"].(PlatformObject)["tcpSocket"].(PlatformObject)
	if service["type"] != "ClusterIP" || port["port"] != s.Port || port["targetPort"] != s.Port ||
		container["ports"].([]PlatformObject)[0]["containerPort"] != s.Port || probe["port"] != s.Port {
		t.Fatal("service, container and TCP readiness probe must agree on the application port")
	}
	ps, cs := pod["securityContext"].(PlatformObject), container["securityContext"].(PlatformObject)
	if pod["automountServiceAccountToken"] != false || ps["runAsNonRoot"] != true || ps["runAsUser"].(int) <= 0 ||
		ps["seccompProfile"].(PlatformObject)["type"] != "RuntimeDefault" || cs["allowPrivilegeEscalation"] != false ||
		!reflect.DeepEqual(cs["capabilities"].(PlatformObject)["drop"], []string{"ALL"}) {
		t.Fatal("expected a restricted non-root pod")
	}
}

func TestPlatformAppIngressAndScaling(t *testing.T) {
	s := platformAppTestSpec()
	s.Host, s.IngressClass = "api.example.com", "nginx"
	plain := platformApp(s)
	if len(plain) != 3 || plain[2]["spec"].(PlatformObject)["tls"] != nil || plain[2]["metadata"].(PlatformObject)["annotations"] != nil {
		t.Fatal("plain ingress should not enable TLS, ExternalDNS or scaling")
	}
	s.TLSSecret, s.ExternalDNS, s.MaxReplicas = "api-cert", true, 6
	objects := platformApp(s)
	if len(objects) != 4 || objects[2]["kind"] != "Ingress" || objects[2]["apiVersion"] != "networking.k8s.io/v1" ||
		objects[3]["kind"] != "HorizontalPodAutoscaler" || objects[3]["apiVersion"] != "autoscaling/v2" {
		t.Fatalf("unexpected objects: %v", objects)
	}
	for _, obj := range objects {
		meta := obj["metadata"].(PlatformObject)
		if meta["name"] != s.Name || meta["namespace"] != s.Namespace {
			t.Fatalf("wrong identity for %s: %v", obj["kind"], meta)
		}
	}
	ingress := objects[2]["spec"].(PlatformObject)
	rule := ingress["rules"].([]PlatformObject)[0]
	path := rule["http"].(PlatformObject)["paths"].([]PlatformObject)[0]
	backend := path["backend"].(PlatformObject)["service"].(PlatformObject)
	if ingress["ingressClassName"] != s.IngressClass || rule["host"] != s.Host || path["path"] != "/" || path["pathType"] != "Prefix" ||
		backend["name"] != s.Name || backend["port"].(PlatformObject)["number"] != s.Port {
		t.Fatalf("incorrect ingress route: %v", ingress)
	}
	tls := ingress["tls"].([]PlatformObject)[0]
	annotations := objects[2]["metadata"].(PlatformObject)["annotations"].(map[string]string)
	if tls["secretName"] != s.TLSSecret || tls["hosts"].([]string)[0] != s.Host || annotations["external-dns.alpha.kubernetes.io/hostname"] != s.Host {
		t.Fatal("TLS and DNS must use the ingress host")
	}
	hpa := objects[3]["spec"].(PlatformObject)
	ref := hpa["scaleTargetRef"].(PlatformObject)
	metric := hpa["metrics"].([]PlatformObject)[0]
	resource := metric["resource"].(PlatformObject)
	target := resource["target"].(PlatformObject)
	pod := objects[1]["spec"].(PlatformObject)["template"].(PlatformObject)["spec"].(PlatformObject)
	requests := pod["containers"].([]PlatformObject)[0]["resources"].(PlatformObject)["requests"].(map[string]string)
	if ref["name"] != s.Name || ref["kind"] != "Deployment" || ref["apiVersion"] != "apps/v1" ||
		hpa["minReplicas"] != s.Replicas || hpa["maxReplicas"] != s.MaxReplicas || metric["type"] != "Resource" ||
		resource["name"] != "cpu" || target["type"] != "Utilization" || target["averageUtilization"] != 70 || requests["cpu"] == "" {
		t.Fatalf("expected CPU autoscaling for the app: %v", hpa)
	}
}

func TestPlatformAppConnections(t *testing.T) {
	for _, tc := range []struct{ engine, port, user, database string }{
		{"postgres", "5432", "app", "app"},
		{"mysql", "3306", "app", "app"},
		{"redis", "6379", "default", "0"},
	} {
		t.Run(tc.engine, func(t *testing.T) {
			s := platformAppTestSpec()
			s.Database, s.DBSecret, s.ObjectSecret, s.PullSecret = tc.engine, "credentials", "storage", "registry"
			deployment := platformApp(s)[1]["spec"].(PlatformObject)
			pod := deployment["template"].(PlatformObject)["spec"].(PlatformObject)
			if pod["imagePullSecrets"].([]PlatformObject)[0]["name"] != s.PullSecret {
				t.Fatal("wrong registry secret")
			}
			values := map[string]string{"DB_HOST": "api-db", "DB_PORT": tc.port, "DB_USER": tc.user, "DB_NAME": tc.database}
			refs := map[string]PlatformObject{
				"DB_PASSWORD":           {"name": s.DBSecret, "key": "password"},
				"S3_ENDPOINT":           {"name": s.ObjectSecret, "key": "endpoint"},
				"S3_BUCKET":             {"name": s.ObjectSecret, "key": "bucket"},
				"AWS_ACCESS_KEY_ID":     {"name": s.ObjectSecret, "key": "access-key"},
				"AWS_SECRET_ACCESS_KEY": {"name": s.ObjectSecret, "key": "secret-key"},
			}
			for _, entry := range pod["containers"].([]PlatformObject)[0]["env"].([]PlatformObject) {
				name := entry["name"].(string)
				if value, ok := values[name]; ok {
					if entry["value"] != value || entry["valueFrom"] != nil {
						t.Errorf("incorrect %s: %v", name, entry)
					}
					delete(values, name)
				} else if ref, ok := refs[name]; ok {
					if entry["value"] != nil || !reflect.DeepEqual(entry["valueFrom"].(PlatformObject)["secretKeyRef"], ref) {
						t.Errorf("incorrect secret reference for %s", name)
					}
					delete(refs, name)
				} else {
					t.Errorf("unexpected or duplicate variable %s", name)
				}
			}
			if len(values)+len(refs) != 0 {
				t.Fatalf("missing variables: %v %v", values, refs)
			}
		})
	}
}
