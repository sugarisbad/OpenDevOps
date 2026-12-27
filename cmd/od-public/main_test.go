package main

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkspace(t *testing.T) {
	dsn := os.Getenv("OD_TEMP_TEST")
	if dsn != "host=127.0.0.1 port=56481 dbname=postgres sslmode=disable user=labowner" {
		t.Skip("requires disposable local postgres")
	}
	owner, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	db, err := sql.Open("postgres", dsn+" options='-c role=od_web'")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10) // Match the deployed connection pool.
	if !warmWindows(db) {
		t.Fatal("pool startup")
	}
	links := make(chan string, 5)
	s := &service{db, "", func(_, l string) { links <- strings.Split(l, "#")[1] }, make(chan struct{}, 2)}
	server := httptest.NewTLSServer(s)
	defer server.Close()
	s.origin = server.URL
	var project string
	post := func(session, op, email, token, origin string, status int) (string, string) {
		t.Helper()
		kind := ""
		raw := "CrashLoopBackOff sensitive-canary"
		if op == "issue" || op == "submit" {
			kind = "memory"
			raw = "MemTotal: 1024 kB\nMemAvailable: 240 kB"
		}
		data, _ := json.Marshal(map[string]string{"kind": kind, "project": project, "name": "billing", "op": op, "email": email, "password": "test-only-long-password", "token": token, "snapshot": raw})
		req, _ := http.NewRequest("POST", server.URL+"/console/api", strings.NewReader(string(data)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Console", "1")
		req.Header.Set("Origin", origin)
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "__Host-od", Value: session})
		}
		r, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != status || strings.Contains(string(b), "sensitive-canary") {
			t.Fatalf("%s: got %d expected %d or raw log returned", op, r.StatusCode, status)
		}
		for _, c := range r.Cookies() {
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
				t.Fatal("cookie")
			}
			session = c.Value
		}
		return session, string(b)
	}
	origin := server.URL
	link := func() string {
		select {
		case l := <-links:
			return l
		case <-time.After(time.Second):
			t.Fatal("no link")
		}
		return ""
	}
	signup := func(e string) string {
		post("", "register", e, "", origin, 200)
		l := link()
		post("", "login", e, "", origin, 401)
		post("", "confirm", "", l, origin, 200)
		post("", "confirm", "", l, origin, 401)
		c, _ := post("", "login", e, "", origin, 200)
		if c == "" {
			t.Fatal("session missing")
		}
		return c
	}
	a := signup("a@example.invalid")
	b := signup("b@example.invalid")
	_, list := post(a, "create", "", "", origin, 200)
	var items []struct{ ID string }
	if json.Unmarshal([]byte(list), &items) != nil || len(items) != 1 {
		t.Fatal("project")
	}
	project = items[0].ID
	testDevice(t, server, a, b, project, owner)
	post(b, "issue", "", "", origin, 403)
	issue := func() string {
		_, v := post(a, "issue", "", "", origin, 200)
		var k struct{ Ticket string }
		if json.Unmarshal([]byte(v), &k) != nil || len(k.Ticket) != 64 {
			t.Fatal("issue")
		}
		return k.Ticket
	}
	k := issue()
	post(b, "revoke", "", "", origin, 403)
	post(a, "revoke", "", "", origin, 200)
	project = ""
	post("", "submit", "", k, origin, 403)
	project = items[0].ID
	k = issue()
	project = ""
	post("", "submit", "", k, origin, 200)
	post("", "submit", "", k, origin, 403)
	project = items[0].ID
	_, v := post(a, "history", "", "", origin, 200)
	if !strings.Contains(v, "runner_export") || strings.Contains(v, k) {
		t.Fatal("ticket scope")
	}
	k = issue()
	if _, e := owner.Exec("UPDATE od_tickets SET expires=now() WHERE state='issued'"); e != nil {
		t.Fatal(e)
	}
	project = ""
	post("", "submit", "", k, origin, 403)
	project = items[0].ID
	post(a, "diagnose", "", "", origin, 200)
	post(b, "history", "", "", origin, 403)
	post(b, "clear", "", "", origin, 403)
	post(b, "diagnose", "", "", origin, 403)
	project = ""
	_, personal := post(a, "history", "", "", origin, 200)
	if personal != "[]" {
		t.Fatal("project crossover")
	}
	post(a, "diagnose", "", "", "https://other.invalid", 403)
	post(a, "diagnose", "", "", origin, 200)
	_, r := post(b, "history", "a@example.invalid", "", origin, 200)
	if r != "[]" {
		t.Fatal("IDOR")
	}
	post(b, "clear", "", "", origin, 200)
	_, r = post(a, "history", "", "", origin, 200)
	if r == "[]" {
		t.Fatal("cross delete")
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM reports").Scan(&count); err != nil || count != 0 {
		t.Fatal("RLS", err)
	}
	post(b, "logout", "", "", origin, 200)
	post(b, "history", "", "", origin, 401)
	reset := func() string {
		if _, err := owner.Exec("DELETE FROM throttle"); err != nil {
			t.Fatal(err)
		}
		post("", "reset", "a@example.invalid", "", origin, 200)
		return link()
	}
	l := reset()
	if _, err = owner.Exec("UPDATE challenges SET expires=now()"); err != nil {
		t.Fatal(err)
	}
	post("", "confirm", "", l, origin, 401)
	l = reset()
	post("", "confirm", "", l, origin, 200)
	post(a, "history", "", "", origin, 401)
	post("", "confirm", "", l, origin, 401)
	if os.Getenv("OD_TEST_CHROME") == "1" {
		if _, err := owner.Exec("DELETE FROM throttle"); err != nil {
			t.Fatal(err)
		}
		mail := filepath.Join(t.TempDir(), "mail")
		web := &service{db, "", func(_, l string) {
			if err := os.WriteFile(mail, []byte(l), 0600); err != nil {
				t.Error(err)
			}
		}, make(chan struct{}, 2)}
		// Simulate independent clients instead of billing both browsers and
		// the polling device to a single loopback address. Only in this fixture.
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasPrefix(r.Header.Get("Accept-Language"), "ru"):
				r.RemoteAddr = "192.0.2.15:8080"
			case strings.HasPrefix(r.Header.Get("Accept-Language"), "en"):
				r.RemoteAddr = "192.0.2.16:8080"
			}
			web.ServeHTTP(w, r)
		}))
		defer srv.Close()
		web.origin = srv.URL
		stop := make(chan struct{})
		defer close(stop)
		go fixtureCollector(srv, mail, stop)
		cmd := exec.Command("python", "browser_test.py", srv.URL, mail)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	}
}
func TestProxy(t *testing.T) {
	h := fromProxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		peer, ip string
		status   int
	}{{"127.0.0.1:1000", "", 403}, {"127.0.0.1:1000", "192.0.2.1, 192.0.2.2", 403}, {"192.0.2.1:1000", "192.0.2.2", 403}, {"127.0.0.1:1000", "192.0.2.1", 204}} {
		r := httptest.NewRequest("GET", "https://app.opsmith.ru/console/", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-OD-IP", tc.ip)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(w.Code)
		}
	}
}
