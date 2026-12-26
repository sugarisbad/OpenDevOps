package taskapi

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistentStop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit")
	s := newBroker(t)
	if _, e := s.attach(path, false); e == nil {
		t.Fatal("missing")
	}
	j, e := s.attach(path, true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = newBroker(t).attach(path, false); e == nil {
		t.Fatal("lock")
	}
	call(t, s, operator, "submit", `["iac"]`, 200)
	call(t, s, operator, "revoke", "[]", 204)
	j.close()
	s = newBroker(t)
	j, e = s.attach(path, false)
	if e != nil {
		t.Fatal(e)
	}
	call(t, s, operator, "submit", `["iac"]`, 409)
	if !strings.Contains(call(t, s, viewer, "history", "[]", 200), "runner_revoked") {
		t.Fatal("history")
	}
	j.file.Close()
	call(t, s, operator, "submit", `["iac"]`, 503)
	call(t, s, viewer, "history", "[]", 503)
	j.close()
	b, e := os.ReadFile(path)
	if e != nil || strings.Contains(string(b), operator) || strings.Contains(string(b), digest(operator)) {
		t.Fatal("privacy")
	}
	b[len(b)-3] ^= 1
	if os.WriteFile(path, b, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, e = newBroker(t).attach(path, false); e == nil {
		t.Fatal("corruption")
	}
}
func TestLimitedAccounts(t *testing.T) {
	a, b := strings.Repeat("e", 64), strings.Repeat("f", 64)
	s, e := New("127.0.0.1:8787", false, io.MultiReader(accounts(), strings.NewReader("\ndemo advisor "+digest(a)+"\ndemo automation-iac "+digest(b))))
	if e != nil {
		t.Fatal(e)
	}
	call(t, s, a, "submit", `["iac"]`, 403)
	call(t, s, a, "submit", `["triage"]`, 200)
	call(t, s, b, "submit", `["iac"]`, 200)
	call(t, s, b, "submit", `["ansible"]`, 403)
	call(t, s, b, "revoke", "[]", 403)
	codes := make(chan int, 2)
	for range 2 {
		go func() {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, request(s, runner, "claim", `["iac"]`, nonce(s)))
			codes <- w.Code
		}()
	}
	x, y := <-codes, <-codes
	if !(x == 200 && y == 204 || y == 200 && x == 204) {
		t.Fatal(x, y)
	}
}
