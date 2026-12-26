package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegionalCheckpointCLI(t *testing.T) {
	isolatedConfig(t)
	f := filepath.Join(t.TempDir(), "task.json")
	snapshot := "../../examples/cloud/ru-release.json"
	run := func(input, op, file string, exit int) (string, string) {
		return compatRun(t, []string{"chat", "--provider", "offline", "--agent", "--regional-snapshot", file, op, f, "private-question"}, input, exit)
	}
	_, prompt := run("yes\n", "--regional-pause", snapshot, 0)
	if !strings.Contains(prompt, "Task state: paused") {
		t.Fatal(prompt)
	}
	data, e := os.ReadFile(f)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"private-question", "registry.example", "192.0.2.1", "gitflic", "approval", "demo", "sha256:"} {
		if strings.Contains(string(data), v) {
			t.Fatal("private data in task")
		}
	}
	run("yes\n", "--regional-pause", snapshot, 2)
	run("no\n", "--regional-resume", snapshot, 2)
	run("yes\n", "--regional-resume", "../../examples/cloud/ru-selectel.json", 2)
	_, prompt = run("yes\n", "--regional-resume", snapshot, 0)
	if !strings.Contains(prompt, "evidence unchanged") || !strings.Contains(prompt, "Task state: completed") {
		t.Fatal(prompt)
	}
	b, e := os.ReadFile(snapshot)
	if e != nil {
		t.Fatal(e)
	}
	changed := releaseFile(t, strings.ReplaceAll(string(b), "failed", "success"))
	_, prompt = run("yes\n", "--regional-resume", changed, 0)
	if !strings.Contains(prompt, "evidence changed") {
		t.Fatal(prompt)
	}
	var p releaseCheckpoint
	if json.Unmarshal(data, &p) != nil {
		t.Fatal("checkpoint format")
	}
	p.Recorded = time.Now().Add(-2 * time.Hour)
	data, _ = json.Marshal(p)
	if e = os.WriteFile(f, data, 0600); e != nil {
		t.Fatal(e)
	}
	run("yes\n", "--regional-resume", snapshot, 2)
}
func TestRegionalBudget(t *testing.T) {
	o := releaseOptions{calls: 4, outputTokens: 3600, spend: -1}
	if !o.canRequest(3) || o.canRequest(4) {
		t.Fatal("call bound")
	}
	o.outputTokens = 1799
	if o.canRequest(1) || !o.canRequest(0) {
		t.Fatal("output bound")
	}
	o.outputTokens = 3600
	o.spend = 100
	o.perCall = 40
	if o.canRequest(2) || !o.canRequest(1) {
		t.Fatal("cost bound")
	}
	o.spend = 0
	if o.canRequest(0) {
		t.Fatal("zero budget")
	}
	isolatedConfig(t)
	out, p := compatRun(t, []string{"chat", "--provider", "openai", "--agent", "--regional-snapshot", "../../examples/cloud/ru-release.json", "--regional-max-micros", "0", "investigate"}, "yes\n", 2)
	if !strings.Contains(p, "budget exhausted") || !strings.Contains(out, "image_pull_failed") {
		t.Fatal(out, p)
	}
}
