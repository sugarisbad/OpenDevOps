package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

func testDevice(t *testing.T, s *httptest.Server, a, b, project string, db *sql.DB) {
	t.Helper()
	post := func(user, op, kind, reviewer, digest string, expected int) map[string]any {
		t.Helper()
		data, _ := json.Marshal(map[string]string{"op": op, "project": project, "kind": kind, "reviewer": reviewer, "digest": digest})
		req, _ := http.NewRequest("POST", s.URL+"/console/api", bytes.NewReader(data))
		req.AddCookie(&http.Cookie{Name: "__Host-od", Value: user})
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", s.URL)
		req.Header.Set("X-Console", "1")
		r, e := s.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		if r.StatusCode != expected {
			t.Fatalf("%s got %d expected %d", op, r.StatusCode, expected)
		}
		var v map[string]any
		if expected == 200 && json.NewDecoder(r.Body).Decode(&v) != nil {
			t.Fatal("bad response")
		}
		return v
	}
	if _, e := db.Exec("DELETE FROM throttle"); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	_, key, _ := ed25519.GenerateKey(nil)
	runner := agentwire.Client{HTTP: s.Client(), Origin: s.URL, Key: key}
	reviewer := post(b, "inbox", "", "", "", 200)["id"].(string)
	post(b, "pair", "", "", "", 403)
	code := post(a, "pair", "", "", "", 200)["code"].(string)
	if e := runner.Enroll(ctx, code); e != nil || runner.Project != project {
		t.Fatal("enrollment", e)
	}
	if runner.Enroll(ctx, code) == nil {
		t.Fatal("replay")
	}
	post(a, "assign", "", reviewer, "", 200)
	post(b, "plan", "platform", "", "", 403)
	post(a, "plan", "exec", "", "", 403)
	plan := func() string {
		post(a, "plan", "platform", "", "", 200)
		inbox := post(b, "inbox", "", "", "", 200)["requests"].([]any)
		return inbox[0].(map[string]any)["job"].(map[string]any)["Digest"].(string)
	}
	digest := plan()
	post(a, "approve", "", "", digest, 403)
	post(b, "approve", "", "", "bad", 403)
	if done, e := runner.Once(ctx, false); done || e != nil {
		t.Fatal("unapproved claim")
	}
	post(b, "approve", "", "", digest, 200)
	post(b, "approve", "", "", digest, 403)
	post(a, "cancel", "", "", digest, 200)
	if done, e := runner.Once(ctx, false); done || e != nil {
		t.Fatal("cancel")
	}
	digest = plan()
	post(b, "approve", "", "", digest, 200)
	if done, e := runner.Once(ctx, false); !done || e != nil {
		t.Fatal("end to end", e)
	}
	if done, e := runner.Once(ctx, false); done || e != nil {
		t.Fatal("duplicate")
	}
	job := post(a, "device", "", "", "", 200)["job"].(map[string]any)
	if job["State"] != "reported" || job["Result"] == "" {
		t.Fatal("missing report")
	}
	post(b, "device", "", "", "", 403)
	post(a, "disconnect", "", "", "", 200)
	if _, e := runner.Once(ctx, false); e == nil {
		t.Fatal("revocation")
	}
	code = post(a, "pair", "", "", "", 200)["code"].(string)
	if _, e := db.Exec("UPDATE od_links SET expires=now()"); e != nil {
		t.Fatal(e)
	}
	if runner.Enroll(ctx, code) == nil {
		t.Fatal("expired")
	}
	if _, e := db.Exec("DELETE FROM throttle"); e != nil {
		t.Fatal(e)
	}
	// Bounded concurrent tenant reads. A foreign project must never return rows.
	start := time.Now()
	var wg sync.WaitGroup
	bad := make(chan bool, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req, _ := http.NewRequest("POST", s.URL+"/console/api", bytes.NewBufferString(fmt.Sprintf(`{"op":"history","project":"%s"}`, project)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", s.URL)
			req.Header.Set("X-Console", "1")
			req.AddCookie(&http.Cookie{Name: "__Host-od", Value: []string{a, b}[i%2]})
			res, e := s.Client().Do(req)
			if e != nil {
				bad <- true
				return
			}
			defer res.Body.Close()
			io.Copy(io.Discard, res.Body)
			if res.StatusCode != []int{200, 403}[i%2] {
				bad <- true
			}
		}(i)
	}
	wg.Wait()
	t.Log("24 concurrent scoped requests", time.Since(start), "wrong outcomes", len(bad))
	if len(bad) != 0 {
		t.Fatal("scope or capacity failure")
	}
	if _, e := db.Exec("DELETE FROM throttle"); e != nil {
		t.Fatal(e)
	}
}

func fixtureCollector(s *httptest.Server, mail string, stop chan struct{}) {
	_, key, _ := ed25519.GenerateKey(nil)
	runner := agentwire.Client{HTTP: s.Client(), Origin: s.URL, Key: key}
	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if runner.Project == "" {
				b, e := os.ReadFile(mail + ".pair")
				if e != nil || len(b) != 64 {
					continue
				}
				if runner.Enroll(context.Background(), string(b)) != nil {
					return
				}
				os.WriteFile(mail+".joined", nil, 0600)
				continue
			}
			done, e := runner.Once(context.Background(), false)
			if e != nil {
				return
			}
			if done {
				os.WriteFile(mail+".done", nil, 0600)
				return
			}
		}
	}
}
