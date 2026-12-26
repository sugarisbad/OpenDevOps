package source

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const mwPage = `{"items":[{"kind":"mk8s/v1/Cluster","metadata":{"id":"mk8s/projects/demo/clusters/test"},"spec":{},"status":{"ready":{"state":"FAILED"}}}]}`
const twPage = `{"meta":{"total":2},"clusters":[{"id":1,"project_id":42,"status":"future"},{"id":2,"project_id":43,"status":"future"}]}`

func TestFleetScope(t *testing.T) {
	r, e := FleetSnapshot("timeweb", "42", []byte(twPage))
	if e != nil || r.Unknown != 1 || r.Total != 1 {
		t.Fatal(r, e)
	}
	for _, raw := range []string{strings.Replace(mwPage, "demo", "other", 1), strings.Replace(mwPage, "items", "rows", 1), strings.Replace(mwPage, "{", `{"items":[],`, 1), strings.Replace(mwPage, "{", `{"nextPageToken":"more",`, 1)} {
		if _, e := FleetSnapshot("mws", "demo", []byte(raw)); e == nil {
			t.Fatal("accepted invalid inventory")
		}
	}
	for _, raw := range []string{strings.Replace(twPage, "project_id", "other", 1), strings.Replace(twPage, "total\":2", "total\":3", 1), strings.Replace(twPage, "id\":2", "id\":1", 1)} {
		if _, e := FleetSnapshot("timeweb", "42", []byte(raw)); e == nil {
			t.Fatal("accepted incomplete page")
		}
	}
}

func TestFleetHTTPS(t *testing.T) {
	for _, provider := range []string{"mws", "timeweb"} {
		project := "demo"
		if provider == "timeweb" {
			project = "42"
		}
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer test" || r.Method != "GET" {
				t.Error("incorrect request")
			}
			switch r.RequestURI {
			case "/mk8s/v1/projects/demo/clusters?pageSize=100":
				fmt.Fprint(w, strings.Replace(mwPage, "{", `{"nextPageToken":"a&b",`, 1))
			case "/mk8s/v1/projects/demo/clusters?pageSize=100&pageToken=a%26b":
				fmt.Fprint(w, strings.NewReplacer("FAILED", "SECRET", "/test", "/two").Replace(mwPage))
			case "/api/v1/k8s/clusters?limit=100&offset=0":
				fmt.Fprint(w, `{"meta":{"total":2},"clusters":[{"id":1,"project_id":42,"status":"SECRET"}]}`)
			case "/api/v1/k8s/clusters?limit=100&offset=1":
				fmt.Fprint(w, `{"meta":{"total":2},"clusters":[{"id":2,"project_id":42,"status":"SECRET"}]}`)
			default:
				t.Error("incorrect path")
				w.WriteHeader(400)
			}
		}))
		c := regionalClient{s.URL, "Authorization", "test", s.Client().Transport}
		r, e := c.fleet(context.Background(), provider, project)
		s.Close()
		b, _ := json.Marshal(r)
		if e != nil || r.Total != 2 || r.Unknown+r.Failed != 2 || provider == "mws" && r.Failed != 1 || strings.Contains(string(b), "SECRET") {
			t.Fatal(r, e)
		}
	}
}

func TestFleetErrors(t *testing.T) {
	for code, want := range map[int]string{401: "unauthorized", 403: "forbidden", 429: "rate_limited", 302: "unavailable", 500: "unavailable", 0: "timeout"} {
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if code == 0 {
				return
			}
			w.Header().Set("Location", "/SECRET")
			w.WriteHeader(code)
			fmt.Fprint(w, "SECRET")
		}))
		c := regionalClient{s.URL, "Authorization", "test", s.Client().Transport}
		ctx := context.Background()
		if code == 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, -time.Second)
			defer cancel()
		}
		_, e := c.fleet(ctx, "mws", "demo")
		s.Close()
		if e == nil || e.Error() != want {
			t.Fatal(code, e)
		}
	}
}

func TestNovaScope(t *testing.T) {
	const raw = `{"servers":[{"tenant_id":"demo","id":"12345678-1234-4321-8123-123456789012","status":"ERROR"}]}`
	r, e := NovaSnapshot("demo", []byte(raw))
	if e != nil || r.Failed != 1 {
		t.Fatal(r, e)
	}
	for _, bad := range []string{strings.Replace(raw, "demo", "other", 1), strings.Replace(raw, "{", `{"servers_links":[{"rel":"next","href":"SECRET"}],`, 1), strings.Replace(raw, "servers", "rows", 1)} {
		if _, e := NovaSnapshot("demo", []byte(bad)); e == nil {
			t.Error("accepted invalid export")
		}
	}
}
