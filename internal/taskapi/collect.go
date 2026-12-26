package taskapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

// projectState persists only validated topology, never annotations, environment or Pod args.
func (w Workload) projectState(live object) []byte {
	if w.image(live) == "" {
		return nil
	}
	m := obj(live["metadata"])
	uid, _ := m["uid"].(string)
	rv, _ := m["resourceVersion"].(string)
	if !dnsPart.MatchString(uid) || !dnsPart.MatchString(rv) {
		return nil
	}
	spec := obj(obj(obj(live["spec"])["template"])["spec"])
	var rows []object
	for _, row := range spec["containers"].([]any) {
		c := obj(row)
		out := object{"name": c["name"], "image": c["image"]}
		if c["volumeMounts"] != nil {
			out["volumeMounts"] = c["volumeMounts"]
		}
		rows = append(rows, out)
	}
	safe := object{"containers": rows}
	if spec["volumes"] != nil {
		safe["volumes"] = spec["volumes"]
	}
	b, _ := json.Marshal(object{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": object{"uid": uid, "resourceVersion": rv, "namespace": w.Namespace, "name": w.Name}, "spec": object{"template": object{"spec": safe}}})
	return b
}

// Collect derives missing review inputs in an operator-owned project directory.
// It never replaces a previous snapshot or clears a replay marker.
func Collect(ctx context.Context, root, name, repo, target string) (string, string, string) {
	if !filepath.IsAbs(root) || !projectName.MatchString(name) || !projectName.MatchString(target) || repo == "" {
		return "", "", "invalid_scope"
	}
	dir := filepath.Join(root, name)
	if st, e := os.Lstat(dir); e != nil || !st.IsDir() {
		return "", "", "missing_project_directory"
	}
	w, ok := loadWorkload(dir)
	if !ok {
		return "", "", "invalid_workload"
	}
	plan := boundedFile(dir, "plan.json")
	if planned(plan) == nil {
		return "", "", "invalid_plan"
	}
	for _, file := range []string{"artifact", "signed.json", "trusted.pem", "expected.json"} {
		if st, e := os.Lstat(filepath.Join(dir, file)); e != nil || !st.Mode().IsRegular() {
			return "", "", "missing_" + file
		}
	}
	repo, err := filepath.Abs(repo)
	if err != nil {
		return "", "", "invalid_repository"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	head, err := source.ReviewHead(ctx, repo)
	if err != nil {
		return "", "", "invalid_repository"
	}
	used := filepath.Join(dir, "used")
	if e := os.Mkdir(used, 0700); e != nil && !os.IsExist(e) {
		return "", "", "invalid_store"
	}
	if reason := source.CheckTaskBuild(dir, func(b source.CheckedBuild) bool {
		return b.SHA == head && w.image(planned(plan)) == w.Repository+"@"+b.Digest && matchSnapshot(filepath.Join(dir, "artifact"), b.Digest[7:])
	}, false); reason != "ok" {
		return "", "", reason
	}
	live := w.current()
	if live == nil {
		return "", "", "read_failed"
	}
	state := w.projectState(live)
	if len(state) == 0 {
		return "", "", "unapproved_topology"
	}
	sum := digest(string(state))
	created := map[string]os.FileInfo{}
	success := false
	defer func() {
		if !success {
			for path, original := range created {
				if st, e := os.Lstat(path); e == nil && os.SameFile(original, st) {
					os.Remove(path)
				}
			}
		}
	}()
	for _, file := range []struct{ name, data string }{{"commit", head}, {"target", target}, {"plan.sha256", digest(string(plan))}, {"state", string(state)}, {"state.sha256", sum}} {
		path := filepath.Join(dir, file.name)
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return "", "", "output_exists_or_unwritable"
		}
		st, e := f.Stat()
		if e != nil {
			f.Close()
			return "", "", "write_failed"
		}
		created[path] = st
		_, e = f.WriteString(file.data)
		if f.Close() != nil || e != nil {
			return "", "", "write_failed"
		}
	}
	hash, reason := Preflight(root, name)
	if reason != "" {
		return "", "", reason
	}
	if current, e := source.ReviewHead(ctx, repo); e != nil || current != head {
		return "", "", "commit_changed"
	}
	success = true
	return hash, sum, ""
}
