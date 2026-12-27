package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/taskapi"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// Bind the encrypted runner identity to this exact private trust anchor and origin.
func runnerPin() ([]string, []byte) {
	cfg := strings.Fields(string(privateFile(os.Getenv("OD_LAB_PIN"))))
	if len(cfg) != 2 {
		return nil, nil
	}
	h, _, e := net.SplitHostPort(cfg[0])
	if e != nil || h != "127.0.0.1" {
		return nil, nil
	}
	cert := privateFile(cfg[1])
	if len(cert) == 0 {
		return nil, nil
	}
	return cfg, cert
}
func runnerAAD(aad []byte, host string, cert []byte) []byte {
	sum := sha256.Sum256(cert)
	return []byte(fmt.Sprintf("%s/%s/%x", aad, host, sum))
}

// The executor gets only a short-lived go/no-go response. Neither the
// long-lived broker credential nor the lease leaves this process.
func worker(db *sql.DB, key cipher.AEAD, aad []byte, in io.Reader, dispatch bool) bool {
	if os.Getenv("OD_LOCAL_LAB") != "disposable-only" {
		return false
	}
	cfg, cert := runnerPin()
	if len(cfg) != 2 {
		return false
	}
	h, _, e := net.SplitHostPort(cfg[0])
	if e != nil || h != "127.0.0.1" {
		return false
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(cert) {
		return false
	}
	client := http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, DisableKeepAlives: true}}
	origin := "https://" + cfg[0]
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	lines := bufio.NewScanner(io.LimitReader(in, 1200))
	if !lines.Scan() {
		return false
	}
	fields := strings.Fields(lines.Text())
	var expected *taskapi.LabChange
	if dispatch {
		expected = taskapi.DispatchPlan(lines.Bytes())
		if expected == nil {
			return false
		}
		plan, _ := json.Marshal(expected)
		rows, e := db.QueryContext(ctx, "SELECT job,binding FROM od.match_plan($1::jsonb)", string(plan))
		if e != nil {
			return false
		}
		defer rows.Close()
		var job, binding string
		if !rows.Next() || rows.Scan(&job, &binding) != nil || rows.Next() || rows.Err() != nil {
			return false
		}
		kind := expected.Adapter
		if kind == "" {
			kind = "kubernetes"
		}
		fields = []string{job, binding, expected.Snapshot, kind, expected.Operation}
	}
	if len(fields) != 5 || !regexp.MustCompile("^[0-9a-f]{32}$").MatchString(fields[0]) || !regexp.MustCompile("^[0-9a-f]{128}$").MatchString(fields[1]+fields[2]) || len(fields[1]) != 64 {
		return false
	}
	switch fields[3] {
	case "ssh":
		if !dispatch || fields[4] != "inspect" {
			return false
		}
	case "kubernetes", "helm", "compose", "terraform", "tofu", "ansible":
	default:
		return false
	}
	if fields[3] != "ssh" && fields[4] != "repair" && fields[4] != "rollback" {
		return false
	}
	var blob []byte
	if db.QueryRowContext(ctx, "SELECT od.for_job($1,$2,$3,$4,$5)", fields[0], fields[1], fields[2], fields[3], fields[4]).Scan(&blob) != nil {
		return false
	}
	token, e := key.Open(nil, nil, blob, runnerAAD(aad, cfg[0], cert))
	defer clear(token)
	if e != nil || !regexp.MustCompile("^[a-f0-9]{64}$").Match(token) {
		return false
	}
	res, e := client.Get(origin + "/epoch")
	if e != nil {
		return false
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 100))
	res.Body.Close()
	if e != nil || res.StatusCode != 200 {
		return false
	}
	epoch := strings.TrimSpace(string(b))
	post := func(op string, args []string) ([]byte, bool) {
		data, _ := json.Marshal(args)
		req, e := http.NewRequestWithContext(ctx, "POST", origin+"/v1/demo/"+op, bytes.NewReader(data))
		if e != nil {
			return nil, false
		}
		nonce := make([]byte, 16)
		rand.Read(nonce)
		req.Header.Set("Authorization", "Bearer "+string(token))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Request-ID", fmt.Sprintf("%s.%d.%s", epoch, time.Now().Unix(), hex.EncodeToString(nonce)))
		r, e := client.Do(req)
		if e != nil {
			return nil, false
		}
		defer r.Body.Close()
		data, e = io.ReadAll(io.LimitReader(r.Body, 8192))
		return data, e == nil && r.StatusCode == 200
	}
	data, ok := post("lab-take", fields[:3])
	var t struct {
		Lease    string
		Deadline time.Time
		Change   taskapi.LabChange
	}
	if !ok || json.Unmarshal(data, &t) != nil || t.Lease == "" || t.Change.Operation != fields[4] || t.Change.Snapshot != fields[2] {
		return false
	}
	if dispatch && t.Change != *expected {
		return false
	}
	if t.Change.Adapter == "" {
		t.Change.Adapter = "kubernetes"
	}
	if t.Change.Adapter != fields[3] || time.Until(t.Deadline) < 12*time.Second {
		return false
	}
	wait := 10 * time.Second
	if dispatch {
		wait = min(48*time.Second, time.Until(t.Deadline)-4*time.Second)
	}
	fmt.Println("authorized")
	result := make(chan string, 1)
	go func() {
		if lines.Scan() {
			result <- lines.Text()
		} else {
			result <- ""
		}
	}()
	finish := []string{fields[0], t.Lease, "uncertain", ""}
	select {
	case line := <-result:
		if regexp.MustCompile("^[a-f0-9]{64}$").MatchString(line) && time.Now().Before(t.Deadline) {
			finish[2] = "verified"
			if fields[4] == "inspect" {
				finish[2] = "inspected"
			}
			if fields[4] == "rollback" {
				finish[2] = "reverted"
			}
			finish[3] = line
		}
	case <-time.After(wait):
	}
	_, ok = post("lab-finish", finish)
	return ok && finish[2] != "uncertain"
}
