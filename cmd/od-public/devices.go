package main

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"net/http"
	"regexp"
	"time"
)

type link struct {
	project, owner, reviewer, key string
	expires                       int64
	stamp                         int64
	seen                          int64
	valid                         bool
	job                           agentwire.Job
}

func loadLink(ctx context.Context, tx *sql.Tx, col, value string) (link, error) {
	var l link
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT project,owner_id,coalesce(reviewer::text,''),coalesce(public_key,''),floor(extract(epoch from expires))::bigint,stamp,coalesce(extract(epoch from last_seen)::bigint,0),job,
 (SELECT credential_epoch FROM members WHERE id=owner_id)=owner_epoch AND (reviewer IS NULL OR (SELECT credential_epoch FROM members WHERE id=reviewer)=reviewer_epoch)
 FROM od_links WHERE `+col+"=$1 FOR UPDATE", value).Scan(&l.project, &l.owner, &l.reviewer, &l.key, &l.expires, &l.stamp, &l.seen, &raw, &l.valid)
	if err == nil {
		err = json.Unmarshal(raw, &l.job)
	}
	if l.job.State == "planned" || l.job.State == "approved" || l.job.State == "running" {
		if l.job.Deadline <= time.Now().Unix() || !l.valid || l.expires <= time.Now().Unix() {
			l.job.State = "expired"
		}
	}
	return l, err
}
func event(ctx context.Context, tx *sql.Tx, l link, actor, op string) bool {
	if _, e := tx.ExecContext(ctx, "SELECT set_config('app.member',$1,true)", l.owner); e != nil {
		return false
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO od_link_events(owner_id,project,actor,event,manifest) VALUES($1,$2,$3,$4,$5)", l.owner, l.project, actor, op, l.job.Digest)
	return e == nil
}
func matches(j agentwire.Job) bool {
	return j.Plan.Alias != "" && j.Plan.Alias == agentwire.Allowed(j.Targets, j.Plan.Input, j.Plan.Kind)
}
func storeJob(ctx context.Context, tx *sql.Tx, l link) bool {
	b, _ := json.Marshal(l.job)
	r, e := tx.ExecContext(ctx, "UPDATE od_links SET job=$1 WHERE project=$2", string(b), l.project)
	if e != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n == 1
}
func reply(w http.ResponseWriter, tx *sql.Tx, v any) {
	if tx.Commit() != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	json.NewEncoder(w).Encode(v)
}
func bad(w http.ResponseWriter) { http.Error(w, "unavailable", 403) }

var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func team(ctx context.Context, w http.ResponseWriter, tx *sql.Tx, actor, op, project, reviewer, kind, digest string) {
	now := time.Now().Unix()
	if op == "inbox" {
		var rows json.RawMessage
		if tx.QueryRowContext(ctx, `SELECT coalesce(json_agg(r),'[]') FROM (SELECT project,owner_id,job FROM od_links WHERE reviewer=$1 AND expires>now() AND job->>'State'='planned' AND (job->>'Deadline')::bigint>extract(epoch from now()) AND reviewer_epoch=(SELECT credential_epoch FROM members WHERE id=$1) ORDER BY expires DESC LIMIT 50)r`, actor).Scan(&rows) != nil {
			bad(w)
			return
		}
		reply(w, tx, map[string]any{"id": actor, "requests": rows})
		return
	}
	if !uuid.MatchString(project) {
		bad(w)
		return
	}
	if op == "pair" {
		token := hex.EncodeToString(random(32))
		if _, e := tx.ExecContext(ctx, "SELECT id FROM members WHERE id=$1 FOR UPDATE", actor); e != nil {
			bad(w)
			return
		}
		var count int
		if tx.QueryRowContext(ctx, "SELECT count(*) FROM od_link_events WHERE owner_id=$1 AND at>now()-interval '24 hours'", actor).Scan(&count) != nil || count >= 500 {
			bad(w)
			return
		}
		r, e := tx.ExecContext(ctx, `INSERT INTO od_links(project,owner_id,grant_hash,expires,owner_epoch)
 SELECT id,member,$3,now()+interval '10 minutes',(SELECT credential_epoch FROM members WHERE id=$1) FROM od_projects WHERE member=$1 AND id=$2
 ON CONFLICT(project) DO UPDATE SET public_key=NULL,reviewer=NULL,reviewer_epoch=NULL,grant_hash=excluded.grant_hash,expires=excluded.expires,owner_epoch=excluded.owner_epoch,job='{}',stamp=0,last_seen=NULL WHERE od_links.owner_id=$1`, actor, project, hex.EncodeToString(hash(token)))
		if e != nil {
			bad(w)
			return
		}
		n, _ := r.RowsAffected()
		if n != 1 || !event(ctx, tx, link{owner: actor, project: project}, actor, op) {
			bad(w)
			return
		}
		reply(w, tx, map[string]string{"code": token})
		return
	}
	l, e := loadLink(ctx, tx, "project", project)
	if e == sql.ErrNoRows && op == "device" {
		var ok bool
		if tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM od_projects WHERE member=$1 AND id=$2)", actor, project).Scan(&ok) == nil && ok {
			reply(w, tx, map[string]bool{"empty": true})
			return
		}
	}
	if e != nil || actor != l.owner && op != "approve" {
		bad(w)
		return
	}
	switch op {
	case "device":
		var events json.RawMessage
		if tx.QueryRowContext(ctx, `SELECT coalesce(json_agg(v),'[]') FROM (SELECT at,actor,event,manifest FROM od_link_events WHERE owner_id=$1 AND project=$2 ORDER BY at DESC LIMIT 25)v`, actor, project).Scan(&events) != nil {
			bad(w)
			return
		}
		reply(w, tx, map[string]any{"key": l.key, "expires": l.expires, "active": l.valid && l.expires > now && l.key != "", "seen": l.seen, "reviewer": l.reviewer, "job": l.job, "events": events})
		return
	case "disconnect":
		_, e = tx.ExecContext(ctx, "UPDATE od_links SET grant_hash=NULL,public_key=NULL,expires=now(),reviewer=NULL,reviewer_epoch=NULL,job='{}' WHERE project=$1", project)
	case "assign":
		if reviewer == actor || !uuid.MatchString(reviewer) || l.key == "" || l.expires <= now || !l.valid {
			bad(w)
			return
		}
		_, e = tx.ExecContext(ctx, "UPDATE od_links SET reviewer=$1,reviewer_epoch=(SELECT credential_epoch FROM members WHERE id=$1),job='{}' WHERE project=$2", reviewer, project)
	case "plan":
		alias := ""
		if agentwire.IsWatch(kind) && now-l.job.Advertised < 60 {
			alias = agentwire.Allowed(l.job.Targets, digest, kind)
		}
		ids, aiOK := modelPlan(ctx, tx, actor, project, kind, digest)
		if !l.valid || l.key == "" || l.expires < now+300 || l.reviewer == "" || !((kind == "platform" || kind == "memory") && digest == "" || alias != "" || aiOK || agentwire.LabKind(kind) && tokenRE.MatchString(digest) || agentwire.ValidInput(kind, digest)) || l.job.State == "running" || l.job.State == "approved" || l.job.State == "planned" {
			bad(w)
			return
		}
		var count int
		if tx.QueryRowContext(ctx, "SELECT count(*) FROM od_link_events WHERE owner_id=$1 AND project=$2 AND event='plan' AND at>now()-interval '24 hours'", actor, project).Scan(&count) != nil || count >= 40 {
			bad(w)
			return
		}
		p := agentwire.Plan{Alias: alias, ID: hex.EncodeToString(random(16)), Project: project, Owner: actor, Reviewer: l.reviewer, Device: l.key, Kind: kind, Rules: ids, Input: digest, Until: now + 300}
		l.job = agentwire.Job{Targets: l.job.Targets, Advertised: l.job.Advertised, Plan: p, Digest: p.Digest(), State: "planned", Deadline: p.Until}
		if !storeJob(ctx, tx, l) {
			bad(w)
			return
		}
	case "approve", "cancel":
		if digest == "" || digest != l.job.Digest || digest != l.job.Plan.Digest() {
			bad(w)
			return
		}
		if op == "approve" {
			if agentwire.IsWatch(l.job.Plan.Kind) && (now-l.job.Advertised >= 60 || !matches(l.job)) || actor != l.reviewer || actor == l.owner || l.job.State != "planned" || !l.valid || l.key != l.job.Plan.Device || actor != l.job.Plan.Reviewer {
				bad(w)
				return
			}
			l.job.State = "approved"
		} else {
			if l.job.State != "planned" && l.job.State != "approved" && l.job.State != "running" {
				bad(w)
				return
			}
			l.job.State = "cancelled"
		}
		if !storeJob(ctx, tx, l) {
			bad(w)
			return
		}
	default:
		bad(w)
		return
	}
	if e != nil || !event(ctx, tx, l, actor, op) {
		bad(w)
		return
	}
	reply(w, tx, struct{}{})
}

var platformResult = regexp.MustCompile("^(windows|linux|darwin|freebsd)/(amd64|arm64|386|arm)$")
var memoryResult = regexp.MustCompile("^(100|[1-9]?[0-9])% available$")

func machine(ctx context.Context, w http.ResponseWriter, tx *sql.Tx, q agentwire.Request) {
	pub, e := hex.DecodeString(q.Device)
	sig, e2 := hex.DecodeString(q.Signature)
	if e != nil || e2 != nil || !tokenRE.MatchString(q.Device) || !ed25519.Verify(pub, q.Bytes(), sig) {
		bad(w)
		return
	}
	now := time.Now()
	if q.Stamp < now.Add(-time.Minute).UnixMilli() || q.Stamp > now.Add(time.Minute).UnixMilli() {
		bad(w)
		return
	}
	if _, e = tx.ExecContext(ctx, "SELECT set_config('app.device',$1,true)", q.Device); e != nil {
		bad(w)
		return
	}
	if q.Op == "enroll" {
		if !tokenRE.MatchString(q.Token) || q.Digest != hex.EncodeToString(hash(q.Token)) {
			bad(w)
			return
		}
		if _, e = tx.ExecContext(ctx, "SELECT set_config('app.pair',$1,true)", q.Digest); e != nil {
			bad(w)
			return
		}
		l, e := loadLink(ctx, tx, "grant_hash", q.Digest)
		if e != nil || !l.valid || l.expires <= now.Unix() || l.key != "" {
			bad(w)
			return
		}
		if _, e = tx.ExecContext(ctx, "UPDATE od_links SET grant_hash=NULL,public_key=$1,expires=now()+interval '7 days',stamp=$2,last_seen=now() WHERE project=$3", q.Device, q.Stamp, l.project); e != nil || !event(ctx, tx, l, q.Device, q.Op) {
			bad(w)
			return
		}
		reply(w, tx, agentwire.Response{Project: l.project})
		return
	}
	l, e := loadLink(ctx, tx, "public_key", q.Device)
	if e != nil || !l.valid || l.stamp >= q.Stamp || l.expires <= time.Now().Unix() {
		bad(w)
		return
	}
	if _, e = tx.ExecContext(ctx, "UPDATE od_links SET stamp=$1,last_seen=clock_timestamp() WHERE project=$2", q.Stamp, l.project); e != nil {
		bad(w)
		return
	}
	res := agentwire.Response{Project: l.project}
	active := l.job.State == "approved" || l.job.State == "running"
	p := l.job.Plan
	if active && (p.Digest() != l.job.Digest || p.Project != l.project || p.Owner != l.owner || p.Reviewer != l.reviewer || p.Device != q.Device || p.Until <= time.Now().Unix()) {
		bad(w)
		return
	}
	switch q.Op {
	case "poll":
		targets, ok := agentwire.Inventory(q.Result)
		if !ok {
			bad(w)
			return
		}
		if len(targets) > 0 || len(l.job.Targets) > 0 {
			l.job.Targets = targets
			l.job.Advertised = now.Unix()
			if !storeJob(ctx, tx, l) {
				bad(w)
				return
			}
		}
		if l.job.State != "approved" || (agentwire.IsWatch(p.Kind)) != (len(targets) > 0) || agentwire.IsWatch(p.Kind) && !matches(l.job) {
			reply(w, tx, res)
			return
		}
		l.job.State = "running"
		l.job.Deadline = min(p.Until, time.Now().Unix()+45)
		res.Job = &l.job
	case "complete":
		if l.job.State != "running" || q.Digest != l.job.Digest || !(agentwire.IsWatch(p.Kind) && matches(l.job) && agentwire.WatchResult(p.Kind, q.Result) || agentwire.AIReceipt(p, q.Result) || agentwire.LabReceipt(p.Kind, q.Result) || agentwire.ValidInput(p.Kind, p.Input) && agentwire.ValidSummary(p.Kind, q.Result) || p.Kind == "platform" && platformResult.MatchString(q.Result) || p.Kind == "memory" && memoryResult.MatchString(q.Result)) {
			bad(w)
			return
		}
		l.job.State = "reported"
		l.job.Result = q.Result
	default:
		bad(w)
		return
	}
	if !storeJob(ctx, tx, l) || !event(ctx, tx, l, q.Device, q.Op) {
		bad(w)
		return
	}
	reply(w, tx, res)
}
