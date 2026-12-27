package taskapi

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIdentityPG(t *testing.T) {
	db := os.Getenv("OD_TEST_DB")
	if db == "" {
		t.Skip("requires disposable test_identity.sh cluster")
	}
	if os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" || !strings.HasSuffix(db, "@localhost:55432/identity?sslmode=verify-full") {
		t.Fatal("lab only")
	}
	admin := func(q string) string {
		c := exec.Command("sudo", "-u", "postgres", "psql", "-p", "55432", "-At", "-v", "ON_ERROR_STOP=1", "-d", "identity", "-c", q)
		out, e := c.Output()
		if e != nil {
			t.Fatal("admin fixture")
		}
		return strings.TrimSpace(string(out))
	}
	cert := httptest.NewTLSServer(http.NotFoundHandler())
	defer cert.Close()
	l, e := tls.Listen("tcp", "127.0.0.1:0", cert.TLS)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	links := make(chan string, 4)
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			c.SetDeadline(time.Now().Add(6 * time.Second))
			fmt.Fprint(c, "220 localhost ESMTP\r\n")
			scan := bufio.NewScanner(c)
			for scan.Scan() {
				line := scan.Text()
				switch {
				case strings.HasPrefix(line, "EHLO"):
					fmt.Fprint(c, "250-localhost\r\n250 AUTH PLAIN\r\n")
				case strings.HasPrefix(line, "AUTH "):
					fmt.Fprint(c, "235 accepted\r\n")
				case line == "DATA":
					fmt.Fprint(c, "354 send\r\n")
					var link string
					for scan.Scan() && scan.Text() != "." {
						if strings.HasPrefix(scan.Text(), "https://") {
							link = scan.Text()
						}
					}
					fmt.Fprint(c, "250 accepted\r\n")
					links <- link
				default:
					fmt.Fprint(c, "250 ok\r\n")
				}
			}
			c.Close()
		}
	}()
	s := newBroker(t)
	delete(s.projects, "second")
	s.tls = true
	path := filepath.Join(t.TempDir(), "config")
	configure := func(tenant string) error {
		data, _ := json.Marshal(passwords{Database: db, Tenant: tenant, Project: "demo", SMTP: l.Addr().String(), User: "test", Password: randomID(), From: "sender@example.invalid", Registration: true})
		if os.WriteFile(path, data, 0600) != nil {
			t.Fatal("fixture")
		}
		return s.enablePasswords(path)
	}
	if configure("wrong") == nil || configure("local") != nil {
		t.Fatal("scope or TLS configuration")
	}
	p := s.passwords
	defer p.db.Close()
	p.roots = x509.NewCertPool()
	p.roots.AddCert(cert.Certificate())
	if _, e = p.db.Exec("UPDATE od.users SET allowed=true"); e == nil {
		t.Fatal("excess grants")
	}
	origin := "https://" + s.host
	send := func(op, pass, token string, want int) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]string{"action": op, "email": "a@example.invalid", "password": pass, "token": token})
		r := httptest.NewRequest("POST", "/account", strings.NewReader(string(b)))
		r.Host = s.host
		r.TLS = &tls.ConnectionState{}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-OD-Intent", "account")
		if want != 418 {
			r.Header.Set("Origin", origin)
		} else {
			want = 403
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || w.Body.Len() != 0 {
			t.Fatalf("%s got %d want %d", op, w.Code, want)
		}
		return w
	}
	token := func() string {
		select {
		case link := <-links:
			v, ok := strings.CutPrefix(link, origin+"/#confirm=")
			if !ok || len(v) != 64 {
				t.Fatal("link")
			}
			return v
		case <-time.After(8 * time.Second):
			t.Fatal("SMTP timeout")
			return ""
		}
	}
	pass := randomID() + randomID()
	send("register", "", "", 418)
	send("register", "", "", 202)
	first := token()
	send("login", pass, "", 403)
	send("confirm", "short", first, 400)
	send("confirm", pass, first, 204)
	send("confirm", pass, first, 400)
	send("login", pass, "", 403)
	admin("UPDATE od.users SET allowed=true")
	login := send("login", pass, "", 204)
	c := login.Result().Cookies()[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie")
	}
	history := func(project string, want int) {
		r := httptest.NewRequest("POST", "/v1/"+project+"/history", strings.NewReader("[]"))
		r.TLS = &tls.ConnectionState{}
		r.Host = s.host
		r.AddCookie(c)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Request-ID", nonce(s))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("history %d want %d", w.Code, want)
		}
	}
	history("demo", 200)
	history("other", 403)
	send("reset", "", "", 202)
	second := token()
	send("reset", "", "", 202)
	for len(p.slots) > 0 {
		time.Sleep(time.Millisecond)
	}
	if len(links) != 0 {
		t.Fatal("cooldown")
	}
	admin("UPDATE od.links SET issued=now()-interval '16 minutes'")
	send("confirm", pass, second, 400)
	send("reset", "", "", 202)
	next := randomID() + randomID()
	send("confirm", next, token(), 204)
	history("demo", 403)
	send("login", pass, "", 403)
	send("login", next, "", 204)
	admin("UPDATE od.users SET allowed=false")
	send("login", next, "", 403)
	send("login", next, "", 429)
}
