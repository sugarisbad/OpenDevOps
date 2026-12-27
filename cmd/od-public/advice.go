package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"net/http"
	"sort"
	"strings"
)

func latest(ctx context.Context, tx *sql.Tx, id, project string) ([]string, error) {
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT result->'summary' FROM reports WHERE member=$1 AND result->>'project'=$2 AND result->>'kind'='review' ORDER BY created DESC LIMIT 1", id, project).Scan(&raw)
	ids := []string{}
	if e == sql.ErrNoRows {
		return ids, nil
	}
	var counts map[string]int
	if e != nil || json.Unmarshal(raw, &counts) != nil {
		return nil, sql.ErrNoRows
	}
	for k, n := range counts {
		if n > 0 && analysis.RuleTitle(k) != "" {
			ids = append(ids, k)
		}
	}
	sort.Strings(ids)
	return ids, nil
}
func advice(ctx context.Context, w http.ResponseWriter, tx *sql.Tx, id, project, op, k string) {
	if !uuid.MatchString(project) {
		bad(w)
		return
	}
	if _, e := tx.ExecContext(ctx, "INSERT INTO od_advice(member,project) VALUES($1,$2) ON CONFLICT DO NOTHING", id, project); e != nil {
		bad(w)
		return
	}
	var provider string
	var memory json.RawMessage
	if tx.QueryRowContext(ctx, "SELECT provider,memory FROM od_advice WHERE member=$1 AND project=$2 FOR UPDATE", id, project).Scan(&provider, &memory) != nil {
		bad(w)
		return
	}
	ids, e := latest(ctx, tx, id, project)
	if e != nil {
		bad(w)
		return
	}
	switch op {
	case "configure":
		if k != "rules" && !agentwire.IsAI("ai-"+k) {
			bad(w)
			return
		}
		if provider != k {
			if _, e = tx.ExecContext(ctx, "UPDATE od_links SET job='{}' WHERE owner_id=$1 AND project=$2 AND job->'Plan'->>'Kind' LIKE 'ai-%' AND job->>'State' IN ('planned','approved','running')", id, project); e != nil {
				bad(w)
				return
			}
			provider = k
		}
	case "remember":
		if len(ids) == 0 || len(ids) > 10 {
			bad(w)
			return
		}
		b, _ := json.Marshal(ids)
		e = tx.QueryRowContext(ctx, `SELECT jsonb_build_array(jsonb_build_object('observed',clock_timestamp(),'rules',$1::jsonb))||coalesce((SELECT jsonb_agg(item ORDER BY n) FROM jsonb_array_elements($2::jsonb) WITH ORDINALITY AS x(item,n) WHERE n<=9),'[]'::jsonb)`, string(b), string(memory)).Scan(&memory)
		if e != nil {
			bad(w)
			return
		}
	case "forget":
		memory = json.RawMessage("[]")
	}
	if op != "advice" {
		if _, e = tx.ExecContext(ctx, "UPDATE od_advice SET provider=$1,memory=$2 WHERE member=$3 AND project=$4", provider, string(memory), id, project); e != nil {
			bad(w)
			return
		}
	}
	reply(w, tx, map[string]any{"provider": provider, "memory": memory, "rules": ids, "digest": agentwire.Evidence("ai-"+provider, ids)})
}
func modelPlan(ctx context.Context, tx *sql.Tx, actor, project, k, hash string) ([]string, bool) {
	if !agentwire.IsAI(k) {
		return nil, false
	}
	var provider string
	if tx.QueryRowContext(ctx, "SELECT provider FROM od_advice WHERE member=$1 AND project=$2", actor, project).Scan(&provider) != nil || strings.TrimPrefix(k, "ai-") != provider {
		return nil, false
	}
	ids, e := latest(ctx, tx, actor, project)
	return ids, e == nil && hash != "" && agentwire.Evidence(k, ids) == hash
}
