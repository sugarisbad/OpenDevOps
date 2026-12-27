package main

import (
	"context"
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"os"
	"strings"
	"testing"
)

func TestScoped(t *testing.T) {
	for _, s := range []string{"http://127.0.0.1", "https://example.org", "https://169.254.169.254", "https://10.1.1.1/api", "https://u@10.0.0.1", "https://100.100.100.200"} {
		if allowedAPI(s) {
			t.Fatal(s)
		}
	}
	if !allowedAPI("https://10.1.1.2:6443") {
		t.Fatal("private")
	}
	file := os.Getenv("OD_KIND_FILE")
	if file == "" {
		t.Skip("requires disposable kind")
	}
	b, e := os.ReadFile(file)
	var cfg localConfig
	if e != nil || json.Unmarshal(b, &cfg) != nil {
		t.Fatal("config")
	}
	c := agentwire.Client{Project: "fixture"}
	ctx := context.Background()
	if setupWatch(ctx, &c, []string{"kind-odlab", cfg.Clusters[0].Cluster.Server, "shop=team-a/storefront"}, strings.NewReader(string(b))) != nil {
		t.Fatal("watch")
	}
	x := c.Targets[0]
	if v := c.Probe(ctx, x); v != "desired=1 updated=1 ready=1 available=1" {
		t.Fatal(v)
	} else {
		t.Log(v)
	}
	helm := new(agentwire.Client)
	if setupWatch(ctx, helm, []string{"kind-odlab", cfg.Clusters[0].Cluster.Server, "release=od-lab/web@1"}, strings.NewReader(string(b))) != nil {
		t.Fatal("helm metadata")
	}
	if status := helm.Probe(ctx, helm.Targets[0]); !strings.Contains(status, "deployed=1") {
		t.Fatal(status)
	} else {
		t.Log(status)
	}
	x.Alias = "foreign"
	if c.Probe(ctx, x) != "unavailable" {
		t.Fatal("substitution")
	}
}
