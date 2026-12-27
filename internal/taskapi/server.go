// Package taskapi implements a bounded single-process broker for offline checks.
package taskapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/sugarisbad/OpenDevOps/v3/internal/session"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

var projectName = regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")
var opaque = regexp.MustCompile("^[0-9a-f]{32}$")
var tokenPattern = regexp.MustCompile("^[0-9a-f]{64}$")
var invalid = errors.New("invalid task configuration or response")

func randomID() string           { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func digest(token string) string { h := sha256.Sum256([]byte(token)); return hex.EncodeToString(h[:]) }
func action(s string) bool       { return s == "iac-plan" || s == "iac" || s == "ansible" || s == "triage" }

type Task struct {
	Reference   string `json:"credential_ref,omitempty"`
	authorizers [2]string
	Lab         *LabChange   `json:"lab,omitempty"`
	LabAfter    string       `json:"lab_after,omitempty"`
	Proof       *BuildReview `json:"proof,omitempty"`
	Refusal     string       `json:"refusal,omitempty"`
	Input       string       `json:"input,omitempty"`
	Actor       string       `json:"actor,omitempty"`

	ID       string    `json:"id"`
	Action   string    `json:"action"`
	State    string    `json:"state"`
	Priority string    `json:"priority,omitempty"`
	Findings int       `json:"findings"`
	Deadline time.Time `json:"deadline"`
	lease    string
}
type Event struct {
	Binding   string    `json:"binding,omitempty"`
	Refusal   string    `json:"refusal,omitempty"`
	Principal string    `json:"principal,omitempty"`
	Action    string    `json:"action,omitempty"`
	Input     string    `json:"input,omitempty"`
	Actor     string    `json:"actor,omitempty"`
	At        time.Time `json:"at"`
	ID        string    `json:"id"`
	Role      string    `json:"role"`
	State     string    `json:"state"`
}
type project struct {
	buildRoot string
	names     map[string]string
	review    bool
	name      string
	j         *journal
	tasks     []Task
	events    []Event
	revoked   bool
}
type account struct {
	email     string
	epoch     int64
	principal string
	p         *project
	role      string
	seen      map[string]time.Time
	start     time.Time
	calls     int
	streams   int
}
type Server struct {
	passwords *passwords
	sso       *federation
	sessions  map[string]panelSession
	mu        sync.Mutex
	host      string
	tls       bool
	keys      map[string]*account
	projects  map[string]*project
	now       func() time.Time
	slots     chan struct{}
	boot      string
}

func New(host string, tls bool, config io.Reader) (*Server, error) {
	s := &Server{host: host, tls: tls, keys: map[string]*account{}, projects: map[string]*project{}, now: time.Now, slots: make(chan struct{}, 32), boot: randomID()}
	b, e := io.ReadAll(io.LimitReader(config, 32769))
	if e != nil || len(b) > 32768 || host == "" {
		return nil, invalid
	}
	roles := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.Fields(line)
		if (len(f) != 3 && len(f) != 4) || !projectName.MatchString(f[0]) || (f[1] != "operator" && f[1] != "viewer" && f[1] != "runner" && f[1] != "advisor" && f[1] != "automation-iac" && f[1] != "approver" && f[1] != "admin") || !tokenPattern.MatchString(f[2]) || s.keys[f[2]] != nil || roles[f[0]+"/"+f[1]] {
			return nil, invalid
		}
		roles[f[0]+"/"+f[1]] = true
		if s.projects[f[0]] == nil {
			s.projects[f[0]] = &project{name: f[0], names: map[string]string{}}
		}
		if f[1] == "approver" {
			s.projects[f[0]].review = true
		}
		principal := ""
		if len(f) == 4 {
			principal = f[3]
			if !projectName.MatchString(principal) {
				return nil, invalid
			}
			for _, id := range s.projects[f[0]].names {
				if id == principal {
					return nil, invalid
				}
			}
			s.projects[f[0]].names[f[1]] = principal
		}
		s.keys[f[2]] = &account{principal: principal, p: s.projects[f[0]], role: f[1], seen: map[string]time.Time{}}
	}
	return s, nil
}
func (p *project) record(now time.Time, id, role, state string) {
	e := Event{Principal: p.names[role], At: now.UTC(), ID: id, Role: role, State: state}
	if t := p.find(id); t != nil && t.Input != "" {
		e.Action = t.Action
		e.Input = t.Input
		e.Actor = t.Actor
		if t.Proof != nil {
			e.Binding = t.Proof.Binding
			e.Refusal = t.Refusal
		}
	}
	if p.j != nil {
		p.j.append(p.name, e)
	}
	p.remember(e)
}
func (p *project) remember(e Event) {
	p.events = append(p.events, e)
	if len(p.events) > 256 {
		p.events = p.events[1:]
	}
}
func (t *Task) active() bool {
	return t.State == "pending" || t.State == "queued" || t.State == "leased"
}
func (p *project) expire(now time.Time) {
	for i := range p.tasks {
		t := &p.tasks[i]
		if t.active() && !now.Before(t.Deadline) {
			t.State = "expired"
			t.lease = ""
			p.record(now, t.ID, "server", t.State)
		}
	}
}
func (p *project) find(id string) *Task {
	for i := range p.tasks {
		if p.tasks[i].ID == id {
			return &p.tasks[i]
		}
	}
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if strings.HasPrefix(r.URL.Path, "/oidc/") {
		s.oidc(w, r)
		return
	}
	scheme := "http"
	if s.tls {
		scheme = "https"
	}
	if r.Host != s.host || (r.TLS != nil) != s.tls || r.URL.RawQuery != "" || r.URL.RawPath != "" || r.URL.ForceQuery || r.URL.IsAbs() || len(r.Header.Values("Origin")) > 1 || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != scheme+"://"+s.host || r.Header.Get("Sec-Fetch-Site") == "cross-site" && !((s.sso != nil || s.passwords != nil) && r.Method == "GET" && r.URL.Path == "/" && r.Header.Get("Sec-Fetch-Mode") == "navigate") {
		w.WriteHeader(403)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.WriteHeader(429)
		return
	}
	if p := s.passwords; p != nil {
		if r.Method == "GET" && r.URL.Path == "/healthz" {
			w.WriteHeader(204)
			return
		}
		if !p.ready(r.Context()) {
			w.WriteHeader(503)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/readyz" {
			s.mu.Lock()
			bad := p.failed || s.projects[p.Project].j != nil && s.projects[p.Project].j.failed
			s.mu.Unlock()
			if bad {
				w.WriteHeader(503)
			} else {
				w.WriteHeader(204)
			}
			return
		}
	}
	if s.passwords != nil && r.URL.Path == "/account" {
		s.passwordRequest(w, r)
		return
	}
	if r.Method == "GET" {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
		case "/panel.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			io.WriteString(w, script)
		case "/panel.css":
			w.Header().Set("Content-Type", "text/css")
			io.WriteString(w, style)
		case "/access-mode":
			w.Header().Set("Content-Type", "application/json")
			if s.passwords != nil {
				json.NewEncoder(w).Encode(map[string]any{"project": s.passwords.Project, "password": true, "registration": s.passwords.Registration})
			} else if s.sso != nil {
				json.NewEncoder(w).Encode(map[string]string{"project": s.sso.Project})
			} else {
				io.WriteString(w, "{}")
			}
		case "/epoch":
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, s.boot)
		default:
			w.WriteHeader(404)
		}
		return
	}
	parts := strings.Split(r.URL.Path, "/")
	if r.Method != "POST" || len(parts) != 4 || parts[1] != "v1" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Content-Encoding") != "" {
		w.WriteHeader(400)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	cookie := false
	if (s.sso != nil || s.passwords != nil) && len(r.Header.Values("Authorization")) == 0 && r.Header.Get("Origin") == scheme+"://"+s.host {
		if c, e := r.Cookie("__Host-od-session"); e == nil {
			token = c.Value
			ok = true
			cookie = true
		}
	}
	if !ok || !tokenPattern.MatchString(token) || !cookie && len(r.Header.Values("Authorization")) != 1 {
		w.WriteHeader(401)
		return
	}
	s.mu.Lock()
	hash := digest(token)
	a := s.keys[hash]
	browser := a == nil
	if browser {
		v := s.sessions[hash]
		if s.activeSession(hash, v.owner) && r.Header.Get("Origin") == scheme+"://"+s.host {
			a = v.owner
		}
	}
	now := s.now()
	if a == nil || (cookie && a.email == "" && s.passwords != nil) || (s.passwords != nil && !cookie && a.role != "runner") || (a.email != "" && (!cookie || parts[3] == "stream")) || s.sso == nil && a.email == "" && a.role == "admin" || s.sso != nil && (cookie != browser || !browser && a.role != "runner" || parts[3] == "stream") || a.p != s.projects[parts[2]] || a.role == "runner" && a.p.revoked {
		s.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	if now.Sub(a.start) >= time.Minute {
		a.start = now
		a.calls = 0
	}
	a.calls++
	if a.calls > 60 {
		s.mu.Unlock()
		w.WriteHeader(429)
		return
	}
	s.mu.Unlock()
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	if e != nil {
		w.WriteHeader(413)
		return
	}
	var args []string
	if json.Unmarshal(raw, &args) != nil || args == nil {
		w.WriteHeader(400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if parts[3] == "session" || parts[3] == "logout" || parts[3] == "revoke-sessions" {
		s.mu.Lock()

		if browser && !s.activeSession(hash, a) {
			s.mu.Unlock()
			w.WriteHeader(403)
			return
		}
		if r.Header.Get("Origin") != scheme+"://"+s.host || len(r.Header.Values("X-Request-ID")) != 1 {
			s.mu.Unlock()
			w.WriteHeader(403)
			return
		}
		if s.sso != nil && parts[3] != "logout" {
			s.mu.Unlock()
			w.WriteHeader(403)
			return
		}
		status, data := s.panelAuth(a, parts[3], hash, args, r.Header.Get("X-Request-ID"))
		if (s.sso != nil || cookie) && status == 200 {
			if s.sso != nil {
				delete(s.sso.grants, hash)
			}
			http.SetCookie(w, &http.Cookie{Name: "__Host-od-session", Secure: true, HttpOnly: true, Path: "/", MaxAge: -1})
		}
		s.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		if data != nil {
			w.Write(data)
		}
		return
	}
	if browser {
		switch parts[3] {
		case "manage", "import", "lab-propose", "end-all", "history", "stream", "sre", "investigate", "trace", "incidents", "report", "submit", "cancel", "approve":
		default:
			w.WriteHeader(403)
			return
		}
	}
	if parts[3] == "stream" && a.role != "runner" && len(args) == 1 {
		s.mu.Lock()
		if a.streams >= 3 {
			s.mu.Unlock()
			w.WriteHeader(429)
			return
		}
		a.streams++
		s.mu.Unlock()
		defer func() { s.mu.Lock(); a.streams--; s.mu.Unlock() }()
		s.stream(w, r, a.p, args[0], func() bool { return !browser || (!a.p.revoked && s.activeSession(hash, a)) })
		return
	}
	s.mu.Lock()
	if a.p.j != nil && a.p.j.failed {
		s.mu.Unlock()
		w.WriteHeader(503)
		return
	}
	if browser && (!s.activeSession(hash, a) || a.p.revoked) {
		s.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	if !s.validMember(hash, a) {
		s.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	if parts[3] == "manage" || parts[3] == "import" {
		s.platformOp(w, r, a, parts[3], hash, args)
		return
	}
	if parts[3] == "lab-propose" && browser && (s.passwords == nil || !s.passwords.Lab) {
		s.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	if s.passwords != nil {
		if a.role == "runner" {
			var active bool
			if s.passwords.db.QueryRowContext(r.Context(), "SELECT NOT paused FROM od.scope").Scan(&active) != nil || !active {
				s.mu.Unlock()
				w.WriteHeader(403)
				return
			}
		}
		if s.passwords.failed {
			s.mu.Unlock()
			w.WriteHeader(503)
			return
		}
		if a.email != "" {
			a.p.names[a.role] = a.principal
		}
		if a.role != "admin" && a.p.buildRoot != "" && strings.TrimSpace(string(boundedFile(filepath.Join(a.p.buildRoot, a.p.name), "target"))) != s.passwords.Environment {
			s.mu.Unlock()
			w.WriteHeader(403)
			return
		}
	}
	var choice reviewOption
	var erase []string
	if parts[3] == "investigate" && len(args) > 0 {
		var ok bool
		choice, ok = s.option(a, args)
		if !ok {
			s.mu.Unlock()
			w.WriteHeader(403)
			return
		}
		args = nil
	}
	if parts[3] == "incidents" && len(args) == 2 && args[0] == "delete" && args[1] != "" && s.choices(a) != nil {
		erase = args[1:]
		args = nil
	}
	status, reply := s.route(a, parts[3], args, r.Header.Get("X-Request-ID"), hash)
	if status == 403 || status == 409 {
		a.p.record(s.now(), "", a.role, "rejected")
	}
	if s.passwords != nil && (!s.persistOperation(a, parts[3], status) || a.p.j != nil && a.p.j.failed) {
		s.mu.Unlock()
		w.WriteHeader(503)
		return
	}
	if parts[3] == "incidents" && status == 202 {
		if s.passwords != nil {
			s.mu.Unlock()
			if !s.passwords.Memory {
				w.WriteHeader(403)
				return
			}
			h, e := s.passwords.history(r.Context(), a, nil, erase...)
			if e != nil {
				w.WriteHeader(503)
				return
			}
			s.panelReply(w, a, hash, h)
			return
		}
		s.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		memory, err := session.OpenIncidents(parts[2], a.principal)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		h, err := memory.History()
		if err != nil {
			w.WriteHeader(503)
			return
		}
		s.panelReply(w, a, hash, h)
		return
	}
	if parts[3] == "sre" && status == 202 {
		root, name := a.p.buildRoot, a.p.name
		s.mu.Unlock()
		v := SREStatus(root, name)
		if s.passwords != nil {
			if v.Policy.Environment != s.passwords.Environment {
				v = SREView{State: "unavailable"}
			} else if v.State != "stopped" {
				e := v.Policy.evaluate(boundedFile(filepath.Join(root, name), "sre-frame.json"), s.now(), v.History)
				s.panelReply(w, a, hash, struct {
					SREView
					Current SREEvent `json:"current"`
				}{v, e})
				return
			}
		}
		s.panelReply(w, a, hash, v)
		return
	}
	if parts[3] == "investigate" && status == 202 {
		root, name := a.p.buildRoot, a.p.name
		s.mu.Unlock()
		v := panelInvestigation(r.Context(), root, name, choice)
		if s.passwords != nil {
			if v.Environment != s.passwords.Environment {
				w.WriteHeader(403)
				return
			}
			if choice.remember {
				if _, e := s.passwords.history(r.Context(), a, &v); e != nil {
					w.WriteHeader(503)
					return
				}
			}
		}
		s.panelReply(w, a, hash, v)
		return
	}
	if parts[3] == "trace" && status == 202 {
		root, name := a.p.buildRoot, a.p.name
		s.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		s.panelReply(w, a, hash, ReleaseTrace(root, name))
		return
	}
	if parts[3] == "report" && status == 202 {
		root, name := a.p.buildRoot, a.p.name
		s.mu.Unlock()
		report := PostReport(r.Context(), root, name)
		w.Header().Set("Cache-Control", "no-store")
		s.panelReply(w, a, hash, report)
		return
	}

	if a.p.j != nil && a.p.j.failed {
		status, reply = 503, nil
	}
	s.mu.Unlock()
	w.WriteHeader(status)
	if reply != nil {
		w.Write(reply)
	}
}

func (s *Server) route(a *account, op string, args []string, nonce string, session ...string) (int, []byte) {
	now := s.now()
	p := a.p
	p.expire(now)
	encode := func(v any) (int, []byte) { b, _ := json.Marshal(v); return 200, b }
	var auth string
	if len(session) == 1 {
		auth = session[0]
	}
	if a.role == "admin" && s.passwords != nil {
		if op == "history" && len(args) == 0 {
			return encode(map[string]any{"role": "admin", "audit": p.events})
		}
		return 403, nil
	}
	if a.role == "admin" && s.sso != nil {
		if op == "history" && len(args) == 0 {
			return encode(map[string]any{"role": "admin", "audit": p.events})
		}
		if op != "end-all" || len(args) != 0 || s.acceptNonce(a, nonce, now) != 0 {
			return 403, nil
		}
		clear(s.sso.grants)
		clear(s.sessions)
		clear(s.sso.flows)
		p.record(now, "", a.role, "sessions_revoked")
		return encode(true)
	}
	if op == "history" && a.role != "runner" && len(args) == 0 {
		return encode(map[string]any{"tasks": p.tasks, "audit": p.events, "review": p.review, "role": a.role,
			"workspace": map[string]any{
				"models":  s.choices(a),
				"project": p.name,
				"import":  s.passwords != nil && s.passwords.Memory && s.passwords.Legacy[a.principal] != "" && a.role == "operator",
				"lab":     s.passwords != nil && s.passwords.Lab && a.role == "operator",
				"sources": a.role == "operator" && p.buildRoot != "" && !p.revoked,
				"memory":  a.role == "operator" && a.principal != "" && !p.revoked && (s.passwords == nil || s.passwords.Memory),
			}})
	}
	if op == "approve" && a.role != "approver" {
		return 403, nil
	}
	runner := op == "lab-take" || op == "lab-finish" || op == "claim" || op == "finish"
	scoped := a.role == "approver" && (op == "approve" || op == "cancel") || op == "submit" && len(args) >= 1 && (a.role == "advisor" && args[0] == "triage" || a.role == "automation-iac" && args[0] == "iac")
	if runner && (a.role != "runner" || p.revoked) || !runner && a.role != "operator" && !scoped {
		return 403, nil
	}
	if status := s.acceptNonce(a, nonce, now); status != 0 {
		return status, nil
	}
	switch op {
	case "lab-propose", "lab-take", "lab-finish":
		if s.sso != nil {
			return 403, nil
		}
		return s.lab(a, op, args, now, auth)
	case "incidents":
		if a.role != "operator" || p.revoked || a.principal == "" || len(args) != 0 {
			return 403, nil
		}
		return 202, nil
	case "report", "trace", "investigate", "sre":
		if a.role != "operator" || p.revoked || len(args) != 0 || p.buildRoot == "" {
			return 403, nil
		}
		return 202, nil
	case "approve":
		if !p.review || p.revoked || len(args) != 4 {
			return 403, nil
		}
		t := p.find(args[0])
		if t == nil || t.State != "pending" || args[1] != t.Action || args[3] != t.Actor {
			return 409, nil
		}
		expected := t.Input
		if t.Proof != nil {
			expected = t.Proof.Binding
		}
		if args[2] != expected || !p.revalidate(t, now, false) {
			return 409, nil
		}
		if s.sso != nil || s.passwords != nil {
			if s.passwords != nil && (s.sessions[t.authorizers[0]].owner == nil || t.Actor == a.principal) {
				return 403, nil
			}
			if !s.validMember(t.authorizers[0], s.sessions[t.authorizers[0]].owner) || !s.activeSession(auth, a) || !s.now().Before(t.Deadline) {
				return 403, nil
			}
			t.authorizers[1] = auth
		}
		t.State = "queued"
		t.Deadline = now.Add(time.Minute).UTC()
		p.record(now, t.ID, a.role, "approved")
		return encode(t)
	case "submit":
		if !validTaskArgs(p.review, args) {
			return 400, nil
		}
		if args[0] == "iac-plan" && (!p.review || a.role != "operator" || a.principal == "" || p.names["approver"] == "" || p.j == nil) {
			return 403, nil
		}
		if p.revoked {
			return 409, nil
		}
		if len(p.tasks) >= 64 {
			if p.tasks[0].active() {
				return 429, nil
			}
			p.tasks = p.tasks[1:]
		}
		t := Task{ID: randomID(), Action: args[0], State: "queued", Deadline: now.Add(2 * time.Minute).UTC()}
		if p.review {
			t.Input = args[1]
			t.authorizers[0] = auth
			t.Actor = a.role
			if a.principal != "" {
				t.Actor = a.principal
			}
			t.State = "pending"
		}
		if p.buildRoot != "" && t.Action == "iac-plan" {
			t.Proof, t.Refusal = p.inspectBuild(&t, false)
			if t.Refusal != "" {
				t.State = "cancelled"
			}
		}
		p.tasks = append(p.tasks, t)
		p.record(now, t.ID, a.role, t.State)
		return encode(t)
	case "claim":
		if !validTaskArgs(p.review, args) {
			return 400, nil
		}
		for i := range p.tasks {
			t := &p.tasks[i]
			if t.State != "queued" || t.Action != args[0] || p.review && t.Input != args[1] {
				continue
			}
			if !s.authorizeLease(t) || !p.revalidate(t, s.now(), true) {
				return 409, nil
			}
			if (s.sso != nil || s.passwords != nil) && (!s.authorizeLease(t) || !s.now().Before(t.Deadline)) {
				return 409, nil
			}
			t.State = "leased"
			t.lease = randomID()
			if d := now.Add(30 * time.Second).UTC(); d.Before(t.Deadline) {
				t.Deadline = d
			}
			p.record(now, t.ID, a.role, t.State)
			return encode(map[string]string{"id": t.ID, "action": t.Action, "lease": t.lease})
		}
		return 204, nil
	case "finish":
		if len(args) != 4 {
			return 400, nil
		}
		t := p.find(args[0])
		if t == nil || t.Lab != nil || t.State != "leased" || t.lease != args[1] {
			return 409, nil
		}
		if t.Action == "triage" {
			if args[2] == "advisory" && analysis.RuleTitle(args[3]) != "" {
				t.Priority = args[3]
			} else if args[2] != "invalid" || args[3] != "0" {
				return 400, nil
			}
			t.State = args[2]
			t.lease = ""
			p.record(now, t.ID, a.role, t.State)
			return encode(t)
		}
		count, e := strconv.Atoi(args[3])
		if e != nil || count < 0 || count > 1000000 || args[2] != "clear" && args[2] != "blocked" && args[2] != "invalid" || args[2] == "clear" && count != 0 {
			return 400, nil
		}
		t.State = args[2]
		t.Findings = count
		t.lease = ""
		p.record(now, t.ID, a.role, t.State)
		return encode(t)
	case "cancel":
		if len(args) != 1 {
			return 400, nil
		}
		t := p.find(args[0])
		if t == nil || (a.email != "" && a.role == "operator" && t.Actor != a.principal) || !t.active() || t.Lab != nil && t.State == "leased" {
			return 409, nil
		}
		t.State = "cancelled"
		t.lease = ""
		p.record(now, t.ID, a.role, t.State)
		return encode(t)
	case "revoke":
		if len(args) != 0 || p.revoked {
			return 409, nil
		}
		p.revoked = true
		p.record(now, "", a.role, "runner_revoked")
		for i := range p.tasks {
			t := &p.tasks[i]
			if t.active() {
				t.State = "cancelled"
				t.lease = ""
				p.record(now, t.ID, a.role, t.State)
			}
		}

		return 204, nil
	}
	return 400, nil
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request, p *project, id string, valid func() bool) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	end := time.NewTimer(15 * time.Second)
	defer end.Stop()
	last := ""
	for {
		s.mu.Lock()
		if !valid() {
			s.mu.Unlock()
			if last == "" {
				w.WriteHeader(403)
			}
			return
		}
		p.expire(s.now())
		if p.j != nil && p.j.failed {
			s.mu.Unlock()
			if last == "" {
				w.WriteHeader(503)
			}
			return
		}
		var t Task
		if v := p.find(id); v != nil {
			t = *v
		}
		s.mu.Unlock()
		if t.ID == "" {
			if last == "" {
				w.WriteHeader(404)
			}
			return
		}
		if t.State != last {
			if json.NewEncoder(w).Encode(t) != nil {
				return
			}
			http.NewResponseController(w).Flush()
			last = t.State
		}
		if !t.active() {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-end.C:
			return
		case <-tick.C:
		}
	}
}

func validTaskArgs(review bool, args []string) bool {
	if review {
		return len(args) == 2 && action(args[0]) && tokenPattern.MatchString(args[1])
	}
	return len(args) == 1 && action(args[0])
}
