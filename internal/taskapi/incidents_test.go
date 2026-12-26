package taskapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIncidentScope(t *testing.T) {
	t.Setenv("OPENDEVOPS_MEMORY_DIR", t.TempDir())
	t.Setenv("OPENDEVOPS_MEMORY_TENANT", "acme")
	t.Setenv("OPENDEVOPS_MEMORY_ENV", "lab")
	t.Setenv("OPENDEVOPS_MEMORY_KEY", strings.Repeat("ab", 32))
	s, e := New("127.0.0.1:8787", false, strings.NewReader("demo operator "+digest(operator)+" alice\ndemo viewer "+digest(viewer)+" bob\nsecond operator "+digest(other)+" alice"))
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{viewer, other} {
		call(t, s, key, "trace", "[]", 403)
		call(t, s, key, "incidents", "[]", 403)
	}
	call(t, s, operator, "trace", `["second"]`, 403)
	call(t, s, operator, "incidents", `["second"]`, 403)
	call(t, newBroker(t), operator, "incidents", "[]", 403)
	n := nonce(s)
	for _, want := range []int{200, 409} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, request(s, operator, "incidents", "[]", n))
		if w.Code != want || want == 200 && (!strings.Contains(w.Body.String(), `"advisory_only":true`) || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatal(w.Code)
		}
	}
	t.Setenv("OPENDEVOPS_MEMORY_KEY", "")
	call(t, s, operator, "incidents", "[]", 503)
}
