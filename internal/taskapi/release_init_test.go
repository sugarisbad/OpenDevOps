package taskapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInitRelease(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GITHUB_TOKEN", "dummy-secret")
	for _, n := range []string{"", "../bad", "a/b", "UPPER"} {
		if InitRelease(root, n, "none") == nil {
			t.Fatal(n)
		}
	}
	if InitRelease(root, "demo", "missing") == nil || InitRelease(".", "demo", "none") == nil {
		t.Fatal("invalid input accepted")
	}
	for _, profile := range []string{"none", "istio", "ingress-nginx"} {
		if e := InitRelease(root, profile, profile); e != nil {
			t.Fatal(e)
		}
		dir := filepath.Join(root, profile)
		entries, _ := os.ReadDir(dir)
		if len(entries) != 5 && profile != "none" || profile == "none" && len(entries) != 4 {
			t.Fatal(entries)
		}
		for _, entry := range entries {
			b, e := os.ReadFile(filepath.Join(dir, entry.Name()))
			if e != nil || !strings.HasSuffix(entry.Name(), ".example") || strings.Contains(string(b), "dummy-secret") || strings.Contains(string(b), "%!") || strings.Contains(entry.Name(), ".json.") && !json.Valid(b) {
				t.Fatal(entry.Name())
			}
		}
		file := filepath.Join(dir, "job.json.example")
		if e := os.WriteFile(file, []byte("keep"), 0600); e != nil {
			t.Fatal(e)
		}
		if InitRelease(root, profile, profile) == nil {
			t.Fatal("overwrite")
		}
		if b, _ := os.ReadFile(file); string(b) != "keep" {
			t.Fatal("lost user file")
		}
	}
	if os.Symlink(filepath.Join(root, "demo"), filepath.Join(root, "link")) == nil && InitRelease(root, "link", "none") == nil {
		t.Fatal("followed link")
	}
}
func TestProfileSeries(t *testing.T) {
	p := TrendPolicy{Profile: "istio", Rollout: time.Unix(100, 0), WindowSeconds: 2, MaxGapSeconds: 1}
	w := Workload{Namespace: "demo", Name: "api"}
	raw := parseObject([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"__name__":"od_istio_error_ratio","namespace":"demo","deployment":"api","profile":"istio"},"values":[[99,"0"],[100,"0"],[101,"0"],[102,"0"]]}]}}`))
	check := func(ok bool) {
		t.Helper()
		if _, got := samples(raw, "od_istio_error_ratio", w, p, 0); got != ok {
			t.Fatal(got)
		}
	}
	check(true)
	labels := obj(obj(items(obj(raw["data"])["result"])[0])["metric"])
	labels["other"] = "unexpected"
	check(false)
	delete(labels, "other")
	labels["profile"] = "ingress-nginx"
	check(false)
	obj(raw["data"])["result"] = []any{}
	check(false)
	for _, v := range []string{"unsupported", "istio"} {
		p.Profile = v
		if _, reason := trend(t.Context(), nil, w, p, time.Now()); reason != "invalid_series_policy" {
			t.Fatal(reason)
		}
	}
}
