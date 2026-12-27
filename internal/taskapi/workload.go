package taskapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

type Workload struct {
	Sidecars   map[string]string `json:"sidecars,omitempty"`
	Scratch    MountPolicy       `json:"scratch,omitempty"`
	Namespace  string            `json:"namespace"`
	Name       string            `json:"name"`
	Container  string            `json:"container"`
	Repository string            `json:"repository"`
	Port       int               `json:"port"`
}

var dnsPart = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var imageRepo = regexp.MustCompile("^[a-z0-9][a-z0-9.-]*(:[0-9]{1,5})?(/[a-z0-9][a-z0-9._-]*)+$")

func boundedFile(dir, name string) []byte {
	path := filepath.Join(dir, name)
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 {
		return nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !opened.Mode().IsRegular() || !os.SameFile(st, opened) {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	if e != nil || len(b) > 2<<20 {
		return nil
	}
	return b
}

type object = map[string]any

func obj(v any) object { m, _ := v.(object); return m }
func parseObject(b []byte) object {
	if !analysis.UniqueJSON(b) {
		return nil
	}
	var v object
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil
	}
	return v
}

func planned(b []byte) object {
	v := parseObject(b)
	if v["kind"] == "Deployment" && v["resource_changes"] == nil {
		return v
	}
	r, e := analysis.ReviewSavedPlan(b)
	if e != nil || r.Blocked || r.Compared {
		return nil
	}
	rows, _ := v["resource_changes"].([]any)
	if len(rows) != 1 {
		return nil
	}
	row := obj(rows[0])
	change := obj(row["change"])
	actions, _ := change["actions"].([]any)
	if row["mode"] != "managed" || row["type"] != "kubernetes_manifest" || len(actions) != 1 || actions[0] != "update" {
		return nil
	}
	if u, ok := change["after_unknown"]; ok && u != false {
		m := obj(u)
		if m == nil {
			return nil
		}
		if unknown, exists := m["manifest"]; exists && unknown != false {
			return nil
		}
	}
	return obj(obj(change["after"])["manifest"])
}

func (w Workload) image(d object) string {
	m := obj(d["metadata"])
	if d["apiVersion"] != "apps/v1" || d["kind"] != "Deployment" || m["namespace"] != w.Namespace || m["name"] != w.Name || m["deletionTimestamp"] != nil {
		return ""
	}
	spec := obj(obj(obj(d["spec"])["template"])["spec"])
	return w.layout(spec)
}

type MountPolicy map[string]map[string]string

var safeMount = regexp.MustCompile("^(/[a-zA-Z0-9_-]+)+$")

func pinned(ref string) bool {
	repo, pin, ok := strings.Cut(ref, "@sha256:")
	return ok && len(ref) <= 330 && imageRepo.MatchString(repo) && tokenPattern.MatchString(pin)
}

func (w Workload) layout(spec object) string {
	for _, k := range []string{"initContainers", "ephemeralContainers"} {
		if _, ok := spec[k]; ok {
			return ""
		}
	}
	if len(w.Sidecars) > 8 || len(w.Scratch) > 8 {
		return ""
	}
	rows, _ := spec["containers"].([]any)
	if len(rows) != 1+len(w.Sidecars) {
		return ""
	}
	volumes, arr := spec["volumes"].([]any)
	if _, exists := spec["volumes"]; exists && !arr {
		return ""
	}
	if len(volumes) != len(w.Scratch) {
		return ""
	}
	seen := map[string]bool{}
	for _, v := range volumes {
		m := obj(v)
		name, _ := m["name"].(string)
		if len(m) != 2 || !dnsPart.MatchString(name) || seen[name] || len(w.Scratch[name]) == 0 || obj(m["emptyDir"]) == nil || len(obj(m["emptyDir"])) != 0 {
			return ""
		}
		seen[name] = true
	}
	names := map[string]bool{}
	main := ""
	count := 0
	for _, row := range rows {
		c := obj(row)
		name, _ := c["name"].(string)
		image, _ := c["image"].(string)
		if !dnsPart.MatchString(name) || names[name] || !pinned(image) || c["volumeDevices"] != nil {
			return ""
		}
		names[name] = true
		if name == w.Container {
			main = image
		} else {
			if w.Sidecars[name] != image {
				return ""
			}
			// Permit the API's standard default fields but no sidecar commands, credentials or privileges.
			for k, v := range c {
				switch k {
				case "name", "image", "volumeMounts":
				case "imagePullPolicy":
					if v != "IfNotPresent" {
						return ""
					}
				case "terminationMessagePath":
					if v != "/dev/termination-log" {
						return ""
					}
				case "terminationMessagePolicy":
					if v != "File" {
						return ""
					}
				case "resources":
					if obj(v) == nil || len(obj(v)) != 0 {
						return ""
					}
				default:
					return ""
				}
			}
		}
		mounts, ok := c["volumeMounts"].([]any)
		if _, exists := c["volumeMounts"]; exists && !ok {
			return ""
		}
		paths := map[string]bool{}
		for _, mount := range mounts {
			m := obj(mount)
			vol, _ := m["name"].(string)
			path, _ := m["mountPath"].(string)
			if len(m) != 2 || !seen[vol] || !safeMount.MatchString(path) || paths[path] || w.Scratch[vol][name] != path {
				return ""
			}
			paths[path] = true
			count++
		}
	}
	for _, m := range w.Scratch {
		count -= len(m)
	}
	if count != 0 {
		return ""
	}
	return main
}

func loadWorkload(dir string) (Workload, bool) {
	var w Workload
	cfg := boundedFile(dir, "workload.json")
	d := json.NewDecoder(bytes.NewReader(cfg))
	d.DisallowUnknownFields()
	if !analysis.UniqueJSON(cfg) || d.Decode(&w) != nil || !dnsPart.MatchString(w.Namespace) || !dnsPart.MatchString(w.Name) || !dnsPart.MatchString(w.Container) || !imageRepo.MatchString(w.Repository) || len(w.Repository) > 255 || w.Port < 1024 || w.Port > 65535 {
		return w, false
	}
	return w, true
}
func (w Workload) current() object {
	tr := &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 8192}
	client := http.Client{Transport: tr, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	url := "http://127.0.0.1:" + strconv.Itoa(w.Port) + "/apis/apps/v1/namespaces/" + w.Namespace + "/deployments/" + w.Name
	res, e := client.Get(url)
	if e != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if e != nil {
		return nil
	}
	return parseObject(b)
}

// An operator pins the proxy, target and repository independently of the plan.
func inspectImage(dir, planSHA, stateSHA, pin string) (Workload, string) {
	w, ok := loadWorkload(dir)
	if !ok {
		return w, "invalid_workload"
	}
	plan, state := boundedFile(dir, "plan.json"), boundedFile(dir, "state")
	if digest(string(plan)) != planSHA || digest(string(state)) != stateSHA {
		return w, "state_changed"
	}
	desired := planned(plan)
	if desired == nil || w.image(desired) != w.Repository+"@"+pin {
		return w, "image_mismatch"
	}
	snapshot := parseObject(state)
	if rows, ok := parseObject(plan)["resource_changes"].([]any); ok {
		before := obj(obj(obj(obj(rows[0])["change"])["before"])["manifest"])
		if w.image(before) == "" || w.image(before) != w.image(snapshot) {
			return w, "state_changed"
		}
	}
	live := w.current()
	if live == nil {
		return w, "read_failed"
	}
	if w.image(snapshot) == "" || w.image(live) != w.image(snapshot) {
		return w, "state_changed"
	}
	for _, key := range []string{"uid", "resourceVersion"} {
		value, _ := obj(snapshot["metadata"])[key].(string)
		if strings.TrimSpace(value) == "" || obj(live["metadata"])[key] != value {
			return w, "state_changed"
		}
	}
	return w, ""
}
