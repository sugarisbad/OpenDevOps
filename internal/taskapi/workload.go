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

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

type Workload struct {
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	Container  string `json:"container"`
	Repository string `json:"repository"`
	Port       int    `json:"port"`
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
	for _, key := range []string{"volumes", "initContainers", "ephemeralContainers"} {
		if _, ok := spec[key]; ok {
			return ""
		}
	}
	rows, _ := spec["containers"].([]any)
	if len(rows) != 1 {
		return ""
	}
	c := obj(rows[0])
	if c["name"] != w.Container || c["volumeMounts"] != nil || c["volumeDevices"] != nil {
		return ""
	}
	image, _ := c["image"].(string)
	return image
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
	var w Workload
	cfg := boundedFile(dir, "workload.json")
	if !analysis.UniqueJSON(cfg) || json.Unmarshal(cfg, &w) != nil || !dnsPart.MatchString(w.Namespace) || !dnsPart.MatchString(w.Name) || !dnsPart.MatchString(w.Container) || !imageRepo.MatchString(w.Repository) || len(w.Repository) > 255 || w.Port < 1024 || w.Port > 65535 {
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
