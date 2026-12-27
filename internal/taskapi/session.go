package taskapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

type panelSession struct {
	owner   *account
	expires time.Time
}

func (s *Server) activeSession(hash string, a *account) bool {
	v, ok := s.sessions[hash]
	return ok && v.owner == a && s.now().Before(v.expires)
}

// Called under the broker lock. A browser credential cannot renew itself.
func (s *Server) panelAuth(a *account, op, hash string, args []string, nonce string) (int, []byte) {
	if len(args) != 0 || a.role == "runner" {
		return 403, nil
	}
	if status := s.acceptNonce(a, nonce, s.now()); status != 0 {
		return status, nil
	}
	if op == "logout" {
		if !s.activeSession(hash, a) {
			return 403, nil
		}
		delete(s.sessions, hash)
		return 200, []byte("{}")
	}
	if s.keys[hash] != a {
		return 403, nil
	}
	if s.sessions == nil {
		s.sessions = make(map[string]panelSession)
	}
	count := 0
	for id, v := range s.sessions {
		if !s.now().Before(v.expires) || op == "revoke-sessions" && v.owner == a {
			delete(s.sessions, id)
		} else if v.owner == a {
			count++
		}
	}
	if op == "revoke-sessions" {
		return 200, []byte("{}")
	}
	if count >= 8 {
		return 429, nil
	}
	key := randomID() + randomID()
	deadline := s.now().Add(15 * time.Minute)
	s.sessions[digest(key)] = panelSession{a, deadline}
	payload, _ := json.Marshal(map[string]any{"token": key, "expires": deadline.UTC()})
	return 200, payload
}

func (s *Server) panelReply(w http.ResponseWriter, a *account, hash string, data any) {
	s.mu.Lock()
	ok := (s.keys[hash] == a || s.activeSession(hash, a)) && !a.p.revoked && s.validMember(hash, a)
	s.mu.Unlock()
	if !ok {
		w.WriteHeader(403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(data)
}

// Only server-owned fixtures can be scanned. No browser path or prompt.
type investigationView struct {
	analysis.Investigation
	SnapshotAt  time.Time      `json:"checked_at"`
	Input       bool           `json:"input_present"`
	Follow      bool           `json:"followup_present"`
	Review      advisor.Review `json:"review"`
	Environment string         `json:"environment,omitempty"`
	Target      string         `json:"target,omitempty"`
}

func panelInvestigation(ctx context.Context, root, name string, options ...reviewOption) investigationView {
	dir := filepath.Join(root, name)
	v := investigationView{SnapshotAt: time.Now().UTC()}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !filepath.IsAbs(root) || !projectName.MatchString(name) {
		v.State = "stopped"
		v.Next = "invalid_scope"
		return v
	}
	if env := strings.TrimSpace(string(boundedFile(dir, "target"))); projectName.MatchString(env) {
		v.Environment = env
	}
	if w, ok := loadWorkload(dir); ok {
		v.Target = w.Namespace + "/" + w.Name + "/" + w.Container
	}
	first, follow := boundedFile(dir, "incident.log"), boundedFile(dir, "followup.log")
	v.Input = len(first) > 0
	v.Follow = len(follow) > 0
	var o reviewOption
	if len(options) == 1 {
		o = options[0]
	}
	v.Review = o.run(ctx, v.Environment, string(first), string(follow))
	v.Investigation = analysis.Investigate(ctx, string(first), string(follow), analysis.IncidentPolicy{Budget: 3}, nil)
	return v
}

func (s *Server) acceptNonce(a *account, nonce string, now time.Time) int {
	n := strings.Split(nonce, ".")
	if len(n) != 3 || n[0] != s.boot || !opaque.MatchString(n[2]) {
		return 400
	}
	at, err := strconv.ParseInt(n[1], 10, 64)
	if err != nil || at < now.Unix()-30 || at > now.Unix()+30 {
		return 409
	}
	for k, v := range a.seen {
		if now.Sub(v) > time.Minute+time.Second {
			delete(a.seen, k)
		}
	}
	if _, ok := a.seen[n[2]]; ok {
		return 409
	}
	a.seen[n[2]] = now
	return 0
}
