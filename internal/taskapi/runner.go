package taskapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v3/internal/config"
)

func Serve(ctx context.Context, addr, cert, key string, config io.Reader, out io.Writer) error {
	return ServeJournal(ctx, addr, cert, key, config, out, "", false)
}
func ServeJournal(ctx context.Context, addr, cert, key string, config io.Reader, out io.Writer, path string, create bool, roots ...string) error {
	host, _, err := net.SplitHostPort(addr)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || ip.IsUnspecified() || !ip.IsLoopback() && cert == "" || (cert == "") != (key == "") {
		return invalid
	}
	s, err := New(addr, cert != "", config)
	if err != nil {
		return err
	}
	if path != "" {
		j, e := s.attach(path, create)
		if e != nil {
			return invalid
		}
		defer func() { s.mu.Lock(); defer s.mu.Unlock(); j.close() }()
	} else if create {
		return invalid
	}
	if len(roots) > 0 && roots[0] != "" {
		if path == "" || !filepath.IsAbs(roots[0]) {
			return invalid
		}
		for _, p := range s.projects {
			p.buildRoot = roots[0]
		}
	}
	if len(roots) > 1 && roots[1] != "" {
		if err := s.enableSSO(roots[1]); err != nil {
			return err
		}
	}
	if file, ok := os.LookupEnv("OPENDEVOPS_IDENTITY_FILE"); ok {
		if s.enablePasswords(file) != nil {
			return invalid
		}
		defer s.passwords.db.Close()
	}
	if s.sso == nil {
		for _, a := range s.keys {
			if a.role == "admin" {
				return invalid
			}
		}
	}
	var pair tls.Certificate
	if cert != "" {
		pair, err = tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return invalid
		}
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return invalid
	}
	defer l.Close()
	s.host = l.Addr().String()
	server := http.Server{Handler: s, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}, ErrorLog: log.New(io.Discard, "", 0)}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			server.Close()
		case <-done:
		}
	}()
	scheme := "http"
	if cert != "" {
		scheme = "https"
	}
	io.WriteString(out, scheme+"://"+s.host+"\n")
	if cert != "" {
		server.TLSConfig.Certificates = []tls.Certificate{pair}
		err = server.ServeTLS(l, "", "")
	} else {
		err = server.Serve(l)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return invalid
}

func evaluate(kind string, b []byte) (string, int) {
	if kind == "iac-plan" && parseObject(b)["kind"] == "Deployment" {
		return "blocked", 1
	}
	if kind == "iac" || kind == "iac-plan" {
		r, e := analysis.ReviewSavedPlan(b)
		if e != nil {
			return "invalid", 0
		}
		if r.Blocked {
			return "blocked", r.Drift + r.Unexpected
		}
		return "clear", 0
	}
	if kind == "ansible" {
		r, e := analysis.ReviewRecap(b)
		if e != nil {
			return "invalid", 0
		}
		if r.Blocked {
			return "blocked", r.Failed + r.Unreachable + r.Missing
		}
		return "clear", 0
	}
	return "invalid", 0
}

// RunOnce consumes one locally supplied observation for one explicitly chosen
// action. No paths, credentials, executable code or input data arrive via API.
func RunOnce(ctx context.Context, base, project, kind, ca, token string, in io.Reader) (string, error) {
	return RunConfigured(ctx, base, project, kind, ca, token, in, "", "")
}

func RunConfigured(ctx context.Context, base, project, kind, ca, token string, in io.Reader, local, model string) (string, error) {
	return RunReviewed(ctx, base, project, kind, ca, token, in, local, model, false)
}
func RunReviewed(ctx context.Context, base, project, kind, ca, token string, in io.Reader, local, model string, review bool) (string, error) {
	return RunScoped(ctx, base, project, kind, ca, token, in, local, model, review, "", "")
}

// PlanFingerprint commits to a supplied state snapshot, not its freshness.
func PlanFingerprint(project, target, state string, b []byte) (string, error) {
	if !projectName.MatchString(project) || !projectName.MatchString(target) || !tokenPattern.MatchString(state) {
		return "", invalid
	}
	if _, err := analysis.ReviewSavedPlan(b); err != nil && planned(b) == nil {
		return "", invalid
	}
	return digest("iac-plan-v1/" + project + "/" + target + "/" + state + "/" + digest(string(b))), nil
}
func RunScoped(ctx context.Context, base, project, kind, ca, token string, in io.Reader, local, model string, review bool, target, state string) (string, error) {
	return RunBound(ctx, base, project, kind, ca, token, in, local, model, review, target, state, "")
}
func RunBound(ctx context.Context, base, project, kind, ca, token string, in io.Reader, local, model string, review bool, target, state, path string) (string, error) {
	if path != "" && (kind != "iac-plan" || !review || !matchSnapshot(path, state)) {
		return "", invalid
	}

	if kind == "triage" {
		if config.ValidateLocalURL(local) != nil || model == "" {
			return "", invalid
		}
	} else if local != "" || model != "" {
		return "", invalid
	}

	u, e := url.Parse(base)
	if e != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "" || !projectName.MatchString(project) || !action(kind) || !tokenPattern.MatchString(token) {
		return "", invalid
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || u.Port() == "" || u.Scheme != "https" && !(u.Scheme == "http" && ip.IsLoopback() && ca == "") {
		return "", invalid
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13}
	if ca != "" {
		pem, e := os.ReadFile(ca)
		cfg.RootCAs = x509.NewCertPool()
		if e != nil || !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return "", invalid
		}
	}
	b, e := io.ReadAll(io.LimitReader(in, 2097153))
	if e != nil || len(b) > 2097152 {
		return "", invalid
	}
	fingerprint := ""
	if kind == "iac-plan" {
		if !review {
			return "", invalid
		}
		fingerprint, e = PlanFingerprint(project, target, state, b)
		if e != nil {
			return "", invalid
		}
	} else if target != "" || state != "" {
		return "", invalid
	} else if review {
		fingerprint = digest(string(b))
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	tr := &http.Transport{TLSClientConfig: cfg, MaxResponseHeaderBytes: 8192}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get, e := http.NewRequestWithContext(ctx, "GET", base+"/epoch", nil)
	if e != nil {
		return "", invalid
	}
	res, e := client.Do(get)
	if e != nil {
		return "", invalid
	}
	boot, e := io.ReadAll(io.LimitReader(res.Body, 33))
	res.Body.Close()
	if e != nil || res.StatusCode != 200 || !opaque.Match(boot) {
		return "", invalid
	}
	post := func(op string, args ...string) ([]byte, int) {
		raw, _ := json.Marshal(args)
		req, err := http.NewRequestWithContext(ctx, "POST", base+"/v1/"+project+"/"+op, strings.NewReader(string(raw)))
		if err != nil {
			return nil, 0
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Request-ID", string(boot)+"."+strconv.FormatInt(time.Now().Unix(), 10)+"."+randomID())
		resp, e := client.Do(req)
		if e != nil {
			return nil, 0
		}
		defer resp.Body.Close()
		data, e := io.ReadAll(io.LimitReader(resp.Body, 1025))
		if e != nil || len(data) > 1024 {
			return nil, 0
		}
		return data, resp.StatusCode
	}
	args := []string{kind}
	if review {
		args = append(args, fingerprint)
	}
	if path != "" && !matchSnapshot(path, state) {
		return "", invalid
	}
	raw, status := post("claim", args...)
	if status == 204 {
		return "idle", nil
	}
	var job struct{ ID, Action, Lease string }
	if status != 200 || json.Unmarshal(raw, &job) != nil || !opaque.MatchString(job.ID) || !opaque.MatchString(job.Lease) || job.Action != kind {
		return "", invalid
	}
	result, count := evaluate(kind, b)
	value := strconv.Itoa(count)
	priority := ""
	if kind == "triage" {
		aiCtx, stop := context.WithTimeout(ctx, 10*time.Second)
		defer stop()
		var ids []string
		if len(b) <= 1024 && json.Unmarshal(b, &ids) == nil {
			v, err := advisor.RankRules(aiCtx, "local", "", local, model, ids, func(string) bool { return true })
			if err == nil && v.State == "advisory" {
				result = "advisory"
				value = v.Priority
				priority = v.Priority
			}
		}
	}
	raw, status = post("finish", job.ID, job.Lease, result, value)
	var ack Task
	if status != 200 || json.Unmarshal(raw, &ack) != nil || ack.ID != job.ID || ack.Action != kind || ack.State != result || ack.Findings != count || ack.Priority != priority {
		return "", invalid
	}
	return result, nil
}
