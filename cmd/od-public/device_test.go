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
	"strings"
	"sync"
	"testing"
	"time"
)

func testDevice(t *testing.T, s *httptest.Server, a, b, project string, db *sql.DB) {
	t.Helper()
	post := func(user, op, kind, reviewer, digest string, expected int) map[string]any {
		t.Helper()
		sample := ""
		if op == "diagnose" {
			raw, err := os.ReadFile("../../examples/deployment.diff")
			if err != nil {
				t.Fatal(err)
			}
			sample = string(raw)
		}
		data, _ := json.Marshal(map[string]string{"snapshot": sample, "op": op, "project": project, "kind": kind, "reviewer": reviewer, "digest": digest})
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
		if op == "diagnose" || op == "clear" {
			return nil
		}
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
	{
		id := strings.Repeat("3", 64)
		runner.Targets = []agentwire.Target{{Alias: "demo", ID: id}}
		calls := 0
		runner.Probe = func(context.Context, agentwire.Target) string {
			calls++
			return "desired=1 updated=1 ready=1 available=1"
		}
		if done, e := runner.Once(ctx, false); done || e != nil {
			t.Fatal("inventory", e)
		}
		post(a, "plan", "watch-deployment", "", strings.Repeat("2", 64), 403)
		post(a, "plan", "watch-helm", "", id, 403)
		post(a, "plan", "watch-deployment", "", id, 200)
		d := post(b, "inbox", "", "", "", 200)["requests"].([]any)[0].(map[string]any)["job"].(map[string]any)["Digest"].(string)
		post(a, "approve", "", "", d, 403)
		post(b, "approve", "", "", d, 200)
		runner.Targets[0].ID = strings.Repeat("4", 64)
		if done, e := runner.Once(ctx, false); done || e != nil || calls != 0 {
			t.Fatal("target substitution", e)
		}
		runner.Targets[0].ID = id
		if done, e := runner.Once(ctx, false); !done || e != nil || calls != 1 {
			t.Fatal("probe", e)
		}
		if done, e := runner.Once(ctx, false); done || e != nil || calls != 1 {
			t.Fatal("replay", e)
		}
		runner.Probe = nil
	}
	post(b, "advice", "", "", "", 403)
	post(b, "forget", "", "", "", 403)
	post(a, "configure", "https://invalid", "", "", 403)
	if post(a, "advice", "", "", "", 200)["provider"] != "rules" {
		t.Fatal("default")
	}
	post(a, "configure", "qwen", "", "", 200)
	post(a, "plan", "ai-qwen", "", strings.Repeat("a", 64), 403)
	post(a, "configure", "rules", "", "", 200)
	if _, e := db.Exec("DELETE FROM throttle"); e != nil {
		t.Fatal(e)
	}
	post(a, "diagnose", "review", "", "", 200)
	opt := post(a, "configure", "qwen", "", "", 200)
	input := opt["digest"].(string)
	if input == "" {
		t.Fatal("missing rule IDs")
	}
	if len(post(a, "remember", "", "", "", 200)["memory"].([]any)) != 1 {
		t.Fatal("memory")
	}
	post(b, "remember", "", "", "", 403)
	if len(post(a, "forget", "", "", "", 200)["memory"].([]any)) != 0 {
		t.Fatal("erase")
	}
	post(a, "plan", "ai-qwen", "", input, 200)
	post(a, "configure", "rules", "", "", 200)
	if len(post(b, "inbox", "", "", "", 200)["requests"].([]any)) != 0 {
		t.Fatal("approval survived mode change")
	}
	if os.Getenv("OD_PILOT") == "yes" {
		post(a, "configure", "qwen", "", "", 200)
		post(a, "plan", "ai-qwen", "", input, 200)
		d := post(b, "inbox", "", "", "", 200)["requests"].([]any)[0].(map[string]any)["job"].(map[string]any)["Digest"].(string)
		post(a, "approve", "", "", d, 403)
		post(b, "approve", "", "", d, 200)
		if err := runner.Rank(ctx, "ai-qwen", input, false); err != nil {
			t.Fatal(err)
		}
		report := post(a, "device", "", "", "", 200)["job"].(map[string]any)["Result"].(string)
		t.Log("approved Qwen report", report)
		if report == "rules:unavailable" || report == "rules:timeout" {
			t.Fatal("pilot unavailable")
		}
		if runner.Rank(ctx, "ai-qwen", input, false) == nil {
			t.Fatal("replay")
		}
		post(a, "configure", "rules", "", "", 200)
	}
	post(a, "clear", "", "", "", 200)
	if _, e := db.Exec("DELETE FROM throttle"); e != nil {
		t.Fatal(e)
	}
	handoffLab(t, db, &runner, a, b, reviewer, post)
	ans, err := os.ReadFile("../../examples/ansible/failed.json")
	if err != nil {
		t.Fatal(err)
	}
	tf := `{"format_version":"1.0","resource_changes":[{"change":{"actions":["delete"]}}]}`
	for k, raw := range map[string]string{
		"deployment": `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"x","namespace":"test","uid":"abc","resourceVersion":"5","generation":2},"spec":{"replicas":3},"status":{"observedGeneration":2,"readyReplicas":1}}`,
		"helm":       `[{"name":"private-canary","namespace":"test","status":"failed"}]`,
		"compose":    `[{"Project":"private-canary","Service":"web","State":"running","Health":"unhealthy"}]`,
		"ansible":    string(ans), "terraform": tf, "opentofu": tf,
		"systemd": `[{"unit":"private-canary.service","active":"failed"}]`,
		"ci":      `[{"name":"private-canary","conclusion":"failure","status":"completed"}]`,
	} {
		if _, err = db.Exec("DELETE FROM throttle"); err != nil {
			t.Fatal(err)
		}
		runner.Input, err = agentwire.ParseSnapshot(k, []byte(raw))
		if err != nil {
			t.Fatal(k, err)
		}
		post(a, "plan", k, "", "../path", 403)
		post(a, "plan", k, "", runner.Input.Fingerprint(), 200)
		items := post(b, "inbox", "", "", "", 200)["requests"].([]any)
		digest = items[0].(map[string]any)["job"].(map[string]any)["Digest"].(string)
		post(b, "approve", "", "", digest, 200)
		if done, err := runner.Once(ctx, false); !done || err != nil {
			t.Fatal(k, err)
		}
		result := post(a, "device", "", "", "", 200)["job"].(map[string]any)["Result"].(string)
		if !agentwire.ValidSummary(k, result) || strings.Contains(result, "private-canary") {
			t.Fatal(k)
		}
		t.Log(k, result)
	}
	post(a, "plan", "ci", "", strings.Repeat("0", 64), 200)
	items := post(b, "inbox", "", "", "", 200)["requests"].([]any)
	digest = items[0].(map[string]any)["job"].(map[string]any)["Digest"].(string)
	post(b, "approve", "", "", digest, 200)
	if done, err := runner.Once(ctx, false); done || err == nil {
		t.Fatal("mismatched input accepted")
	}
	runner.Input = nil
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
			if _, err := os.Stat(mail + ".watch"); err == nil {
				runner.Targets = []agentwire.Target{{Alias: "shop", ID: strings.Repeat("3", 64)}}
				runner.Probe = func(context.Context, agentwire.Target) string { return "desired=1 updated=1 ready=1 available=1" }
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
