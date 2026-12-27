package taskapi

import (
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectoryRejectsSharedCookieHostAndRedirects(t *testing.T) {
	for _, origin := range []string{"https://127.0.0.1:99", "http://127.0.0.2:8443", "https://127.0.0.2:99/path", "https://127.0.0.2:443?key", "https://example.org:443", "https://[::ffff:127.0.0.1]:443", "https://admin@127.0.0.2:443"} {
		p := passwords{Tenant: "local", Peers: map[string]string{"local/second/staging": origin}}
		if p.directory("127.0.0.1:8443") {
			t.Fatal("unsafe peer", origin)
		}
	}
}

func isolatedPeer(t *testing.T, first *passwords, c *http.Cookie) {
	dsn := os.Getenv("OD_TEST_PEER")
	if !strings.HasSuffix(dsn, "@localhost:55432/peerdb?sslmode=verify-full") {
		t.Fatal("peer configuration")
	}
	other, err := sql.Open("postgres", strings.Replace(first.Database, "/identity?", "/peerdb?", 1))
	if err != nil || other.PingContext(t.Context()) == nil {
		t.Fatal("cross-database login")
	}
	other.Close()
	s := newBroker(t)
	delete(s.projects, "demo")
	s.tls = true
	ts := httptest.NewUnstartedServer(s)
	ts.Listener.Close()
	ts.Listener, err = net.Listen("tcp4", "127.0.0.2:0")
	if err != nil {
		t.Fatal("loopback peer")
	}
	s.host = ts.Listener.Addr().String()
	data, _ := json.Marshal(passwords{Database: dsn, Tenant: "local", Project: "second", Environment: "staging", SMTP: first.SMTP, From: first.From, User: "test", Password: randomID()})
	file := filepath.Join(t.TempDir(), "peer")
	if os.WriteFile(file, data, 0600) != nil || s.enablePasswords(file) != nil {
		t.Fatal("peer startup")
	}
	p := s.passwords
	t.Cleanup(func() { p.db.Close() })
	pass := randomID() + randomID()
	var token string
	p.send = func(_ string, link string) error { _, token, _ = strings.Cut(link, "#confirm="); return nil }
	p.issue(t.Context(), "admin@example.invalid", "register", "https://"+s.host)
	if !p.confirm(t.Context(), token, pass) {
		t.Fatal("peer enrollment")
	}
	src, e := exec.Command("python3", "../../scripts/bootstrap_platform.py", "activate", "peerdb", "local", "second", "staging", "odpeer", "peerkeeper", "peerworker", "admin@example.invalid").Output()
	if e != nil {
		t.Fatal("bootstrap")
	}
	for i := range 2 {
		cmd := exec.Command("sudo", "-u", "postgres", "psql", "-X", "-p", "55432", "-d", "peerdb")
		cmd.Stdin = strings.NewReader(string(src))
		if (cmd.Run() == nil) != (i == 0) {
			t.Fatal("admin bootstrap replay")
		}
	}
	p.send = p.deliver
	req := httptest.NewRequest("POST", "/v1/second/history", strings.NewReader("[]"))
	req.Host = s.host
	req.TLS = &tls.ConnectionState{}
	req.Header.Set("Origin", "https://"+s.host)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", nonce(s))
	req.AddCookie(c)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("peer accepted primary cookie")
	}
	ts.StartTLS()
	t.Cleanup(ts.Close)
	first.Peers = map[string]string{"local/second/staging": ts.URL}
	if !first.directory("127.0.0.1:8787") {
		t.Fatal("invalid peer directory")
	}
	t.Log("PASS isolated peer database, one-time bootstrap and foreign cookie refusal")
}
