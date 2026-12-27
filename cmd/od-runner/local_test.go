package main

import (
	"context"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestLocalScopes(t *testing.T) {
	c := new(agentwire.Client)
	for _, a := range [][]string{{"compose", "demo", "shop"}, {"compose", "demo", "--help", "--allow-local-docker"}, {"systemd", "demo", "*.service"}, {"yc", "test", "https://example.com"}, {"terraform", "test", "path"}} {
		if localTarget(c, a, strings.NewReader("")) == nil {
			t.Fatal(a)
		}
	}
	for _, k := range []string{"terraform", "opentofu"} {
		if localTarget(c, []string{k, "demo"}, strings.NewReader(`{"format_version":"1.0","resource_changes":[{"change":{"actions":["delete"]}}]}`)) != nil {
			t.Fatal(k)
		}
		x := c.Targets[0]
		if agentwire.Allowed(c.Targets, x.ID, "watch-helm") != "" || !strings.Contains(c.Probe(context.Background(), x), "delete=1") {
			t.Fatal("kind")
		}
	}
	if os.Getenv("OD_TEST_UNITS") == "yes" {
		for _, a := range [][]string{{"compose", "demo", "odlab", "--allow-local-docker"}, {"systemd", "demo", "docker.service"}} {
			if localTarget(c, a, strings.NewReader("")) != nil {
				t.Fatal(a)
			}
			result := c.Probe(context.Background(), c.Targets[0])
			t.Log(result)
			if !strings.Contains(result, "running=1") && !strings.Contains(result, "active=1") {
				t.Fatal(a)
			}
		}
	}
}
func TestRemoteScope(t *testing.T) {
	ctx := context.Background()
	yc := "aaaaaaaaaaaaaaaaaaaa/bbbbbbbbbbbbbbbbbbbb"
	gh := "org/repo/123/" + strings.Repeat("c", 40)
	for _, x := range []struct {
		k, scope, raw, want string
		code                int
	}{
		{"yc", yc, `{"id":"bbbbbbbbbbbbbbbbbbbb","folderId":"aaaaaaaaaaaaaaaaaaaa","status":"RUNNING","health":"HEALTHY"}`, "RUNNING/HEALTHY", 200},
		{"yc", yc, `{"id":"bbbbbbbbbbbbbbbbbbbb","folderId":"other"}`, "identity-changed", 200},
		{"github", gh, `{"repository":{"full_name":"org/repo"},"id":123,"head_sha":"` + strings.Repeat("c", 40) + `","status":"completed","conclusion":"success"}`, "success", 200},
		{"github", gh, `{"repository":{"full_name":"other/repo"}}`, "identity-changed", 200},
		{"github", gh, "private", "unavailable", 429}, {"yc", yc, "private", "unavailable", 403},
	} {
		endpoint, _ := endpointFor(x.k, x.scope)
		if !strings.HasPrefix(endpoint, "https://") {
			t.Fatal("endpoint")
		}
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer fixture" {
				t.Error("request")
			}
			w.WriteHeader(x.code)
			w.Write([]byte(x.raw))
		}))
		got := remoteStatus(ctx, s.Client(), x.k, x.scope, s.URL, "fixture")
		s.Close()
		if got != x.want {
			t.Fatal(got)
		}
	}
}
