package taskapi

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOIDCTeam(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OPENDEVOPS_OIDC_SECRET", "synthetic-credential")
	policy := filepath.Join(dir, "policy")
	config := "org-demo operator " + digest(operator) + " alice\norg-demo approver " + digest(other) + " bob\norg-demo runner " + digest(runner) + " ci\norg-demo admin " + digest(viewer) + " admin"
	s, err := New("127.0.0.1:8787", true, strings.NewReader(config))
	if err != nil {
		t.Fatal(err)
	}
	j, e := s.attach(filepath.Join(dir, "audit"), true)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if j != nil {
			j.close()
		}
	}()
	var mu sync.Mutex
	var issuer, subject, challenge, n, mode, revoked string
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(v any) string { raw, _ := json.Marshal(v); return rawURL.EncodeToString(raw) }
	idp := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		out := json.NewEncoder(w)
		now := time.Now().Unix()
		if r.URL.Path != "/jwks" {
			u, p, ok := r.BasicAuth()
			if !ok || u != "demo" || p != "synthetic-credential" {
				t.Error("client auth")
				w.WriteHeader(403)
				return
			}
		}
		switch r.URL.Path {
		case "/jwks":
			out.Encode(object{"keys": []object{{"kid": "test", "kty": "RSA", "use": "sig", "alg": "RS256", "e": "AQAB", "n": rawURL.EncodeToString(key.N.Bytes())}}})
		case "/token":
			sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if r.FormValue("code") != "once" || challenge != rawURL.EncodeToString(sum[:]) || r.FormValue("grant_type") != "authorization_code" {
				t.Error("PKCE")
				w.WriteHeader(403)
				return
			}
			claims := object{"iss": issuer, "aud": "demo", "nonce": n, "iat": now, "exp": now + 300, "sub": subject}
			switch mode {
			case "nonce", "iss", "aud":
				claims[mode] = "other"
			case "expired":
				claims["exp"] = now - 1
			}
			payload := encode(object{"alg": "RS256", "kid": "test"}) + "." + encode(claims)
			h := sha256.Sum256([]byte(payload))
			sig, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
			if e != nil {
				t.Error(e)
			}
			if mode == "forged" {
				sig[0] ^= 1
			}
			out.Encode(object{"token_type": "Bearer", "access_token": subject, "id_token": payload + "." + rawURL.EncodeToString(sig)})
		case "/introspect":
			sub := r.FormValue("token")
			out.Encode(object{"active": sub != revoked, "sub": sub, "iss": issuer, "client_id": "demo", "exp": now + 300})
		default:
			w.WriteHeader(404)
		}
	}))
	defer idp.Close()
	mu.Lock()
	issuer = idp.URL
	mu.Unlock()
	members := []member{{"A", "alice", "operator"}, {"B", "bob", "approver"}, {"C", "admin", "admin"}}
	write := func(list []member) {
		raw, _ := json.Marshal(object{"issuer": idp.URL, "client": "demo", "tenant": "org", "project": "org-demo", "members": list})
		if os.WriteFile(policy, raw, 0600) != nil {
			t.Fatal("policy")
		}
	}
	write(append(members, member{"A", "bob", "approver"}))
	if s.enableSSO(policy) == nil {
		t.Fatal("conflict")
	}
	write(members)
	if err := s.enableSSO(policy); err != nil {
		t.Fatal(err)
	}
	s.sso.client = idp.Client()
	get := func(path string, cookie *http.Cookie, code int) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://"+s.host+path, nil)
		r.URL.Scheme = ""
		r.URL.Host = ""
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("GET %s %d expected %d", r.URL.Path, w.Code, code)
		}
		return w
	}
	login := func(sub, variant string) *http.Cookie {
		w := get("/oidc/start", nil, 303)
		u, _ := url.Parse(w.Header().Get("Location"))
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" {
			t.Fatal("challenge")
		}
		mu.Lock()
		subject = sub
		mode = variant
		challenge = q.Get("code_challenge")
		n = q.Get("nonce")
		mu.Unlock()
		path := "/oidc/callback?code=once&state=" + q.Get("state")
		flow := w.Result().Cookies()[0]
		get(path, nil, 403)
		get(path+"x", flow, 403)
		if variant != "" {
			get(path, flow, 403)
			return nil
		}
		res := get(path, flow, 303)
		get(path, flow, 403)
		cookie := res.Result().Cookies()[1]
		if !cookie.HttpOnly || !cookie.Secure || res.Header().Get("Location") != "/" {
			t.Fatal("unsafe cookie")
		}
		return cookie
	}
	for _, bad := range []string{"forged", "iss", "aud", "nonce", "expired"} {
		login("A", bad)
	}
	login("unknown", "unmapped")
	alice := login("A", "")
	rotated, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	mu.Lock()
	key = rotated
	mu.Unlock()
	bob := login("B", "")
	admin := login("C", "")
	post := func(c *http.Cookie, op string, args []string, status int) Task {
		b, _ := json.Marshal(args)
		r := request(s, runner, op, string(b), nonce(s))
		r.URL.Path = "/v1/org-demo/" + op
		r.TLS = &tls.ConnectionState{}
		if c != nil {
			r.Header.Del("Authorization")
			r.AddCookie(c)
			r.Header.Set("Origin", "https://"+s.host)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d want %d", op, w.Code, status)
		}
		var task Task
		json.Unmarshal(w.Body.Bytes(), &task)
		return task
	}
	for _, cross := range []struct{ path, origin string }{
		{"/v1/other-demo/history", "https://" + s.host}, {"/v1/org-demo/history", "https://blocked.invalid"}, {"/v1/org-demo/history", ""},
	} {
		r := request(s, operator, "history", "[]", nonce(s))
		r.TLS = &tls.ConnectionState{}
		r.URL.Path = cross.path
		r.Header.Del("Authorization")
		r.AddCookie(alice)
		r.Header.Set("Origin", cross.origin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code == 200 {
			t.Fatal("cross-project or origin accepted")
		}
	}
	okArgs := []string{"iac", digest("known")}
	approved := post(alice, "submit", okArgs, 200)
	post(bob, "approve", []string{approved.ID, approved.Action, approved.Input, approved.Actor}, 200)
	post(nil, "claim", []string{"iac", digest("changed")}, 204)
	post(nil, "claim", okArgs, 200)
	post(nil, "claim", okArgs, 204)
	args := []string{"iac", digest("plan")}
	post(admin, "submit", args, 403)
	post(bob, "submit", args, 403)
	task := post(alice, "submit", args, 200)
	approval := []string{task.ID, task.Action, task.Input, task.Actor}
	post(alice, "approve", approval, 403)
	post(bob, "approve", approval, 200)
	mu.Lock()
	revoked = "B"
	mu.Unlock()
	post(nil, "claim", args, 409)
	post(bob, "history", []string{}, 403)
	post(admin, "end-all", []string{}, 200)
	post(alice, "history", []string{}, 403)
	fresh := login("A", "")
	post(fresh, "history", []string{}, 200)
	write(members[:2])
	post(fresh, "history", []string{}, 403)
	write(members)
	post(fresh, "history", []string{}, 403)
	newer, e := New(s.host, true, strings.NewReader(config))
	if e != nil {
		t.Fatal(e)
	}
	oldSession := login("A", "")
	j.close()
	j = nil
	s = newer
	j, e = s.attach(filepath.Join(dir, "audit"), false)
	if e != nil {
		t.Fatal(e)
	}
	if s.enableSSO(policy) != nil {
		t.Fatal("restart")
	}
	s.sso.client = idp.Client()
	post(oldSession, "history", []string{}, 403)
	if len(s.projects["org-demo"].tasks) != 0 {
		t.Fatal("restored live task")
	}
	post(alice, "history", []string{}, 403)
}
