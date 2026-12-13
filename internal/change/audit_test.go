package change

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func sampleAuditEvent() Event {
	return Event{
		Time:   time.Date(2026, 12, 13, 1, 2, 3, 123456789, time.UTC),
		PlanID: strings.Repeat("0123456789abcdef", 4),
		Stage:  "prepared",
		From:   1,
		To:     100,
	}
}

func TestAuditAppendRedactedLines(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private-config")
	path := filepath.Join(dir, "changes.jsonl")
	stages := []string{
		"prepared", "declined", "expired", "approved", "stale", "read_failed",
		"write_started", "write_uncertain", "applied", "verified", "verify_failed",
		"rollback_started", "rolled_back", "rollback_uncertain", "rollback_skipped", "cancelled",
	}
	e := sampleAuditEvent()
	for _, batch := range [][]string{stages[:1], stages[1:]} {
		a, err := OpenAudit(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, stage := range batch {
			e.Stage = stage
			if err := a.Record(e); err != nil {
				a.Close()
				t.Fatalf("record %s: %v", e.Stage, err)
			}
		}
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		for name, mode := range map[string]os.FileMode{dir: 0700, path: 0600} {
			info, err := os.Stat(name)
			if err != nil || info.Mode().Perm() != mode {
				t.Fatalf("expected permissions %o on %s: %v", mode, name, err)
			}
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) != len(stages)+1 || lines[len(stages)] != "" {
		t.Fatal("expected one newline-terminated record per event across opens")
	}
	for i, stage := range stages {
		want := map[string]any{
			"time": "2026-12-13T01:02:03.123456789Z", "plan_id": e.PlanID,
			"stage": stage, "from": float64(1), "to": float64(100), "operation": "scale-deployment",
		}
		var got map[string]any
		if len(lines[i])+1 > 256 || json.Unmarshal([]byte(lines[i]), &got) != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("unexpected audit line for %s: %q", stage, lines[i])
		}
	}
}

func TestAuditRejectsInvalidEventsWithoutDisclosure(t *testing.T) {
	dir := t.TempDir()
	a, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Event){
		"missing time":   func(e *Event) { e.Time = time.Time{} },
		"non UTC":        func(e *Event) { e.Time = e.Time.In(time.FixedZone("private", 3600)) },
		"invalid year":   func(e *Event) { e.Time = e.Time.AddDate(10000, 0, 0) },
		"short ID":       func(e *Event) { e.PlanID = e.PlanID[:63] },
		"long ID":        func(e *Event) { e.PlanID += "0" },
		"uppercase ID":   func(e *Event) { e.PlanID = strings.ToUpper(e.PlanID) },
		"non hex ID":     func(e *Event) { e.PlanID = "private" + e.PlanID[7:] },
		"unknown":        func(e *Event) { e.Stage = "failed" },
		"unknown engine": func(e *Event) { e.Engine = "private" },
		"missing engine": func(e *Event) { e.Stage = "engine_started" },
		"extra line":     func(e *Event) { e.Stage = "approved\nprivate" },
		"from low":       func(e *Event) { e.From = 0 },
		"from high":      func(e *Event) { e.From = 101 },
		"to low":         func(e *Event) { e.To = -1 },
		"to high":        func(e *Event) { e.To = 101 },
	} {
		e := sampleAuditEvent()
		change(&e)
		if err := a.Record(e); err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), e.PlanID) {
			t.Errorf("%s: event accepted or disclosed", name)
		}
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Record(sampleAuditEvent()); err == nil || strings.Contains(err.Error(), dir) {
		t.Fatal("write to closed audit succeeded or disclosed its path")
	}
	if info, err := os.Stat(filepath.Join(dir, "changes.jsonl")); err != nil || info.Size() != 0 {
		t.Fatal("rejected events should leave the file empty")
	}
}

func requireAuditOpenFailure(t *testing.T, dir string) {
	t.Helper()
	a, err := OpenAudit(dir)
	if a != nil {
		a.Close()
		t.Fatal("opened unsafe audit log")
	}
	if err == nil || strings.Contains(err.Error(), dir) {
		t.Fatal("expected a safe audit open error")
	}
}

func TestAuditRejectsUnsafePaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	requireAuditOpenFailure(t, "private-relative-dir")
	if err := os.Mkdir(filepath.Join(dir, "changes.jsonl"), 0700); err != nil {
		t.Fatal(err)
	}
	requireAuditOpenFailure(t, dir)
}

func TestAuditRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private-target")
	if err := os.WriteFile(outside, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "changes.jsonl")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	requireAuditOpenFailure(t, dir)
	if data, err := os.ReadFile(outside); err != nil || string(data) != "original" {
		t.Fatal("symlink target changed")
	}
}

func TestAuditRejectsSharedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions only")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "changes.jsonl")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	requireAuditOpenFailure(t, dir)
}
