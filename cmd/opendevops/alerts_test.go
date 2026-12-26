package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAlertBatch(t *testing.T) {
	t.Setenv("OPENDEVOPS_ALERTMANAGER_TOKEN", "")
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != "GET" || r.URL.Path != "/api/v2/alerts" || r.URL.Query().Get("filter") != "namespace=\"demo\"" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request")
		}
		w.Write([]byte("[]"))
	}))
	defer srv.Close()
	args := []string{"--run", "--namespace", "demo", "--alertmanager", srv.URL}
	var b bytes.Buffer
	if runAlerts(context.Background(), args, strings.NewReader("no\n"), &b, &b) != 2 || hits.Load() != 0 {
		t.Fatal("consent")
	}
	if runAlerts(context.Background(), args, strings.NewReader("yes\n"), &b, &b) != 0 || hits.Load() != 1 {
		t.Fatal(b.String())
	}
	raw, e := os.ReadFile("../../examples/cloud/alert-stream.json")
	var frames []json.RawMessage
	if e != nil || json.Unmarshal(raw, &frames) != nil {
		t.Fatal("fixture")
	}
	p := filepath.Join(t.TempDir(), "frame.json")
	if e = os.WriteFile(p, frames[0], 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b.Reset()
	if runAlerts(ctx, []string{"--watch", p}, nil, &b, &bytes.Buffer{}) != 1 || b.Len() != 0 {
		t.Fatal("cancel")
	}
	if runAlerts(context.Background(), []string{"--watch", p}, nil, &b, &bytes.Buffer{}) != 0 || !strings.Contains(b.String(), "align_pod_timeline") || strings.Contains(b.String(), "CANARY") {
		t.Fatal("watch")
	}
}
