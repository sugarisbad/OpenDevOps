package source

import (
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestObserveWorkloadRoutingAndIsolation(t *testing.T) {
	s := ObserveSpec{Name: "watch", Namespace: "lab", AdminSecret: "admin-ref"}
	objects := observeWorkloads(s)
	if len(objects) != 8 {
		t.Fatalf("want four Service/Deployment pairs, got %d objects", len(objects))
	}
	for i, tc := range []struct {
		name, publisher, ready string
		port                   int
	}{
		{"prometheus", "prom", "/-/ready", 9090},
		{"alertmanager", "prom", "/-/ready", 9093},
		{"loki", "grafana", "/ready", 3100},
		{"grafana", "grafana", "/api/health", 3000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, dep := objects[2*i], objects[2*i+1]
			if svc["kind"] != "Service" || dep["kind"] != "Deployment" {
				t.Fatal("expected Service then Deployment")
			}
			for _, obj := range []PlatformObject{svc, dep} {
				meta := obj["metadata"].(PlatformObject)
				if meta["name"] != "watch-"+tc.name || meta["namespace"] != "lab" {
					t.Fatalf("wrong identity: %v", meta)
				}
			}
			service, deployment := svc["spec"].(PlatformObject), dep["spec"].(PlatformObject)
			template := deployment["template"].(PlatformObject)
			labels := template["metadata"].(PlatformObject)["labels"].(map[string]string)
			if labels["app.kubernetes.io/part-of"] != s.Name || labels["app.kubernetes.io/component"] != tc.name ||
				!maps.Equal(labels, service["selector"].(map[string]string)) ||
				!maps.Equal(labels, deployment["selector"].(PlatformObject)["matchLabels"].(map[string]string)) {
				t.Fatal("selectors must isolate this component within this stack")
			}
			pod := template["spec"].(PlatformObject)
			containers := pod["containers"].([]PlatformObject)
			if deployment["replicas"] != 1 || deployment["strategy"].(PlatformObject)["type"] != "Recreate" ||
				len(containers) != 1 || containers[0]["name"] != tc.name {
				t.Fatal("expected a single instance with no overlapping rollout")
			}
			c := containers[0]
			image := c["image"].(string)
			if !strings.HasPrefix(image, "docker.io/"+tc.publisher+"/"+tc.name+"@") || !imagePath.MatchString(strings.TrimPrefix(image, "docker.io/")) {
				t.Fatalf("expected a digest-pinned upstream image, got %s", image)
			}
			ports := service["ports"].([]PlatformObject)
			probe := c["readinessProbe"].(PlatformObject)["httpGet"].(PlatformObject)
			if service["type"] != "ClusterIP" || len(ports) != 1 || ports[0]["port"] != tc.port || ports[0]["targetPort"] != tc.port ||
				c["ports"].([]PlatformObject)[0]["containerPort"] != tc.port || probe["port"] != tc.port || probe["path"] != tc.ready {
				t.Fatal("incorrect service, container port or HTTP readiness probe")
			}
			ps, cs := pod["securityContext"].(PlatformObject), c["securityContext"].(PlatformObject)
			if pod["automountServiceAccountToken"] != false || pod["serviceAccountName"] != nil || ps["runAsNonRoot"] != true ||
				ps["runAsUser"] != 10001 || ps["runAsGroup"] != 10001 || ps["fsGroup"] != 10001 ||
				ps["seccompProfile"].(PlatformObject)["type"] != "RuntimeDefault" || cs["allowPrivilegeEscalation"] != false ||
				cs["readOnlyRootFilesystem"] != true || !slices.Contains(cs["capabilities"].(PlatformObject)["drop"].([]string), "ALL") {
				t.Fatal("expected restricted pod without service account access")
			}
			for _, bound := range []string{"requests", "limits"} {
				r := c["resources"].(PlatformObject)[bound].(map[string]string)
				if r["cpu"] == "" || r["memory"] == "" || r["ephemeral-storage"] == "" {
					t.Fatalf("incomplete %s: %v", bound, r)
				}
			}
		})
	}
}

func TestObserveWorkloadFilesAndFlags(t *testing.T) {
	s := ObserveSpec{Name: "watch", Namespace: "lab", AdminSecret: "admin-ref"}
	data := observeConfig(s)["data"].(map[string]string)
	for _, obj := range observeWorkloads(s) {
		if obj["kind"] != "Deployment" {
			continue
		}
		pod := obj["spec"].(PlatformObject)["template"].(PlatformObject)["spec"].(PlatformObject)
		c := pod["containers"].([]PlatformObject)[0]
		name := c["name"].(string)
		dir := "/" + name
		files := []string{"/etc/" + name + "/" + name + ".yml"}
		var args []string
		switch name {
		case "prometheus":
			files = append(files, "/etc/prometheus/rules.yml")
			args = []string{"--config.file=" + files[0], "--storage.tsdb.path=" + dir, "--storage.tsdb.retention.time=24h"}
		case "alertmanager":
			args = []string{"--config.file=" + files[0], "--storage.path=" + dir, "--cluster.listen-address="}
		case "loki":
			args = []string{"-config.file=" + files[0]}
		case "grafana":
			dir = "/var/lib/grafana"
			files = []string{"/etc/grafana/provisioning/datasources/datasources.yaml",
				"/etc/grafana/provisioning/dashboards/dashboards.yaml", dir + "/dashboards/overview.json"}
			env := map[string]PlatformObject{}
			for _, e := range c["env"].([]PlatformObject) {
				env[e["name"].(string)] = e
			}
			password := env["GF_SECURITY_ADMIN_PASSWORD"]
			ref := password["valueFrom"].(PlatformObject)["secretKeyRef"].(PlatformObject)
			if password["value"] != nil || ref["name"] != s.AdminSecret || ref["key"] != "password" ||
				env["GF_USERS_ALLOW_SIGN_UP"]["value"] != "false" || env["GF_AUTH_ANONYMOUS_ENABLED"]["value"] != "false" {
				t.Fatal("Grafana must require login with the existing admin Secret")
			}
		}
		got, _ := c["args"].([]string)
		if !slices.Equal(got, args) || c["command"] != nil || name != "grafana" && c["env"] != nil {
			t.Fatalf("unexpected %s startup settings", name)
		}
		volumes := map[any]PlatformObject{}
		for _, v := range pod["volumes"].([]PlatformObject) {
			volumes[v["name"]] = v
		}
		mounts := map[any]PlatformObject{}
		for _, m := range c["volumeMounts"].([]PlatformObject) {
			mounts[m["mountPath"]] = m
		}
		for _, dest := range []string{dir, "/tmp"} {
			m := mounts[dest]
			if m["readOnly"] == true || volumes[m["name"]]["emptyDir"].(PlatformObject)["sizeLimit"] == nil {
				t.Fatalf("%s needs bounded writable storage at %s", name, dest)
			}
		}
		config := volumes[mounts[files[0]]["name"]]["configMap"].(PlatformObject)
		items := config["items"].([]PlatformObject)
		if len(volumes) != 3 || len(mounts) != 2+len(files) || config["name"] != "watch-config" || len(items) != len(files) {
			t.Fatalf("%s should receive only its required files", name)
		}
		for _, file := range files {
			m, key := mounts[file], path.Base(file)
			if data[key] == "" || m["readOnly"] != true || m["name"] != mounts[files[0]]["name"] ||
				!slices.ContainsFunc(items, func(item PlatformObject) bool { return item["key"] == key && item["path"] == m["subPath"] }) {
				t.Fatalf("%s missing read-only projection of %s", name, file)
			}
		}
	}
}

func TestObserveWorkloadReceiverSecrets(t *testing.T) {
	s := ObserveSpec{Name: "watch", Namespace: "lab", AdminSecret: "admin-ref"}
	base := observeWorkloads(s)
	for _, tc := range []struct{ slack, telegram string }{{"hook", ""}, {"", "bot"}, {"hook", "bot"}} {
		s.SlackSecret, s.TelegramSecret = tc.slack, tc.telegram
		want := map[string]string{}
		if tc.slack != "" {
			want["/etc/receivers/slack/webhook-url"] = tc.slack
		}
		if tc.telegram != "" {
			want["/etc/receivers/telegram/bot-token"] = tc.telegram
		}
		objects := observeWorkloads(s)
		for i, obj := range objects {
			if i != 3 && !reflect.DeepEqual(obj, base[i]) {
				t.Fatalf("receivers changed object %d outside Alertmanager", i)
			}
		}
		pod := objects[3]["spec"].(PlatformObject)["template"].(PlatformObject)["spec"].(PlatformObject)
		c := pod["containers"].([]PlatformObject)[0]
		got := map[string]string{}
		for _, v := range pod["volumes"].([]PlatformObject) {
			secret, ok := v["secret"].(PlatformObject)
			if !ok {
				continue
			}
			items := secret["items"].([]PlatformObject)
			if len(items) != 1 || items[0]["path"] != items[0]["key"] {
				t.Fatal("receiver must project exactly its credential key")
			}
			for _, m := range c["volumeMounts"].([]PlatformObject) {
				if m["name"] == v["name"] && m["readOnly"] == true {
					got[path.Join(m["mountPath"].(string), items[0]["path"].(string))] = secret["secretName"].(string)
				}
			}
		}
		if c["env"] != nil || !maps.Equal(got, want) {
			t.Fatalf("receiver files: got %v, want %v", got, want)
		}
	}
}
