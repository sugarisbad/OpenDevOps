package taskapi

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

type member struct{ Subject, Principal, Role string }
type federation struct {
	Issuer, Client, Tenant, Project string
	Members                         []member
	path, config, secret            string
	client                          *http.Client
	grants                          map[string]grant
	flows                           map[string]loginFlow
}
type grant struct{ subject, access string }
type loginFlow struct {
	nonce, verifier, browser string
	until                    time.Time
}

func (s *Server) enableSSO(path string) error {
	if !s.tls || !filepath.IsAbs(path) || len(s.projects) != 1 {
		return invalid
	}
	f := &federation{path: path, secret: os.Getenv("OPENDEVOPS_OIDC_SECRET"), flows: map[string]loginFlow{}, grants: map[string]grant{}}
	raw := boundedFile(filepath.Dir(path), filepath.Base(path))
	if !sreDecode(raw, f) || len(f.secret) < 16 || !projectName.MatchString(f.Client) || !projectName.MatchString(f.Tenant) || !strings.HasPrefix(f.Project, f.Tenant+"-") {
		return invalid
	}
	u, e := url.Parse(f.Issuer)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || f.Issuer != "https://"+u.Host {
		return invalid
	}
	p := s.projects[f.Project]
	if p == nil || p.j == nil || !p.review || p.names["operator"] == "" || p.names["approver"] == "" || p.names["runner"] == "" || p.names["admin"] == "" {
		return invalid
	}
	roles, subjects := map[string]bool{}, map[string]bool{}
	for _, m := range f.Members {
		if m.Subject == "" || len(m.Subject) > 255 || subjects[m.Subject] || roles[m.Role] || m.Principal == "" || p.names[m.Role] != m.Principal {
			return invalid
		}
		switch m.Role {
		case "viewer", "operator", "approver", "admin":
		default:
			return invalid
		}
		roles[m.Role] = true
		subjects[m.Subject] = true
	}
	if !roles["admin"] || !roles["operator"] || !roles["approver"] {
		return invalid
	}
	f.config = digest(string(raw))
	f.client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 1500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	s.sso = f
	return nil
}
func (f *federation) unchanged() bool {
	return digest(string(boundedFile(filepath.Dir(f.path), filepath.Base(f.path)))) == f.config
}
func (f *federation) exchange(ctx context.Context, path string, form url.Values, out any) bool {
	method := "GET"
	if form != nil {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, f.Issuer+path, strings.NewReader(form.Encode()))
	if e != nil {
		return false
	}
	if form != nil {
		req.SetBasicAuth(f.Client, f.secret)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, e := f.client.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 65537))
	return e == nil && res.StatusCode == 200 && len(b) <= 65536 && analysis.UniqueJSON(b) && json.Unmarshal(b, out) == nil
}

var rawURL = base64.RawURLEncoding

func decodePart(part string, v any) bool {
	b, e := rawURL.DecodeString(part)
	return e == nil && analysis.UniqueJSON(b) && json.Unmarshal(b, v) == nil
}
func (f *federation) identity(ctx context.Context, id, nonce string, now time.Time) (string, time.Time) {
	fail := time.Time{}
	parts := strings.Split(id, ".")
	var h struct {
		Alg, Kid string
		Crit     json.RawMessage
	}
	var c struct {
		Iss, Sub, Aud, Azp, Nonce string
		Exp, Iat, Nbf             int64
	}
	if len(parts) != 3 || !decodePart(parts[0], &h) || h.Alg != "RS256" || h.Kid == "" || h.Crit != nil || !decodePart(parts[1], &c) || c.Iss != f.Issuer || c.Sub == "" || c.Aud != f.Client || c.Azp != "" && c.Azp != f.Client || c.Nonce != nonce || c.Exp <= now.Unix() || c.Nbf > now.Unix() || c.Iat > now.Unix() || now.Unix()-c.Iat > 120 {
		return "", fail
	}
	var keyset struct {
		Keys []struct{ Kid, Kty, Use, Alg, N, E string }
	}
	if !f.exchange(ctx, "/jwks", nil, &keyset) || len(keyset.Keys) > 16 {
		return "", fail
	}
	sig, e := rawURL.DecodeString(parts[2])
	if e != nil {
		return "", fail
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	matched := false
	for _, k := range keyset.Keys {
		if k.Kid != h.Kid {
			continue
		}
		n, e := rawURL.DecodeString(k.N)
		if matched || e != nil || k.Kty != "RSA" || k.Use != "sig" || k.Alg != "RS256" || k.E != "AQAB" || len(n) < 256 || len(n) > 512 || n[0] < 128 {
			return "", fail
		}
		if rsa.VerifyPKCS1v15(&rsa.PublicKey{N: new(big.Int).SetBytes(n), E: 65537}, crypto.SHA256, sum[:], sig) != nil {
			return "", fail
		}
		matched = true
	}
	if !matched {
		return "", fail
	}
	return c.Sub, time.Unix(c.Exp, 0)
}
func (f *federation) active(ctx context.Context, g grant, now time.Time) bool {
	var v struct {
		Active   bool
		Sub, Iss string
		Client   string `json:"client_id"`
		Exp      int64
	}
	return g.access != "" && f.unchanged() && f.exchange(ctx, "/introspect", url.Values{"token": {g.access}}, &v) && v.Active && v.Sub == g.subject && v.Iss == f.Issuer && v.Client == f.Client && v.Exp > now.Unix() && v.Exp > time.Now().Unix() && f.unchanged()
}
func (s *Server) validMember(hash string, a *account) bool {
	if a != nil && a.email != "" {
		return s.passwords != nil && s.activeSession(hash, a) && s.passwords.valid(a) && s.activeSession(hash, a)
	}
	if s.sso == nil {
		return true
	}
	if a == nil {
		return false
	}
	if a.role == "runner" {
		return s.sso.unchanged()
	}
	if !s.activeSession(hash, a) {
		delete(s.sso.grants, hash)
		delete(s.sessions, hash)
		return false
	}
	if !s.sso.active(context.Background(), s.sso.grants[hash], s.now()) || !s.activeSession(hash, a) {
		delete(s.sessions, hash)
		delete(s.sso.grants, hash)
		return false
	}
	return true
}
func (s *Server) authorizeLease(t *Task) bool {
	if s.passwords != nil {
		for i, h := range t.authorizers {
			a := s.sessions[h].owner
			if a == nil || a.email == "" || a.p != s.projects[s.passwords.Project] || a.role != []string{"operator", "approver"}[i] || !s.validMember(h, a) {
				return false
			}
		}
		return true
	}
	if s.sso == nil {
		return true
	}
	for i, h := range t.authorizers {
		a := s.sessions[h].owner
		if a == nil || a.role != []string{"operator", "approver"}[i] || a.p != s.projects[s.sso.Project] || !s.validMember(h, a) {
			return false
		}
	}
	for _, hash := range t.authorizers {
		if !s.activeSession(hash, s.sessions[hash].owner) {
			return false
		}
	}
	return s.now().Before(t.Deadline) && s.sso.unchanged()
}

func (s *Server) oidc(w http.ResponseWriter, r *http.Request) {
	f := s.sso
	deny := func() { w.WriteHeader(403) }
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.WriteHeader(429)
		return
	}
	if f == nil || r.Host != s.host || r.TLS == nil || r.Method != "GET" || r.URL.RawPath != "" || r.URL.IsAbs() || !f.unchanged() {
		deny()
		return
	}
	callback := "https://" + s.host + "/oidc/callback"
	now := s.now()
	cookie := func(name, value string, age int) {
		http.SetCookie(w, &http.Cookie{Name: "__Host-" + name, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
	}
	if r.URL.Path == "/oidc/start" && r.URL.RawQuery == "" {
		if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			deny()
			return
		}
		state, browser := randomID(), randomID()
		flow := loginFlow{randomID(), randomID() + randomID(), digest(browser), now.Add(2 * time.Minute)}
		s.mu.Lock()
		for id, v := range f.flows {
			if !now.Before(v.until) {
				delete(f.flows, id)
			}
		}
		if len(f.flows) >= 32 {
			s.mu.Unlock()
			deny()
			return
		}
		f.flows[state] = flow
		s.mu.Unlock()
		cookie("od-flow", browser, 120)
		challenge := sha256.Sum256([]byte(flow.verifier))
		q := url.Values{"client_id": {f.Client}, "redirect_uri": {callback}, "response_type": {"code"}, "scope": {"openid"}, "state": {state}, "nonce": {flow.nonce}, "code_challenge_method": {"S256"}, "code_challenge": {rawURL.EncodeToString(challenge[:])}}
		w.Header().Set("Location", f.Issuer+"/authorize?"+q.Encode())
		w.WriteHeader(303)
		return
	}
	if r.URL.Path != "/oidc/callback" {
		deny()
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q) != 2 || len(q["code"]) != 1 || len(q["state"]) != 1 || q.Get("code") == "" || len(q.Get("code")) > 2048 {
		deny()
		return
	}
	b, e := r.Cookie("__Host-od-flow")
	if e != nil {
		deny()
		return
	}
	s.mu.Lock()
	flow, ok := f.flows[q.Get("state")]
	if !ok || digest(b.Value) != flow.browser || !now.Before(flow.until) {
		s.mu.Unlock()
		deny()
		return
	}
	delete(f.flows, q.Get("state"))
	s.mu.Unlock()
	cookie("od-flow", "", -1)
	var tokens struct {
		ID     string `json:"id_token"`
		Access string `json:"access_token"`
		Type   string `json:"token_type"`
	}
	form := url.Values{"code": {q.Get("code")}, "redirect_uri": {callback}, "code_verifier": {flow.verifier}, "grant_type": {"authorization_code"}}
	if !f.exchange(r.Context(), "/token", form, &tokens) || !strings.EqualFold(tokens.Type, "Bearer") {
		deny()
		return
	}
	sub, expires := f.identity(r.Context(), tokens.ID, flow.nonce, s.now())
	g := grant{sub, tokens.Access}
	if sub == "" || !f.active(r.Context(), g, s.now()) {
		deny()
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions == nil {
		s.sessions = map[string]panelSession{}
	}
	for id, v := range s.sessions {
		if !s.now().Before(v.expires) {
			delete(f.grants, id)
			delete(s.sessions, id)
		}
	}
	if expires.After(now.Add(15 * time.Minute)) {
		expires = now.Add(15 * time.Minute)
	}
	if !s.now().Before(flow.until) || len(s.sessions) >= 32 || !s.now().Before(expires) || !f.unchanged() {
		deny()
		return
	}
	for _, m := range f.Members {
		if m.Subject != sub {
			continue
		}
		for _, a := range s.keys {
			if a.principal == m.Principal && a.role == m.Role {
				key := randomID() + randomID()
				a.p.record(s.now(), "", a.role, "sso_login")
				if a.p.j.failed {
					deny()
					return
				}
				s.sessions[digest(key)] = panelSession{a, expires}
				f.grants[digest(key)] = g
				cookie("od-session", key, int(expires.Sub(s.now()).Seconds())+1)
				w.Header().Set("Location", "/")
				w.WriteHeader(303)
				return
			}
		}
	}
	deny()
}
