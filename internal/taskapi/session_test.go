package taskapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPanelExpiryAndRevocation(t *testing.T) {
	s := newBroker(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	origin := "http://" + s.host
	do := func(key, op, site, n string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := request(s, key, op, "[]", n)
		if site != "" {
			req.Header.Set("Origin", site)
		}
		s.ServeHTTP(w, req)
		if w.Code != code || w.Header().Get("Access-Control-Allow-Origin") != "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d", op, w.Code)
		}
		return w.Body.String()
	}
	open := func() string {
		n := nonce(s)
		raw := do(operator, "session", origin, n, 200)
		var v struct {
			Token   string
			Expires time.Time
		}
		if json.Unmarshal([]byte(raw), &v) != nil || !tokenPattern.MatchString(v.Token) || strings.Contains(raw, operator) || !v.Expires.Equal(now.Add(15*time.Minute)) {
			t.Fatal("invalid ticket")
		}
		do(operator, "session", origin, n, 409)
		return v.Token
	}
	do(operator, "session", "", nonce(s), 403)
	do(other, "session", origin, nonce(s), 403)
	do(runner, "session", origin, nonce(s), 403)
	key := open()
	do(key, "session", origin, nonce(s), 403)
	do(key, "revoke", origin, nonce(s), 403)
	do(key, "lab-propose", origin, nonce(s), 403)
	do(key, "history", "", nonce(s), 403)
	do(key, "history", "https://other.invalid", nonce(s), 403)
	do(key, "history", origin, nonce(s), 200)
	do(key, "logout", origin, nonce(s), 200)
	do(key, "history", origin, nonce(s), 403)
	key = open()
	now = now.Add(15 * time.Minute)
	do(key, "history", origin, nonce(s), 403)
	a, b := open(), open()
	do(operator, "revoke-sessions", origin, nonce(s), 200)
	for _, id := range []string{a, b} {
		do(id, "history", origin, nonce(s), 403)
	}
	do(operator, "history", "", nonce(s), 200)
}
