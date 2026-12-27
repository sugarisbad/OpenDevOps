package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	_ "github.com/lib/pq"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"golang.org/x/crypto/argon2"
	"io"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

//go:embed index.html
var page []byte

type service struct {
	db     *sql.DB
	origin string
	send   func(string, string)
	slots  chan struct{}
}

func random(n int) []byte              { b := make([]byte, n); rand.Read(b); return b }
func hash(x string) []byte             { h := sha256.Sum256([]byte(x)); return h[:] }
func derive(p string, s []byte) []byte { return argon2.IDKey([]byte(p), s, 3, 65536, 1, 32) }

var emailRE = regexp.MustCompile("^[a-z0-9][a-z0-9._+-]{0,62}@[a-z0-9.-]+[.][a-z]{2,63}$")
var tokenRE = regexp.MustCompile("^[a-f0-9]{64}$")

func (s *service) limit(ctx context.Context, key string, max, seconds int) bool {
	var n int
	return s.db.QueryRowContext(ctx, `INSERT INTO throttle VALUES($1,1,now()+$2*interval '1 second') ON CONFLICT(k) DO UPDATE SET n=CASE WHEN throttle.expires<=now() THEN 1 ELSE throttle.n+1 END,expires=CASE WHEN throttle.expires<=now() THEN excluded.expires ELSE throttle.expires END RETURNING n`, hash(key), seconds).Scan(&n) == nil && n <= max
}
func (s *service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; font-src 'self'; worker-src 'self'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
	deny := func(code int) { http.Error(w, "unavailable", code) }
	if "https://"+r.Host != s.origin || r.URL.RawQuery != "" {
		deny(403)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/console/" {
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/console/ui.js" {
		h.Set("Content-Type", "text/javascript")
		w.Write(js)
		return
	}
	if r.Method != "POST" || r.URL.Path != "/console/api" || r.Header.Get("Origin") != s.origin || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Console") != "1" {
		deny(403)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip == "" || !s.limit(ctx, "ip:"+ip, 60, 60) {
		deny(429)
		return
	}
	var q struct {
		agentwire.Request
		Email, Password, Snapshot, Follow, Kind, Project, Name, Reviewer string
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF {
		deny(400)
		return
	}
	e := strings.ToLower(strings.TrimSpace(q.Email))
	h.Set("Content-Type", "application/json")
	ok := func() { io.WriteString(w, "{}") }
	if q.Op == "register" || q.Op == "reset" || q.Op == "login" {
		if len(e) > 254 || !emailRE.MatchString(e) {
			deny(400)
			return
		}
		if q.Op != "login" {
			if !s.limit(ctx, "mail:"+ip, 5, 600) || !s.limit(ctx, "mail:"+e, 1, 90) || !s.limit(ctx, "daily:"+e, 5, 86400) || !s.limit(ctx, "all-mail", 60, 3600) {
				ok()
				return
			}
			t := hex.EncodeToString(random(32))
			res, err := s.db.ExecContext(ctx, `INSERT INTO challenges SELECT $1,$2,$3,now()+interval '20 minutes' WHERE $3::boolean <> EXISTS(SELECT 1 FROM members WHERE email=$1) ON CONFLICT(email) DO UPDATE SET digest=excluded.digest,expires=excluded.expires,signup=excluded.signup`, e, hash(t), q.Op == "register")
			if err != nil {
				deny(503)
				return
			}
			if n, _ := res.RowsAffected(); n == 1 {
				go s.send(e, s.origin+"/console/#"+t)
			}
			ok()
			return
		}
		if !s.limit(ctx, "login:"+e, 8, 600) {
			deny(429)
			return
		}
	}
	if q.Op == "confirm" || q.Op == "login" {
		if len(q.Password) < 12 || len(q.Password) > 256 {
			deny(400)
			return
		}
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		default:
			deny(429)
			return
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		deny(503)
		return
	}
	defer tx.Rollback()
	finish := func() bool {
		if tx.Commit() != nil {
			deny(503)
			return false
		}
		return true
	}
	var id string
	cookie := func(value string, age int) {
		http.SetCookie(w, &http.Cookie{Name: "__Host-od", Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: age})
	}
	switch q.Op {
	case "confirm":
		var signup bool
		if !tokenRE.MatchString(q.Token) || tx.QueryRowContext(ctx, "DELETE FROM challenges WHERE digest=$1 AND expires>now() RETURNING email,signup", hash(q.Token)).Scan(&e, &signup) != nil {
			deny(401)
			return
		}
		salt := random(16)
		stmt := "UPDATE members SET credential_epoch=credential_epoch+1,salt=$2,verifier=$3 WHERE email=$1 RETURNING id"
		if signup {
			stmt = "INSERT INTO members(email,salt,verifier) VALUES($1,$2,$3) RETURNING id"
		}
		if tx.QueryRowContext(ctx, stmt, e, salt, derive(q.Password, salt)).Scan(&id) != nil {
			deny(409)
			return
		}
		if _, err = tx.ExecContext(ctx, "SELECT set_config('app.member',$1,true)", id); err != nil {
			deny(503)
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE od_tickets SET state='revoked',finished=now() WHERE member=$1 AND state='issued'", id); err != nil {
			deny(503)
			return
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE member=$1", id); err != nil {
			deny(503)
			return
		}
		if finish() {
			cookie("", -1)
			ok()
		}
	case "login":
		salt, want := make([]byte, 16), make([]byte, 32)
		err = tx.QueryRowContext(ctx, "SELECT id,salt,verifier FROM members WHERE email=$1 FOR UPDATE", e).Scan(&id, &salt, &want)
		if subtle.ConstantTimeCompare(derive(q.Password, salt), want) != 1 || err != nil {
			deny(401)
			return
		}
		t := hex.EncodeToString(random(32))
		if _, err = tx.ExecContext(ctx, "INSERT INTO sessions VALUES($1,$2,now()+interval '30 minutes')", hash(t), id); err != nil {
			deny(503)
			return
		}
		if finish() {
			cookie(t, 1800)
			ok()
		}
	case "enroll", "poll", "complete":
		if r.Header.Get("Cookie") != "" || q.Project != "" {
			bad(w)
			return
		}
		machine(ctx, w, tx, q.Request)
		return
	case "submit":
		if q.Project != "" || r.Header.Get("Cookie") != "" {
			deny(403)
			return
		}
		submit(ctx, w, tx, q.Token, q.Kind, q.Snapshot)
		return
	case "advice", "configure", "remember", "forget", "inbox", "device", "pair", "disconnect", "assign", "approve", "cancel", "plan", "issue", "tickets", "revoke", "projects", "create", "logout", "history", "diagnose", "clear":
		c, err := r.Cookie("__Host-od")
		if err != nil || !tokenRE.MatchString(c.Value) || tx.QueryRowContext(ctx, "SELECT member FROM sessions WHERE digest=$1 AND expires>now() FOR SHARE", hash(c.Value)).Scan(&id) != nil {
			deny(401)
			return
		}
		if q.Op == "logout" {
			if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE digest=$1", hash(c.Value)); err != nil {
				deny(503)
				return
			}
			if finish() {
				cookie("", -1)
				ok()
			}
			return
		}
		if _, err = tx.ExecContext(ctx, "SELECT set_config('app.member',$1,true)", id); err != nil {
			deny(503)
			return
		}
		switch q.Op {
		case "inbox", "device", "pair", "disconnect", "assign", "approve", "cancel", "plan":
			team(ctx, w, tx, id, q.Op, q.Project, q.Reviewer, q.Kind, q.Digest)
			return
		}
		if q.Op == "projects" || q.Op == "create" {
			if q.Op == "create" {
				if !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$").MatchString(q.Name) {
					deny(400)
					return
				}
				if _, err = tx.ExecContext(ctx, "SELECT id FROM members WHERE id=$1 FOR UPDATE", id); err != nil {
					deny(503)
					return
				}
				res, e := tx.ExecContext(ctx, "INSERT INTO od_projects(member,name) SELECT $1,$2 WHERE (SELECT count(*) FROM od_projects WHERE member=$1)<12 ON CONFLICT DO NOTHING", id, q.Name)
				if e != nil {
					deny(503)
					return
				}
				if n, _ := res.RowsAffected(); n != 1 {
					deny(409)
					return
				}
			}
			var list []byte
			if tx.QueryRowContext(ctx, "SELECT coalesce(json_agg(json_build_object('id',id,'name',name) ORDER BY name),'[]') FROM od_projects WHERE member=$1", id).Scan(&list) != nil {
				deny(503)
				return
			}
			if finish() {
				w.Write(list)
			}
			return
		}
		if q.Project != "" {
			var exists bool
			if len(q.Project) != 36 || tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM od_projects WHERE member=$1 AND id::text=$2)", id, q.Project).Scan(&exists) != nil || !exists {
				deny(403)
				return
			}
		}
		switch q.Op {
		case "advice", "configure", "remember", "forget":
			advice(ctx, w, tx, id, q.Project, q.Op, q.Kind)
			return
		}
		if q.Op == "issue" || q.Op == "tickets" || q.Op == "revoke" {
			ticketAction(ctx, w, tx, id, q.Project, q.Op, q.Kind)
			return
		}
		if q.Op == "clear" {
			_, err = tx.ExecContext(ctx, "DELETE FROM reports WHERE member=$1 AND coalesce(result->>'project','')=$2", id, q.Project)
		}
		if q.Op == "diagnose" {
			result, e := analyze(ctx, q.Kind, q.Snapshot, q.Follow)
			if e != nil {
				deny(422)
				return
			}
			b, _ := json.Marshal(result)
			if len(b) > 32768 {
				deny(413)
				return
			}
			if q.Kind != "" {
				b, _ = json.Marshal(map[string]any{"kind": q.Kind, "summary": result})
			}
			_, err = tx.ExecContext(ctx, "SELECT id FROM members WHERE id=$1 FOR UPDATE", id)
			if err == nil {
				_, err = tx.ExecContext(ctx, "INSERT INTO reports(member,result,created) VALUES($1,$2::jsonb||jsonb_build_object('project',$3::text),clock_timestamp())", id, string(b), q.Project)
			}
			if err == nil {
				_, err = tx.ExecContext(ctx, "DELETE FROM reports WHERE member=$1 AND ctid IN (SELECT ctid FROM reports WHERE member=$1 AND coalesce(result->>'project','')=$2 ORDER BY created DESC OFFSET 20)", id, q.Project)
			}
		}
		if err != nil {
			deny(503)
			return
		}
		var b []byte
		if tx.QueryRowContext(ctx, "SELECT coalesce(json_agg(result||jsonb_build_object('at',created) ORDER BY created DESC),'[]') FROM reports WHERE member=$1 AND coalesce(result->>'project','')=$2", id, q.Project).Scan(&b) != nil {
			deny(503)
			return
		}
		if finish() {
			w.Write(b)
		}
	default:
		deny(400)
	}
}

//go:embed ui.js
var js []byte

// The loopback proxy MUST overwrite X-OD-IP from a verified client address.
func fromProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(r.Header.Get("X-OD-IP"))
		if peer != "127.0.0.1" || len(r.Header.Values("X-OD-IP")) != 1 || ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			http.Error(w, "unavailable", 403)
			return
		}
		if ip.To4() == nil {
			ip = ip.Mask(net.CIDRMask(64, 128))
		}
		r.RemoteAddr = net.JoinHostPort(ip.String(), "1")
		next.ServeHTTP(w, r)
	})
}
func main() {
	var cfg struct{ DSN, Origin, SMTP, Sender, User, Password, Cert, Key string }
	if len(os.Args) != 2 {
		log.Fatal("config required")
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil || json.Unmarshal(b, &cfg) != nil || cfg.Origin != "https://app.opsmith.ru" || !emailRE.MatchString(cfg.Sender) || !strings.HasSuffix(cfg.Sender, "@opsmith.ru") || cfg.Password == "" || cfg.User == "" || cfg.DSN == "" {
		log.Fatal("invalid configuration")
	}
	host, port, err := net.SplitHostPort(cfg.SMTP)
	if err != nil || port != "465" {
		log.Fatal("implicit TLS required")
	}
	db, err := sql.Open("postgres", cfg.DSN)
	if err != nil {
		log.Fatal("database unavailable")
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	if !warmWindows(db) {
		log.Fatal("database pool startup failed")
	}
	var safe bool
	if db.QueryRow("SELECT NOT rolsuper AND NOT rolbypassrls AND pg_has_role(current_user,'od_web','usage') AND row_security_active('reports') FROM pg_roles WHERE rolname=current_user").Scan(&safe) != nil || !safe {
		log.Fatal("unsafe database role")
	}
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			for _, table := range []string{"sessions", "throttle", "challenges"} {
				if _, err := db.ExecContext(ctx, "DELETE FROM "+table+" WHERE expires<=now()"); err != nil {
					log.Print("expiry cleanup failed")
				}
			}
			cancel()
		}
	}()
	send := func(to, link string) {
		c, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", cfg.SMTP, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err != nil {
			log.Print("mail unavailable")
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(10 * time.Second))
		m, err := smtp.NewClient(c, host)
		if err != nil || m.Auth(smtp.PlainAuth("", cfg.User, cfg.Password, host)) != nil || m.Mail(cfg.Sender) != nil || m.Rcpt(to) != nil {
			log.Print("mail rejected")
			return
		}
		w, err := m.Data()
		if err != nil {
			return
		}
		if _, err = io.WriteString(w, "From: "+cfg.Sender+"\r\nTo: "+to+"\r\nSubject: OpenDevOps account\r\n\r\nSet your password within 20 minutes. Ignore if unsolicited.\r\n"+link+"\r\n"); err != nil || w.Close() != nil {
			log.Print("mail failed")
			return
		}
		m.Quit()
	}
	srv := http.Server{Addr: "127.0.0.1:9444", Handler: fromProxy(&service{db, cfg.Origin, send, make(chan struct{}, 2)}), ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	if srv.ListenAndServeTLS(cfg.Cert, cfg.Key) != nil {
		log.Fatal("listener stopped")
	}
}

// On Windows a cold burst can spend the full request deadline starting postgres
// processes. Open the bounded pool before accepting traffic.
func warmWindows(db *sql.DB) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	for i := 0; i < db.Stats().MaxOpenConnections; i++ {
		c, err := db.Conn(ctx)
		if err != nil {
			return false
		}
		defer c.Close()
	}
	return true
}
