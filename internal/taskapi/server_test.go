package taskapi

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var operator = strings.Repeat("a", 64)
var runner = strings.Repeat("b", 64)
var viewer = strings.Repeat("c", 64)
var other = strings.Repeat("d", 64)

func accounts() io.Reader {
	return strings.NewReader("demo operator " + digest(operator) + "\ndemo runner " + digest(runner) + "\ndemo viewer " + digest(viewer) + "\nsecond operator " + digest(other))
}
func newBroker(t *testing.T) *Server {
	t.Helper()
	s, e := New("127.0.0.1:8787", false, accounts())
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func nonce(s *Server) string { return fmt.Sprintf("%s.%d.%s", s.boot, s.now().Unix(), randomID()) }
func request(s *Server, key, op, body, n string) *http.Request {
	r := httptest.NewRequest("POST", "/v1/demo/"+op, strings.NewReader(body))
	r.Host = s.host
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+key)
	r.Header.Set("X-Request-ID", n)
	return r
}
func call(t *testing.T, s *Server, key, op, body string, code int) string {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, request(s, key, op, body, nonce(s)))
	if w.Code != code {
		t.Fatalf("%s got %d want %d", op, w.Code, code)
	}
	return w.Body.String()
}
func TestBoundaries(t *testing.T) {
	s := newBroker(t)
	for _, bad := range []string{"", "project operator invalid", "demo operator " + digest(operator) + "\nsecond runner " + digest(operator)} {
		if _, e := New(s.host, false, strings.NewReader(bad)); e == nil {
			t.Fatal("invalid config accepted")
		}
	}
	for _, addr := range []string{"0.0.0.0:0", "192.0.2.1:0", ":0"} {
		if Serve(t.Context(), addr, "", "", accounts(), io.Discard) == nil {
			t.Fatal("listener accepted")
		}
	}
	if _, err := RunOnce(t.Context(), "http://192.0.2.1:1", "demo", "iac", "", runner, strings.NewReader("")); err == nil {
		t.Fatal("remote plaintext")
	}
	call(t, s, "bad", "history", "[]", 401)
	call(t, s, other, "history", "[]", 403)
	call(t, s, viewer, "submit", `["iac"]`, 403)
	call(t, s, runner, "history", "[]", 403)
	call(t, s, operator, "claim", `["iac"]`, 403)
	call(t, s, operator, "submit", strings.Repeat("x", 1025), 413)
	for _, bad := range []string{`["shell"]`, `["iac","extra"]`, `{"action":"iac"}`, `null`, `[] []`} {
		call(t, s, operator, "submit", bad, 400)
	}
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.Host = "evil.test" },
		func(r *http.Request) { r.Header.Set("Origin", "https://evil.test") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		func(r *http.Request) { r.URL.RawQuery = "token=canary" },
	} {
		r := request(s, operator, "submit", `["iac"]`, nonce(s))
		change(r)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("cross-origin")
		}
	}
	n := nonce(s)
	for _, code := range []int{200, 409} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, request(s, operator, "submit", `["iac"]`, n))
		if w.Code != code {
			t.Fatal("replay", w.Code)
		}
	}
	for i := 0; i < 59; i++ {
		call(t, s, viewer, "history", "[]", 200)
	}
	call(t, s, viewer, "history", "[]", 429)
}

func TestLeaseLifecycle(t *testing.T) {
	for _, mode := range []string{"expire", "cancel", "revoke", "complete"} {
		s := newBroker(t)
		now := time.Now()
		s.now = func() time.Time { return now }
		call(t, s, operator, "submit", `["iac"]`, 200)
		var claim struct{ ID, Lease string }
		if json.Unmarshal([]byte(call(t, s, runner, "claim", `["iac"]`, 200)), &claim) != nil || claim.Lease == "" {
			t.Fatal("claim")
		}
		call(t, s, runner, "claim", `["iac"]`, 204)
		id := fmt.Sprintf(`["%s"]`, claim.ID)
		result := fmt.Sprintf(`["%s","%s","blocked","2"]`, claim.ID, claim.Lease)
		call(t, s, runner, "finish", strings.Replace(result, claim.Lease, "wrong", 1), 409)
		code := 409
		switch mode {
		case "expire":
			now = now.Add(31 * time.Second)
		case "cancel":
			call(t, s, operator, "cancel", id, 200)
		case "revoke":
			call(t, s, operator, "revoke", "[]", 204)
			code = 403
		case "complete":
			call(t, s, runner, "finish", result, 200)
		}
		call(t, s, runner, "finish", result, code)
		stream := call(t, s, viewer, "stream", id, 200)
		history := call(t, s, viewer, "history", "[]", 200)
		if strings.Contains(stream+history, claim.Lease) || strings.Contains(history, operator) || !strings.Contains(history, "leased") || !strings.Contains(stream, claim.ID) {
			t.Fatal("bad history")
		}
	}
	s := newBroker(t)
	call(t, s, operator, "submit", `["ansible"]`, 200)
	s.now = func() time.Time { return time.Now().Add(3 * time.Minute) }
	if !strings.Contains(call(t, s, viewer, "history", "[]", 200), "expired") {
		t.Fatal("queue expiry")
	}
}

func TestPrivateCAAndRunner(t *testing.T) {
	srv := httptest.NewUnstartedServer(nil)
	defer srv.Close()
	s, err := New(srv.Listener.Addr().String(), true, accounts())
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = s
	srv.StartTLS()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	cert := srv.Certificate()
	if _, err := x509.ParseCertificate(cert.Raw); err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0600) != nil {
		t.Fatal("ca")
	}
	for _, kind := range []string{"iac", "ansible"} {
		file := "../../examples/iac/risk.json"
		if kind == "ansible" {
			file = "../../examples/ansible/recap.json"
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		s.mu.Lock()
		status, _ := s.route(s.keys[digest(operator)], "submit", []string{kind}, nonce(s))
		s.mu.Unlock()
		if status != 200 {
			t.Fatal(status)
		}
		for _, want := range []string{"blocked", "idle"} {
			got, e := RunOnce(t.Context(), srv.URL, "demo", kind, ca, runner, bytes.NewReader(b))
			if e != nil || got != want {
				t.Fatal(got, e)
			}
		}
	}
	s.mu.Lock()
	_, history := s.route(s.keys[digest(viewer)], "history", nil, "")
	s.mu.Unlock()
	if bytes.Contains(history, []byte("CANARY")) || bytes.Contains(history, []byte(runner)) {
		t.Fatal("private data")
	}
}
func TestDisconnectedStream(t *testing.T) {
	s := newBroker(t)
	var task Task
	json.Unmarshal([]byte(call(t, s, operator, "submit", `["iac"]`, 200)), &task)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := request(s, viewer, "stream", fmt.Sprintf(`["%s"]`, task.ID), "").WithContext(ctx)
	s.ServeHTTP(httptest.NewRecorder(), req)
	if !strings.Contains(call(t, s, viewer, "history", "[]", 200), "queued") {
		t.Fatal("disconnect lost task")
	}
}

func TestLoopbackTriage(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "" || strings.Contains(string(b), runner) || !strings.Contains(string(b), "CI002") {
			t.Error("model scope")
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"CI002"}}]}`)
	}))
	defer model.Close()
	srv := httptest.NewUnstartedServer(nil)
	s, err := New(srv.Listener.Addr().String(), false, accounts())
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = s
	srv.Start()
	defer srv.Close()
	call(t, s, operator, "submit", `["triage"]`, 200)
	ids := `["CI002","ANS001"]`
	if _, e := RunConfigured(t.Context(), srv.URL, "demo", "triage", "", runner, strings.NewReader(ids), "https://example.org/v1", "demo"); e == nil {
		t.Fatal("nonlocal model accepted")
	}
	r, e := RunConfigured(t.Context(), srv.URL, "demo", "triage", "", runner, strings.NewReader(ids), model.URL+"/v1", "demo")
	if e != nil || r != "advisory" || !strings.Contains(call(t, s, viewer, "history", "[]", 200), "CI002") {
		t.Fatal(r, e)
	}
}
