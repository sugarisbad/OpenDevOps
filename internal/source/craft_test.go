package source

import (
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCraftAndEnterpriseTLS(t *testing.T) {
	sha := strings.Repeat("a", 40)
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Error("bad request")
		}
		switch r.URL.Path {
		case "/repos/demo/app/cicd/runs/run-1":
			if r.Header.Get("PRIVATE-TOKEN") != "" {
				t.Error("token leak")
			}
			fmt.Fprint(w, `{"id":"1","slug":"run-1","status":"success","error_messages":["CANARY"]}`)
		case "/repos/demo/app/cicd/runs/run-2":
			http.Redirect(w, r, "/wrong", 302)
		case "/api/v4/projects/42/pipelines":
			if r.Header.Get("PRIVATE-TOKEN") != "canary" || r.URL.Query().Get("sha") != sha || r.URL.Query().Get("sort") != "desc" {
				t.Error("invalid scope")
			}
			fmt.Fprintf(w, `[{"id":2,"sha":"%s","status":"success"},{"id":1,"sha":"%s","status":"failed"}]`, strings.Repeat("b", 40), sha)
		default:
			t.Error("unexpected URL")
		}
	}))
	defer srv.Close()
	tr := srv.Client().Transport
	for slug, state := range map[string]string{"run-1": "success", "run-2": "unavailable", "../bad": "invalid_scope"} {
		v := craftRun(t.Context(), srv.URL, "demo", "app", slug, func(string) bool { return true }, tr)
		if v.State != state || v.CommitVerified {
			t.Fatal(v)
		}
	}
	c := regionalClient{srv.URL, "PRIVATE-TOKEN", "canary", tr}
	var e analysis.RegionalEvidence
	c.pipelines(t.Context(), RegionalScope{Project: "42", SHA: sha}, &e)
	if calls != 3 || e.InspectPipeline(sha).State != "failed" {
		t.Fatal("wrong commit or redirect")
	}
}
