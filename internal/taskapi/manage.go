package taskapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v3/internal/session"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func (p *passwords) manage(ctx context.Context, a *account, args []string) (any, bool) {
	if a.role != "admin" || a.email == "" {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if len(args) == 4 {
		rev, e := strconv.ParseInt(args[3], 10, 64)
		if e != nil || rev < 0 || args[0] == "invite" && (!mailbox.MatchString(args[1]) || strings.Contains(args[1], "..")) {
			return nil, false
		}
		var ok bool
		e = p.db.QueryRowContext(ctx, "SELECT od.manage($1,$2,$3,$4,$5,$6)", a.principal, a.epoch, args[0], args[1], args[2], rev).Scan(&ok)
		return ok, e == nil && ok
	}
	if len(args) != 0 {
		return nil, false
	}
	var paused bool
	var gen int64
	if p.db.QueryRowContext(ctx, "SELECT paused,generation FROM od.scope").Scan(&paused, &gen) != nil {
		return nil, false
	}
	type member struct {
		Actor, Email, Role string
		Epoch              int64
		Allowed            bool
	}
	rows, e := p.db.QueryContext(ctx, "SELECT actor,email,membership,epoch,allowed FROM od.users ORDER BY actor LIMIT 501")
	if e != nil {
		return nil, false
	}
	defer rows.Close()
	list := []member{}
	for rows.Next() {
		var m member
		if rows.Scan(&m.Actor, &m.Email, &m.Role, &m.Epoch, &m.Allowed) != nil {
			return nil, false
		}
		list = append(list, m)
	}
	return map[string]any{"peers": p.Peers, "scope": p.Tenant + "/" + p.Project + "/" + p.Environment, "paused": paused, "generation": gen, "members": list}, rows.Err() == nil && len(list) <= 500
}

func (p *passwords) importRecords(ctx context.Context, a *account, args []string) (any, bool) {
	if !p.Memory || a.role != "operator" || a.email == "" || len(args) > 1 || os.Getenv("OPENDEVOPS_MEMORY_TENANT") != p.Tenant || os.Getenv("OPENDEVOPS_MEMORY_ENV") != p.Environment {
		return nil, false
	}
	source := p.Legacy[a.principal]
	if source == "" {
		return nil, false
	}
	old, e := session.OpenIncidents(p.Project, source)
	if e != nil {
		return nil, false
	}
	incoming, e := old.ReadForImport()
	if e != nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, false
	}
	defer tx.Rollback()
	var actor string
	if tx.QueryRowContext(ctx, "SELECT actor FROM od.users WHERE email=$1 AND epoch=$2 AND allowed AND membership='operator' FOR UPDATE", a.email, a.epoch).Scan(&actor) != nil || actor != a.principal {
		return nil, false
	}
	h := session.IncidentHistory{Version: 1, Advisory: true}
	var data []byte
	e = tx.QueryRowContext(ctx, "SELECT data FROM od.memory WHERE actor=$1", actor).Scan(&data)
	if e != nil && e != sql.ErrNoRows || e == nil && (json.Unmarshal(data, &h) != nil || !h.Advisory || h.Version != 1) {
		return nil, false
	}
	current := map[string]bool{}
	for _, r := range h.Records {
		current[r.ID] = true
	}
	newIDs := map[string]string{}
	for i := range incoming.Records {
		r := &incoming.Records[i]
		r.Stale = true
		raw, _ := json.Marshal(r)
		fp := digest(string(raw))
		var prior string
		e = tx.QueryRowContext(ctx, "SELECT fingerprint FROM od.imports WHERE actor=$1 AND record=$2", actor, r.ID).Scan(&prior)
		if e == nil && prior == fp {
			continue
		}
		if e != sql.ErrNoRows || current[r.ID] {
			return nil, false
		}
		current[r.ID] = true
		newIDs[r.ID] = fp
		h.Records = append(h.Records, *r)
	}
	if len(h.Records) > 32 {
		return nil, false
	}
	raw, _ := json.Marshal([]any{p.Tenant, p.Project, p.Environment, actor, source, incoming, digest(string(data))})
	id := digest(string(raw))
	if len(args) == 1 {
		if args[0] != id {
			return nil, false
		}
		for k, fp := range newIDs {
			if _, e = tx.ExecContext(ctx, "INSERT INTO od.imports VALUES($1,$2,$3)", actor, k, fp); e != nil {
				return nil, false
			}
		}
		if len(newIDs) > 0 {
			b, _ := json.Marshal(h)
			if _, e = tx.ExecContext(ctx, "INSERT INTO od.memory VALUES($1,$2) ON CONFLICT(actor) DO UPDATE SET data=excluded.data", actor, b); e != nil {
				return nil, false
			}
		}
		if tx.Commit() != nil {
			return nil, false
		}
	}
	return map[string]any{"binding": id, "count": len(newIDs), "dry": len(args) == 0}, true
}
func (s *Server) platformOp(w http.ResponseWriter, r *http.Request, a *account, op, hash string, args []string) {
	defer s.mu.Unlock()
	if s.passwords == nil || s.passwords.failed || a.email == "" || s.acceptNonce(a, r.Header.Get("X-Request-ID"), s.now()) != 0 {
		w.WriteHeader(403)
		return
	}
	var v any
	var ok bool
	if op == "manage" {
		v, ok = s.passwords.manage(r.Context(), a, args)
	} else {
		v, ok = s.passwords.importRecords(r.Context(), a, args)
	}
	if !ok || !s.validMember(hash, a) {
		w.WriteHeader(409)
		return
	}
	json.NewEncoder(w).Encode(v)
}
