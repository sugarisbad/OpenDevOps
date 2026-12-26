package taskapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func deploymentFixture(pin string) string {
	return `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"uid":"uid","resourceVersion":"5","namespace":"demo","name":"api"},"spec":{"template":{"spec":{"containers":[{"name":"app","image":"registry.test/demo@` + pin + `"}]}}}}`
}

func TestImageBinding(t *testing.T) {
	pin := "sha256:" + digest("manifest")
	raw := deploymentFixture(pin)
	for _, v := range []string{
		strings.Replace(raw, "demo", "wrong", 1), strings.Replace(raw, "api\"", "other\"", 1),
		strings.Replace(raw, "app\"", "wrong\"", 1), strings.Replace(raw, pin, "latest", 1),
		strings.Replace(raw, `"containers":[`, `"containers":[{"name":"side"},`, 1),
		strings.Replace(raw, `"containers":`, `"volumes":[{}],"containers":`, 1),
		strings.Replace(raw, `"containers":`, `"initContainers":[{}],"containers":`, 1),
		strings.Replace(raw, `"image":`, `"image":"fake","image":`, 1),
	} {
		w := Workload{Namespace: "demo", Name: "api", Container: "app"}
		if w.image(planned([]byte(v))) == "registry.test/demo@"+pin {
			t.Fatal("accepted malformed workload")
		}
	}
	plan := `{"format_version":"1.2","resource_changes":[{"mode":"managed","type":"kubernetes_manifest","address":"kubernetes_manifest.demo","change":{"actions":["update"],"after":{"manifest":` + raw + `}}}]}`
	if planned([]byte(plan)) == nil || planned([]byte(strings.Replace(plan, `"after":`, `"after_unknown":{"manifest":true},"after":`, 1))) != nil {
		t.Fatal("manifest plan")
	}
}

func testProxy(t *testing.T, dir, state string) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/apis/apps/v1/namespaces/demo/deployments/api" {
			t.Error("unexpected request")
			w.WriteHeader(400)
			return
		}
		if _, e := os.Stat(filepath.Join(dir, "drift")); e == nil {
			fmt.Fprint(w, strings.Replace(state, `"resourceVersion":"5"`, `"resourceVersion":"6"`, 1))
			return
		}
		fmt.Fprint(w, state)
	}))
	t.Cleanup(srv.Close)
	cfg := fmt.Sprintf(`{"namespace":"demo","name":"api","container":"app","repository":"registry.test/demo","port":%s}`, strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	if !json.Valid([]byte(cfg)) || os.WriteFile(filepath.Join(dir, "workload.json"), []byte(cfg), 0600) != nil {
		t.Fatal("proxy config")
	}
}

// TestKindImage runs only against the private loopback proxy of the disposable CI cluster.
func TestKindImage(t *testing.T) {
	dir := os.Getenv("OPENDEVOPS_KIND_REVIEW")
	if dir == "" {
		t.Skip("disposable kind only")
	}
	idx := filepath.Join(dir, "index-test")
	cfg, _ := loadWorkload(dir)
	node := nodePlatform(func(path, label string) (object, int) {
		client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, e := client.Get(fmt.Sprintf("http://127.0.0.1:%d%s", cfg.Port, path))
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		if e != nil {
			t.Fatal(e)
		}
		return parseObject(raw), res.StatusCode
	}, "opendevops-observe-control-plane", map[string]platform{})
	if source.CheckTaskBuild(idx, func(b source.CheckedBuild) bool {
		return platformMatch(boundedFile(idx, "artifact"), cfg.Repository, b.Digest, "sha256:"+digest(string(boundedFile(dir, "artifact"))), node) == "matched"
	}, false) != "ok" {
		t.Fatal("signed fixture index and real kind node")
	}
	t.Log("verified signed fixture index for", node.os, node.arch)
	plan := boundedFile(dir, "plan.json")
	state := boundedFile(dir, "state")
	status := source.CheckTaskBuild(dir, func(b source.CheckedBuild) bool {
		if !matchSnapshot(filepath.Join(dir, "artifact"), strings.TrimPrefix(b.Digest, "sha256:")) {
			return false
		}
		if _, reason := inspectImage(dir, digest(string(plan)), digest(string(state)), b.Digest); reason != "" {
			t.Fatal(reason)
		}
		snapshot := parseObject(state)
		obj(snapshot["metadata"])["resourceVersion"] = "stale"
		stale, _ := json.Marshal(snapshot)
		copyDir := t.TempDir()
		for name, content := range map[string][]byte{"plan.json": plan, "state": stale, "workload.json": boundedFile(dir, "workload.json")} {
			if os.WriteFile(filepath.Join(copyDir, name), content, 0600) != nil {
				t.Fatal("fixture")
			}
		}
		if _, reason := inspectImage(copyDir, digest(string(plan)), digest(string(stale)), b.Digest); reason != "state_changed" {
			t.Fatal("stale snapshot accepted", reason)
		}
		return true
	}, true)
	if status != "ok" {
		t.Fatal(status)
	}
}

func TestExactTopology(t *testing.T) {
	img := "registry.test/demo@sha256:" + digest("helper")
	w := Workload{Namespace: "demo", Name: "api", Container: "app", Repository: "registry.test/demo", Sidecars: map[string]string{"helper": img}, Scratch: MountPolicy{"scratch": {"app": "/cache", "helper": "/work"}}}
	d := parseObject([]byte(deploymentFixture("sha256:" + digest("main"))))
	spec := obj(obj(obj(d["spec"])["template"])["spec"])
	c := obj(spec["containers"].([]any)[0])
	c["env"] = []any{object{"name": "TOKEN", "value": "CANARY"}}
	c["volumeMounts"] = []any{object{"name": "scratch", "mountPath": "/cache"}}
	spec["volumes"] = []any{object{"name": "scratch", "emptyDir": object{}}}
	spec["containers"] = []any{c, object{"name": "helper", "image": img, "volumeMounts": []any{object{"name": "scratch", "mountPath": "/work"}}}}
	state := w.projectState(d)
	if len(state) == 0 || strings.Contains(string(state), "CANARY") || w.image(parseObject(state)) == "" {
		t.Fatal("invalid projection")
	}
	for _, pair := range [][2]string{{"emptyDir", "secret"}, {"emptyDir", "hostPath"}, {"helper", "rogue"}, {"/cache", "/unexpected"}, {img, "registry.test/demo:latest"}, {img, "registry.test/demo@sha256:" + digest("new")}, {"@sha256:", ":tag@sha256:"}} {
		raw := strings.ReplaceAll(string(state), pair[0], pair[1])
		if w.image(parseObject([]byte(raw))) != "" {
			t.Fatal("accepted topology drift", pair[0])
		}
	}
}
