package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

func regionalServer(t *testing.T, header string, h http.HandlerFunc) regionalClient {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := "fixture"
		if header == "Authorization" {
			want = "Bearer fixture"
		}
		if r.Method != "GET" || r.Header.Get(header) != want {
			t.Error("wrong method or header")
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return regionalClient{srv.URL, header, "fixture", srv.Client().Transport}
}
func TestRegionalFailures(t *testing.T) {
	for code, want := range map[int]string{401: "unauthorized", 403: "forbidden", 404: "not_found", 429: "rate_limited", 500: "unavailable", 302: "unavailable", 200: "invalid_response"} {
		c := regionalServer(t, "PRIVATE-TOKEN", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/test" {
				t.Error("followed redirect")
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(code)
			fmt.Fprint(w, "private data")
		})
		if got := c.get(t.Context(), "/test", new(any)); got != want {
			t.Fatalf("%d: %s", code, got)
		}
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	c := regionalServer(t, "X-Auth-Token", func(http.ResponseWriter, *http.Request) { t.Error("request after deadline") })
	if c.get(ctx, "/test", new(any)) != "timeout" {
		t.Fatal("deadline")
	}
	for _, base := range []string{"http://invalid", "https://user:password@invalid", "https://invalid?token=x"} {
		c.base = base
		if c.get(ctx, "/test", new(any)) != "configuration" {
			t.Error("unsafe endpoint")
		}
	}
}
func TestRegionalManaged(t *testing.T) {
	for _, yc := range []bool{true, false} {
		s := RegionalScope{Provider: "selectel", Cluster: "11111111-2222-3333-4444-555555555555"}
		header := "X-Auth-Token"
		if yc {
			s.Provider = "yandex"
			s.Cluster = strings.Repeat("a", 20)
			header = "Authorization"
		}
		if !s.Valid() {
			t.Fatal("scope")
		}
		path := "/clusters/" + s.Cluster
		c := regionalServer(t, header, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case path:
				if yc {
					fmt.Fprintf(w, `{"id":%q,"status":"RUNNING","health":"HEALTHY"}`, s.Cluster)
				} else {
					fmt.Fprintf(w, `{"cluster":{"id":%q,"status":"ACTIVE"}}`, s.Cluster)
				}
			case path + "/nodeGroups":
				switch r.URL.Query().Get("pageToken") {
				case "":
					fmt.Fprintf(w, `{"nodeGroups":[{"clusterId":%q,"id":"one","status":"RUNNING"}],"nextPageToken":"a+b"}`, s.Cluster)
				case "a+b":
					fmt.Fprintf(w, `{"nodeGroups":[{"clusterId":%q,"id":"two","status":"RUNNING"}]}`, s.Cluster)
				default:
					t.Error("bad page token")
				}
			case path + "/nodegroups":
				fmt.Fprintf(w, `{"nodegroups":[{"cluster_id":%q,"id":"one","status":"ACTIVE"}]}`, s.Cluster)
			default:
				t.Error("unexpected endpoint")
			}
		})
		var r analysis.RegionalEvidence
		c.cloud(t.Context(), s, &r)
		for _, v := range r.InspectCloud(s.Provider, s.Cluster) {
			if v.State != "ok" {
				t.Fatal(v)
			}
		}
		if yc && len(r.Groups) != 2 {
			t.Error("missing page")
		}
		r.Groups[0].Status = "confidential"
		if r.InspectCloud(s.Provider, s.Cluster)[1].State != "unknown" {
			t.Error("unknown status")
		}
	}
}
func TestRegionalPagination(t *testing.T) {
	s := RegionalScope{Provider: "yandex", Cluster: strings.Repeat("a", 20)}
	c := regionalServer(t, "Authorization", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "nodeGroups") {
			fmt.Fprint(w, `{"nextPageToken":"loop"}`)
		} else {
			fmt.Fprintf(w, `{"id":%q}`, s.Cluster)
		}
	})
	var r analysis.RegionalEvidence
	c.cloud(t.Context(), s, &r)
	if r.GroupError != "incomplete" {
		t.Fatal(r.GroupError)
	}
	s = RegionalScope{Project: "3", SHA: strings.Repeat("c", 40)}
	c = regionalServer(t, "PRIVATE-TOKEN", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/v4/projects/3/pipelines" || q.Get("sha") != s.SHA || q.Get("sort") != "desc" {
			t.Error("pipeline scope")
		}
		if q.Get("page") == "1" {
			fmt.Fprint(w, "["+strings.Repeat(`{"sha":"other","status":"success"},`, 49)+"{}]")
			return
		}
		fmt.Fprintf(w, `[{"id":7,"sha":%q,"status":"failed"},{"id":6,"sha":%q,"status":"success"}]`, s.SHA, s.SHA)
	})
	c.pipelines(t.Context(), s, &r)
	if r.InspectPipeline(s.SHA).State != "failed" {
		t.Error("wrong SHA or ID")
	}
}
func TestRegionalContext(t *testing.T) {
	var r analysis.RegionalEvidence
	r.Cluster.Master.Endpoints.ExternalV4Endpoint = "https://192.0.2.1"
	calls := 0
	exec := func(_ context.Context, tool string, args ...string) (string, error) {
		calls++
		if tool != "kubectl" || args[0] != "config" {
			t.Fatal("unexpected read")
		}
		return "https://192.0.2.2", nil
	}
	if regionalKube(t.Context(), RegionalScope{Provider: "yandex"}, &r, exec) != "scope_mismatch" || calls != 1 {
		t.Fatal("context mismatch")
	}
	t.Setenv("OPENDEVOPS_SELECTEL_IAM", "do-not-pass")
	t.Setenv("OPENDEVOPS_GITFLIC_TOKEN", "do-not-pass")
	t.Setenv("OPENDEVOPS_YC_IAM", "do-not-pass")
	if strings.Contains(strings.Join(cloudEnv(config.Settings{}), " "), "do-not-pass") {
		t.Fatal("credential inherited")
	}
}

func TestRegionalKubeReads(t *testing.T) {
	s := RegionalScope{Provider: "selectel", Namespace: "demo", Deployment: "api", Context: "trusted"}
	var evidence analysis.RegionalEvidence
	evidence.Cluster.IP = "192.0.2.1"
	calls := 0
	exec := func(_ context.Context, tool string, args ...string) (string, error) {
		calls++
		if tool != "kubectl" {
			t.Fatal("wrong executable")
		}
		if calls == 1 {
			return "https://192.0.2.1", nil
		}
		want := []string{"deployment/api", "replicasets.apps", "pods"}[calls-2]
		if args[0] != "get" || args[1] != want || !strings.Contains(strings.Join(args, " "), "--context=trusted --namespace=demo --server=https://192.0.2.1") {
			t.Fatal("unexpected scope")
		}
		return "{}", nil
	}
	if regionalKube(t.Context(), s, &evidence, exec) != "" || calls != 4 {
		t.Fatal("unexpected reads")
	}
}
