package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"net/http"
	"time"
)

func ticketAction(ctx context.Context, w http.ResponseWriter, tx *sql.Tx, id, project, op, kind string) {
	fail := func() { http.Error(w, "unavailable", 503) }
	if op == "issue" || op == "revoke" {
		if _, e := tx.ExecContext(ctx, "SELECT id FROM members WHERE id=$1 FOR UPDATE", id); e != nil {
			fail()
			return
		}
		if _, e := tx.ExecContext(ctx, "UPDATE od_tickets SET state='revoked',finished=clock_timestamp() WHERE member=$1 AND project=$2 AND state='issued' AND expires>clock_timestamp()", id, project); e != nil {
			fail()
			return
		}
	}
	if op == "issue" {
		switch kind {
		case "memory", "service", "disk", "ci", "terraform", "opentofu", "compose", "ansible":
		default:
			http.Error(w, "unsupported", 400)
			return
		}
		var n int
		if tx.QueryRowContext(ctx, "SELECT count(*) FROM od_tickets WHERE member=$1 AND issued>now()-interval '1 day'", id).Scan(&n) != nil {
			fail()
			return
		}
		if n >= 20 {
			http.Error(w, "quota", 429)
			return
		}
		token := hex.EncodeToString(random(32))
		var expires time.Time
		if tx.QueryRowContext(ctx, "INSERT INTO od_tickets(digest,member,project,kind) VALUES($1,$2,$3,$4) RETURNING expires", hex.EncodeToString(hash(token)), id, project, kind).Scan(&expires) != nil || tx.Commit() != nil {
			fail()
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ticket": token, "expires": expires})
		return
	}
	var b []byte
	if tx.QueryRowContext(ctx, `SELECT coalesce(json_agg(t),'[]') FROM (SELECT kind,issued,expires,finished,CASE WHEN state='issued' AND expires<=now() THEN 'expired' ELSE state END AS state FROM od_tickets WHERE member=$1 AND project=$2 ORDER BY issued DESC LIMIT 20)t`, id, project).Scan(&b) != nil || tx.Commit() != nil {
		fail()
		return
	}
	w.Write(b)
}

// A ticket authorizes a single typed upload, never a project read or infrastructure access.
func submit(ctx context.Context, w http.ResponseWriter, tx *sql.Tx, token, kind, snapshot string) {
	deny := func() { http.Error(w, "unavailable", 403) }
	if !tokenRE.MatchString(token) {
		deny()
		return
	}
	digest := hex.EncodeToString(hash(token))
	if _, e := tx.ExecContext(ctx, "SELECT set_config('app.ticket',$1,true)", digest); e != nil {
		deny()
		return
	}
	var id, project string
	if tx.QueryRowContext(ctx, "SELECT member,project FROM od_tickets WHERE digest=$1 AND kind=$2 AND state='issued' AND expires>clock_timestamp()", digest, kind).Scan(&id, &project) != nil {
		deny()
		return
	}
	result, e := analyze(ctx, kind, snapshot, "")
	if e != nil {
		http.Error(w, "invalid", 422)
		return
	}
	if _, e = tx.ExecContext(ctx, "SELECT set_config('app.member',$1,true)", id); e != nil {
		deny()
		return
	}
	if _, e = tx.ExecContext(ctx, "SELECT id FROM members WHERE id=$1 FOR UPDATE", id); e != nil {
		deny()
		return
	}
	res, e := tx.ExecContext(ctx, "UPDATE od_tickets SET state='reported',finished=clock_timestamp() WHERE digest=$1 AND member=$2 AND project=$3 AND state='issued' AND expires>clock_timestamp()", digest, id, project)
	if e != nil {
		deny()
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		deny()
		return
	}
	b, _ := json.Marshal(map[string]any{"project": project, "kind": kind, "summary": result, "source": "runner_export"})
	if len(b) > 32768 || !analysis.UniqueJSON(b) {
		deny()
		return
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO reports(member,result,created) VALUES($1,$2,clock_timestamp())", id, string(b)); e != nil {
		deny()
		return
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM reports WHERE member=$1 AND ctid IN (SELECT ctid FROM reports WHERE member=$1 AND coalesce(result->>'project','')=$2 ORDER BY created DESC OFFSET 20)", id, project); e != nil || tx.Commit() != nil {
		deny()
		return
	}
	w.Write([]byte("{}"))
}
