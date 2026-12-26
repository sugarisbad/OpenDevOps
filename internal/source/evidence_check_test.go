package source

import (
	"context"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestImageScope(t *testing.T) {
	raw, e := os.ReadFile("../../examples/cloud/image-check.json")
	if e != nil {
		t.Fatal(e)
	}
	s, e := analysis.ParseImageSample(raw)
	if e != nil || !analysis.CheckImage(s).Matched() {
		t.Fatal(e)
	}
	manifest := s.Manifest
	s.Manifest = ""
	for code, state := range map[int]string{200: "matched", 301: "unavailable", 401: "unauthorized", 403: "forbidden", 404: "not_found", 429: "rate_limited"} {
		tr := fixRoundTrip(func(req *http.Request) (*http.Response, error) {
			if req.Method != "GET" || req.URL.String() != "https://cr.yandex/v2/demo/app/manifests/"+s.CI || req.Header.Get("Authorization") != "" {
				t.Fatal("request scope")
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(manifest))}, nil
		})
		r := readManifest(t.Context(), s, tr)
		if r.Registry != state || r.Matched() != (code == 200) {
			t.Fatal(r)
		}
	}
	if readManifest(t.Context(), s, fixRoundTrip(func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })).Registry != "timeout" {
		t.Fatal("timeout")
	}
	s.Manifest = manifest + " "
	if analysis.CheckImage(s).Registry != "digest_mismatch" {
		t.Fatal("tamper")
	}
	s.Manifest = manifest
	s.Architecture = "arm64"
	if analysis.CheckImage(s).Platform != "not_found" {
		t.Fatal("wrong platform")
	}
	s.Architecture = "amd64"
	s.Runtime = "containerd://" + s.CI
	if analysis.CheckImage(s).Runtime != "unknown" {
		t.Fatal("bare ID")
	}
}
func TestRegionalMetadata(t *testing.T) {
	t.Setenv("OPENDEVOPS_YC_IAM", "canary")
	id, folder := strings.Repeat("a", 20), strings.Repeat("b", 20)
	yes := func(string) bool { return true }
	for kind, base := range map[string]string{"service-account": "iam.api.cloud.yandex.net/iam/v1/serviceAccounts/", "lockbox": "lockbox.api.cloud.yandex.net/lockbox/v1/secrets/", "postgresql": "mdb.api.cloud.yandex.net/managed-postgresql/v1/clusters/"} {
		for code, state := range map[int]string{200: "readable", 401: "unauthorized", 403: "forbidden", 429: "rate_limited", 302: "unavailable"} {
			tr := fixRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != "https://"+base+id || req.Method != "GET" || req.Header.Get("Authorization") != "Bearer canary" {
					t.Fatal("metadata scope")
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"id":"` + id + `","folderId":"` + folder + `","status":"CANARY","health":"CANARY","labels":{"key":"CANARY"}}`))}, nil
			})
			r, e := ycMetadata(t.Context(), kind, folder, id, yes, tr)
			if e != nil || r.Access != state || r.Status == "CANARY" || r.Health == "CANARY" {
				t.Fatal(r, e)
			}
			if code == 200 {
				r, e = ycMetadata(t.Context(), kind, id, id, yes, tr)
				if e != nil || r.Access != "scope_mismatch" {
					t.Fatal("folder mismatch")
				}
			}
		}
	}
	t.Setenv("OPENDEVOPS_SELECTEL_MKS", "https://example.test/v2")
	t.Setenv("OPENDEVOPS_SELECTEL_IAM", "canary")
	a := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	b := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	tr := fixRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/v2/clusters/"+a || req.Header.Get("X-Auth-Token") != "canary" {
			t.Fatal("MKS scope")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"cluster":{"id":"` + a + `","project_id":"` + b + `"}}`))}, nil
	})
	if r, e := SelectelProject(t.Context(), b, a, yes, tr); e != nil || r != "matched" {
		t.Fatal(r, e)
	}
	if r, _ := SelectelProject(t.Context(), a, a, yes, tr); r != "scope_mismatch" {
		t.Fatal(r)
	}
	for target, state := range map[string]string{"https://demo.storage.test": "virtual_hosted", "https://storage.test/demo": "path_style", "https://storage.test/demo/item": "scope_mismatch", "https://storage.test/demo?token=canary": "invalid"} {
		if got := SelectelBucket("storage.test", "demo", target); got != state {
			t.Fatal(got)
		}
	}
}

func TestVKCSPlan(t *testing.T) {
	b, e := os.ReadFile("../../examples/cloud/vkcs-check.json")
	if e != nil {
		t.Fatal(e)
	}
	for value, blocked := range map[string]bool{"[]": true, `["0.0.0.0/0"]`: true, `["::/0"]`: true, `["192.0.2.0/24"]`: false} {
		r, err := analysis.CheckVKPlan([]byte(strings.Replace(string(b), "[]", value, 1)))
		if err != nil || r.Blocked != blocked {
			t.Fatal(r, err)
		}
	}
}

func TestMoniumMetadata(t *testing.T) {
	t.Setenv("OPENDEVOPS_YC_IAM", "canary")
	for response, want := range map[string]string{`{"names":["cpu.other","cpu"]}`: "present", `{"names":["cpu.other"]}`: "not_observed", `{"names":["cpu"],"nextPageToken":"more"}`: "unknown"} {
		tr := fixRoundTrip(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host != "monitoring.api.cloud.yandex.net" || req.URL.Path != "/monitoring/v2/metrics/names" || req.URL.Query().Get("nameFilter") != "cpu" {
				t.Fatal("scope")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
		})
		r, e := ycMetadata(t.Context(), "metric", strings.Repeat("a", 20), "cpu", func(string) bool { return true }, tr)
		if e != nil || r.Status != want {
			t.Fatal(r, e)
		}
	}
}
