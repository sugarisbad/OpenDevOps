package taskapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v3/internal/session"
	"time"
)

type snapshot struct {
	Tasks   []Task
	Audit   []Event
	Revoked bool
}

func (p *passwords) load(ctx context.Context, b *project) bool {
	var data []byte
	if p.db.QueryRowContext(ctx, "SELECT revision,snapshot FROM od.broker").Scan(&p.rev, &data) != nil {
		return false
	}
	if p.rev == 0 && data == nil {
		return p.commit(ctx, b, nil)
	}
	var x snapshot
	if json.Unmarshal(data, &x) != nil || len(x.Tasks) > 64 || len(x.Audit) > 256 {
		return false
	}
	b.tasks, b.events, b.revoked = x.Tasks, x.Audit, x.Revoked
	for i := range b.tasks {
		t := &b.tasks[i]
		if t.active() {
			t.State = "expired"
			b.record(time.Now(), t.ID, "server", "expired")
		}
	}
	return p.commit(ctx, b, nil)
}

// A stale writer or failed commit fences this broker until restart. Session
// authorizers and runner leases are unexported and never restored.
func (p *passwords) commit(ctx context.Context, b *project, members ...*account) bool {
	if p.failed {
		return false
	}
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	p.failed = true
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return false
	}
	defer tx.Rollback()
	for _, a := range members {
		if a == nil || a.email == "" {
			continue
		}
		var valid bool
		if tx.QueryRowContext(ctx, "SELECT allowed AND epoch=$2 AND membership=$3 AND actor=$4 FROM od.users WHERE email=$1 FOR SHARE", a.email, a.epoch, a.role, a.principal).Scan(&valid) != nil || !valid {
			return false
		}
	}
	data, e := json.Marshal(snapshot{b.tasks, b.events, b.revoked})
	if e != nil {
		return false
	}
	var n int64
	if tx.QueryRowContext(ctx, "UPDATE od.broker SET snapshot=$1,revision=revision+1 WHERE revision=$2 RETURNING revision", data, p.rev).Scan(&n) != nil || tx.Commit() != nil {
		return false
	}
	p.rev = n
	p.failed = false
	return true
}

func (p *passwords) history(ctx context.Context, a *account, v *investigationView, erase ...string) (session.IncidentHistory, error) {
	h := session.IncidentHistory{Version: 1, Advisory: true}
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return h, invalid
	}
	defer tx.Rollback()
	var actor string
	if tx.QueryRowContext(ctx, "SELECT actor FROM od.users WHERE email=$1 AND epoch=$2 AND allowed AND membership='operator' FOR UPDATE", a.email, a.epoch).Scan(&actor) != nil || actor != a.principal {
		return h, invalid
	}
	var data []byte
	e = tx.QueryRowContext(ctx, "SELECT data FROM od.memory WHERE actor=$1", actor).Scan(&data)
	if e != sql.ErrNoRows && (e != nil || json.Unmarshal(data, &h) != nil || !h.Advisory || h.Version != 1) {
		return h, invalid
	}
	now := time.Now().Unix()
	kept := h.Records[:0]
	if len(h.Records) > 32 {
		return h, invalid
	}
	for _, r := range h.Records {
		if r.At > now || !session.ValidIncident(r) {
			return h, invalid
		}
		if r.At > now-30*86400 {
			r.Stale = true
			kept = append(kept, r)
		}
	}
	h.Records = kept
	if len(erase) > 0 {
		if len(erase) != 1 || v != nil || len(kept) == 0 || kept[len(kept)-1].ID != erase[0] {
			return h, invalid
		}
		h.Records = nil
	}
	if v != nil && (v.State == "persistent" || v.State == "clarify") {
		h.Records = append(h.Records, session.IncidentRecord{ID: randomID(), At: now, Observation: v.State, Recommendation: v.Priority, Evidence: v.Evidence, Actions: v.Journal})
		if len(h.Records) > 32 {
			h.Records = h.Records[1:]
		}
	}
	data, e = json.Marshal(h)
	if e != nil {
		return h, invalid
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO od.memory(actor,data) VALUES($1,$2) ON CONFLICT(actor) DO UPDATE SET data=excluded.data", actor, data)
	if e != nil || tx.Commit() != nil {
		return h, invalid
	}
	return h, nil
}

// The operation and both independent memberships are committed under row
// locks. A disconnect cannot interrupt a transition after it has started.
func (s *Server) persistOperation(a *account, op string, status int) bool {
	b := a.p
	actors := []*account{a}
	if status == 200 && (op == "approve" || op == "claim" || op == "lab-take") {
		if len(b.events) == 0 {
			s.passwords.failed = true
			return false
		}
		t := b.find(b.events[len(b.events)-1].ID)
		if t == nil || !s.authorizeLease(t) {
			s.passwords.failed = true
			return false
		}
		for _, hash := range t.authorizers {
			actors = append(actors, s.sessions[hash].owner)
		}
	}
	return s.passwords.commit(context.Background(), b, actors...)
}
