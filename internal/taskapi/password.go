package taskapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"golang.org/x/crypto/argon2"
)

// One private database and one TLS origin per project. Password users
// require independent, out-of-band membership approval.
type passwords struct {
	leaseSlot                                             chan struct{}
	roots                                                 *x509.CertPool
	Environment                                           string
	Memory                                                bool
	Models                                                map[string]modelProfile
	Legacy                                                map[string]string
	Peers                                                 map[string]string
	Lab                                                   bool
	rev                                                   int64
	failed                                                bool
	Tenant, Project, Database, SMTP, From, User, Password string
	Registration                                          bool
	db                                                    *sql.DB
	lease                                                 *sql.Conn
	slots                                                 chan struct{}
	send                                                  func(string, string) error
}

var mailbox = regexp.MustCompile("^[a-z0-9][a-z0-9._+-]{0,62}@[a-z0-9][a-z0-9.-]{0,180}[.][a-z]{2,24}$")

func (s *Server) enablePasswords(path string) error {
	if !s.tls || s.sso != nil || len(s.projects) != 1 || !filepath.IsAbs(path) {
		return invalid
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 16384 || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return invalid
	}
	f, e := os.Open(path)
	if e != nil {
		return invalid
	}
	defer f.Close()
	if actual, e := f.Stat(); e != nil || !os.SameFile(info, actual) {
		return invalid
	}
	p := &passwords{slots: make(chan struct{}, 2)}
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if d.Decode(p) != nil || d.Decode(new(any)) != io.EOF || !p.directory(s.host) || !projectName.MatchString(p.Tenant) || s.projects[p.Project] == nil || !mailbox.MatchString(p.From) || p.User == "" || p.Password == "" {
		return invalid
	}
	h, _, e := net.SplitHostPort(p.SMTP)
	if e != nil || h == "" {
		return invalid
	}
	u, e := url.Parse(p.Database)
	if e != nil || u.Scheme != "postgres" || u.Hostname() == "" || u.RawQuery != "sslmode=verify-full" || u.User == nil || len(u.Path) < 2 {
		return invalid
	}
	p.db, e = sql.Open("postgres", p.Database)
	if e != nil {
		return invalid
	}
	p.db.SetMaxOpenConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var ok bool
	if p.db.QueryRowContext(ctx, "SELECT version=5 AND environment=$3 AND NOT has_table_privilege('od.secrets','SELECT') AND NOT has_column_privilege('od.users','membership','UPDATE') AND NOT has_column_privilege('od.users','membership','INSERT') AND tenant=$1 AND project=$2 AND NOT has_column_privilege('od.users','allowed','UPDATE') AND NOT has_column_privilege('od.users','allowed','INSERT') FROM od.scope", p.Tenant, p.Project, p.Environment).Scan(&ok) != nil || !ok || !projectName.MatchString(p.Environment) {
		p.db.Close()
		return invalid
	}
	p.send = p.deliver
	b := s.projects[p.Project]
	b.review = true
	b.names["approver"] = "membership"
	if p.Lab && (p.Project != "demo" || p.Environment != "test" || p.Tenant != "local" || b.j == nil || b.names["runner"] != "lab-runner") {
		p.db.Close()
		return invalid
	}
	seen := map[string]bool{}
	if !p.validModels() {
		p.db.Close()
		return invalid
	}
	for actor, source := range p.Legacy {
		if !projectName.MatchString(actor) || !projectName.MatchString(source) || seen[source] {
			p.db.Close()
			return invalid
		}
		seen[source] = true
	}
	// One dedicated session owns the scope. Never silently reconnect this lease.
	p.leaseSlot = make(chan struct{}, 1)
	p.lease, e = p.db.Conn(ctx)
	if e != nil || p.lease.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(73008165)").Scan(&ok) != nil || !ok || !p.load(ctx, b) {
		p.close()
		return invalid
	}
	s.passwords = p
	return nil
}
func (p *passwords) close() {
	if p.lease != nil {
		p.lease.Close()
	}
	p.db.Close()
}
func (p *passwords) ready(ctx context.Context) bool {
	// Do not interleave QueryRow and Scan on the dedicated PostgreSQL session.
	select {
	case p.leaseSlot <- struct{}{}:
		defer func() { <-p.leaseSlot }()
	case <-ctx.Done():
		return false
	case <-time.After(time.Second):
		return false
	}
	if ctx.Err() != nil {
		return false
	}
	// A disconnected browser must not cancel the broker lease.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var ok bool
	return p.lease != nil && p.lease.QueryRowContext(ctx, "SELECT version=5 AND tenant=$1 AND project=$2 AND environment=$3 FROM od.scope", p.Tenant, p.Project, p.Environment).Scan(&ok) == nil && ok
}
func (p *passwords) deliver(to, link string) error {
	host, _, _ := net.SplitHostPort(p.SMTP)
	c, e := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", p.SMTP, &tls.Config{RootCAs: p.roots, ServerName: host, MinVersion: tls.VersionTLS12})
	if e != nil {
		return invalid
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	client, e := smtp.NewClient(c, host)
	if e != nil {
		return invalid
	}
	defer client.Close()
	if client.Auth(smtp.PlainAuth("", p.User, p.Password, host)) != nil || client.Mail(p.From) != nil || client.Rcpt(to) != nil {
		return invalid
	}
	w, e := client.Data()
	if e != nil {
		return invalid
	}
	if _, e = io.WriteString(w, "From: "+p.From+"\r\nTo: "+to+"\r\nSubject: OpenDevOps account request\r\n\r\nOpen within 15 minutes only if requested:\r\n"+link+"\r\n"); e != nil {
		return invalid
	}
	return w.Close()
}
func (p *passwords) limit(ctx context.Context, key string, max int) bool {
	var n int
	return p.db.QueryRowContext(ctx, `INSERT INTO od.limits(bucket) VALUES($1) ON CONFLICT(bucket) DO UPDATE SET attempts=CASE WHEN od.limits.start_at < now()-interval '10 minutes' THEN 1 ELSE least(1000,od.limits.attempts+1) END,start_at=CASE WHEN od.limits.start_at < now()-interval '10 minutes' THEN now() ELSE od.limits.start_at END RETURNING attempts`, digest(key)).Scan(&n) == nil && n <= max
}
func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
}
func (p *passwords) issue(ctx context.Context, email, op, origin string) {
	if op == "register" && !p.Registration {
		var ok bool
		if p.db.QueryRowContext(ctx, "SELECT expires>now() FROM od.invites WHERE email=$1", email).Scan(&ok) != nil || !ok {
			return
		}
	}
	raw := make([]byte, 32)
	rand.Read(raw)
	token := hex.EncodeToString(raw)
	var ok bool
	e := p.db.QueryRowContext(ctx, `INSERT INTO od.links(email,hash,purpose) SELECT $1,$2,$3 WHERE EXISTS(SELECT 1 FROM od.users WHERE email=$1)=($3::text='reset') ON CONFLICT(email) DO UPDATE SET hash=excluded.hash,purpose=excluded.purpose,issued=now() WHERE od.links.issued<now()-interval '90 seconds' RETURNING true`, email, digest(token), op).Scan(&ok)
	if e == nil && ok && p.send(email, origin+"/#confirm="+token) != nil {
		_, _ = p.db.ExecContext(ctx, "DELETE FROM od.links WHERE hash=$1", digest(token))
	}
}
func (p *passwords) confirm(ctx context.Context, token, password string) bool {
	if len(token) != 64 || len(password) < 15 || len(password) > 256 {
		return false
	}
	tx, e := p.db.BeginTx(ctx, nil)
	if e != nil {
		return false
	}
	defer tx.Rollback()
	var email, op string
	if tx.QueryRowContext(ctx, "DELETE FROM od.links WHERE hash=$1 AND issued>now()-interval '15 minutes' RETURNING email,purpose", digest(token)).Scan(&email, &op) != nil {
		return false
	}
	if op == "register" {
		res, e := tx.ExecContext(ctx, "DELETE FROM od.invites WHERE email=$1 AND expires>now()", email)
		if e != nil {
			return false
		}
		n, e := res.RowsAffected()
		if e != nil || n == 0 && !p.Registration {
			return false
		}
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	q := "INSERT INTO od.users(email,salt,verifier) VALUES($1,$2,$3)"
	if op == "reset" {
		q = "UPDATE od.users SET salt=$2,verifier=$3 WHERE email=$1"
	}
	res, e := tx.ExecContext(ctx, q, email, salt, derive(password, salt))
	if e != nil {
		return false
	}
	n, e := res.RowsAffected()
	return e == nil && n == 1 && tx.Commit() == nil
}
func (p *passwords) valid(a *account) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var ok bool
	return p.db.QueryRowContext(ctx, "SELECT allowed AND epoch=$2 AND actor=$3 AND membership=$4 AND (membership='admin' OR NOT (SELECT paused FROM od.scope)) FROM od.users WHERE email=$1", a.email, a.epoch, a.principal, a.role).Scan(&ok) == nil && ok
}
func (s *Server) passwordRequest(w http.ResponseWriter, r *http.Request) {
	p := s.passwords
	if r.Method != "POST" || r.Header.Get("Origin") != "https://"+s.host || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-OD-Intent") != "account" {
		w.WriteHeader(403)
		return
	}
	var v struct{ Action, Email, Password, Token string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	v.Email = strings.ToLower(strings.TrimSpace(v.Email))
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	select {
	case p.slots <- struct{}{}:
	default:
		w.WriteHeader(429)
		return
	}
	async := false
	defer func() {
		if !async {
			<-p.slots
		}
	}()
	if !p.limit(ctx, "ip:"+ip, 40) {
		w.WriteHeader(429)
		return
	}
	if v.Action == "confirm" {
		if !p.confirm(ctx, v.Token, v.Password) {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(204)
		return
	}
	if v.Action != "login" && v.Action != "reset" && v.Action != "register" {
		w.WriteHeader(400)
		return
	}
	if !mailbox.MatchString(v.Email) || strings.Contains(v.Email, "..") {
		w.WriteHeader(400)
		return
	}
	if !p.limit(ctx, v.Action+":"+v.Email, 6) {
		w.WriteHeader(429)
		return
	}
	switch v.Action {
	case "register", "reset":

		origin := "https://" + s.host
		async = true
		go func() {
			defer func() { <-p.slots }()
			c, stop := context.WithTimeout(context.Background(), 12*time.Second)
			defer stop()
			p.issue(c, v.Email, v.Action, origin)
		}()
		w.WriteHeader(202)
	case "login":
		salt, check := make([]byte, 16), make([]byte, 32)
		var epoch int64
		var role, actor string
		var allowed bool
		e := p.db.QueryRowContext(ctx, "SELECT salt,verifier,epoch,allowed,membership,actor FROM od.users WHERE email=$1", v.Email).Scan(&salt, &check, &epoch, &allowed, &role, &actor)
		if subtle.ConstantTimeCompare(derive(v.Password, salt), check) != 1 || e != nil || !allowed || !projectName.MatchString(actor) || (role != "viewer" && role != "operator" && role != "approver" && role != "admin") {
			w.WriteHeader(403)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		project := s.projects[p.Project]
		if project.revoked {
			w.WriteHeader(403)
			return
		}
		if s.sessions == nil {
			s.sessions = map[string]panelSession{}
		}
		for k, x := range s.sessions {
			if !s.now().Before(x.expires) || x.owner.email == v.Email {
				delete(s.sessions, k)
			}
		}
		if len(s.sessions) >= 1024 {
			w.WriteHeader(429)
			return
		}
		key := randomID() + randomID()
		a := &account{email: v.Email, epoch: epoch, p: project, role: role, principal: actor, seen: map[string]time.Time{}}
		s.sessions[digest(key)] = panelSession{a, s.now().Add(15 * time.Minute)}
		http.SetCookie(w, &http.Cookie{Name: "__Host-od-session", Value: key, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 900})
		w.WriteHeader(204)
	default:
		w.WriteHeader(400)
	}
}
