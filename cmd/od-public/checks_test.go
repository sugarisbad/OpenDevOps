package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestWorkspaceFormats(t *testing.T) {
	for kind, file := range map[string]string{"ansible": "ansible/failed.json", "compose": "cloud/compose-check.json", "oci": "cloud/image-check.json", "sre": "cloud/alert-stream.json", "release": "cloud/release-check.json", "disk": "linux/incident/disk.txt", "service": "linux/incident/service.txt", "pressure": "linux/incident/pressure.txt"} {
		raw, e := os.ReadFile("../../examples/" + file)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = analyze(context.Background(), kind, string(raw), ""); e != nil {
			t.Errorf("%s: %v", kind, e)
		}
	}
	plan := `{"format_version":"1.0","resource_changes":[{"change":{"actions":["delete"]}}]}`
	for kind, raw := range map[string]string{"terraform": plan, "opentofu": plan, "ci": `[{"name":"private-canary","conclusion":"failure","status":"completed"}]`, "yandex": `[{"status":"RUNNING"}]`, "selectel": `[{"Status":"ACTIVE"}]`, "vk": `[{"Status":"ACTIVE"}]`, "logs": "CrashLoopBackOff private-canary", "memory": "MemTotal: 1024 kB\nMemAvailable: 88 kB"} {
		r, e := analyze(context.Background(), kind, raw, "")
		if e != nil {
			t.Errorf("%s: %v", kind, e)
		}
		data, _ := json.Marshal(r)
		if strings.Contains(string(data), "private-canary") {
			t.Fatal("unredacted")
		}
	}
	for _, kind := range []string{"shell", "ci", "release", "runner", "ansible", "compose"} {
		if _, e := analyze(context.Background(), kind, "bad", ""); e == nil {
			t.Fatal(kind)
		}
	}
}
func TestPrivatePaths(t *testing.T) {
	s := service{origin: "https://app.opsmith.ru"}
	for _, p := range []string{"/.env", "/console/001.sql", "/console/settings", "/console/api", "/console/admin", "/console/db.dump", "/console/PG_VERSION", "/console/server.log", "/console/backup.bak"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, s.origin+p, nil))
		if w.Code != 403 {
			t.Fatalf("%s exposed", p)
		}
	}
}
