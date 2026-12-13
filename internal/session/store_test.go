package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

func storeHistory(now time.Time) []Entry {
	return []Entry{{At: now, Checks: []planner.Kind{planner.Pods}, Counts: map[string]int{"POD003": 1}}}
}

func saveForTest(t *testing.T, s Store, ttl time.Duration) Snapshot {
	t.Helper()
	snap, err := s.Save(storeHistory(s.now()), ttl)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestStorePrivateImmutableSnapshots(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 123, time.FixedZone("local", 3600))
	s := Store{Dir: filepath.Join(t.TempDir(), "sessions"), Now: func() time.Time { return now }}
	history := storeHistory(now.UTC())
	first, err := s.Save(history, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != Version || !ValidID(first.ID) || first.Created != now.UTC() || first.Expires != now.UTC().Add(time.Hour) {
		t.Fatal("incorrect snapshot metadata")
	}
	history[0].Checks[0] = planner.Git
	history[0].Counts["POD003"]++
	history[0].At = time.Time{}
	if !reflect.DeepEqual(first.History, storeHistory(now.UTC())) {
		t.Fatal("saved history aliases input")
	}
	second := saveForTest(t, s, time.Hour)
	if second.ID == first.ID {
		t.Fatal("reused snapshot ID")
	}
	path := filepath.Join(s.Dir, first.ID+".json")
	if runtime.GOOS != "windows" {
		for p, mode := range map[string]os.FileMode{s.Dir: 0700, path: 0600} {
			info, err := os.Lstat(p)
			if err != nil || info.Mode().Perm() != mode {
				t.Fatalf("expected mode %o on %s: %v", mode, p, err)
			}
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) >= 64<<10 || !json.Valid(data) {
		t.Fatalf("expected bounded JSON: %v", err)
	}
	first.History[0].Counts["POD003"] = 42
	got, err := s.Load(first.ID)
	if err != nil || !reflect.DeepEqual(got.History, storeHistory(now.UTC())) {
		t.Fatalf("saved snapshot changed: %v", err)
	}
	other := Store{Dir: filepath.Join(t.TempDir(), "sessions")}
	saveForTest(t, other, time.Hour)
	if _, err := other.Load(first.ID); err == nil {
		t.Fatal("read from a different store")
	}
}

func TestStoreLifetimeOrderingAndPrune(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	s := Store{Dir: filepath.Join(t.TempDir(), "sessions"), Now: func() time.Time { return now }}
	old := saveForTest(t, s, time.Hour)
	now = now.Add(time.Minute)
	newer := saveForTest(t, s, 30*24*time.Hour)
	now = old.Expires.Add(-time.Nanosecond)
	if got, err := s.List(); err != nil || !reflect.DeepEqual(got, []Snapshot{newer, old}) {
		t.Fatalf("expected both snapshots, newest first: %v, %v", got, err)
	}
	if _, err := s.Load(old.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Prune(); err != nil || n != 0 {
		t.Fatalf("premature prune: %d, %v", n, err)
	}
	now = old.Expires
	if _, err := s.Load(old.ID); err == nil {
		t.Fatal("accepted snapshot at expiration")
	}
	if got, err := s.List(); err != nil || !reflect.DeepEqual(got, []Snapshot{newer}) {
		t.Fatalf("expected only active snapshot: %v, %v", got, err)
	}
	if n, err := s.Prune(); err != nil || n != 1 {
		t.Fatalf("expected one pruned snapshot: %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, old.ID+".json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expired file still present")
	}
	if _, err := s.Load(newer.ID); err != nil {
		t.Fatal(err)
	}
	now = newer.Expires
	if err := s.Delete(newer.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(newer.ID); err == nil {
		t.Fatal("deleting absent snapshot succeeded")
	}
}

func TestStoreMissingDirectoryAndInvalidInput(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sessions")}
	if got, err := s.List(); err != nil || len(got) != 0 {
		t.Fatalf("list absent store: %v, %v", got, err)
	}
	if n, err := s.Prune(); err != nil || n != 0 {
		t.Fatalf("prune absent store: %d, %v", n, err)
	}
	for _, id := range []string{"1234567890abcdef", "../private", `..\private`, "1234567890ABCDEF"} {
		if _, err := s.Load(id); err == nil || strings.Contains(err.Error(), id) {
			t.Fatal("load succeeded or disclosed ID")
		}
		if err := s.Delete(id); err == nil || strings.Contains(err.Error(), id) {
			t.Fatal("delete succeeded or disclosed ID")
		}
	}
	for _, ttl := range []time.Duration{time.Hour - 1, 30*24*time.Hour + 1} {
		if _, err := s.Save(storeHistory(time.Now().UTC()), ttl); err == nil {
			t.Fatal("accepted invalid lifetime")
		}
	}
	if _, err := s.Save(nil, time.Hour); err == nil {
		t.Fatal("accepted empty history")
	}
	if _, err := os.Stat(s.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("read or rejected save created the store")
	}
	if err := os.WriteFile(s.Dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(); err == nil || strings.Contains(err.Error(), s.Dir) {
		t.Fatal("list ignored inaccessible store or disclosed path")
	}
	if _, err := s.Prune(); err == nil {
		t.Fatal("prune ignored inaccessible store")
	}
}

func TestStoreRejectsInvalidFilesWithoutPruning(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	s := Store{Dir: filepath.Join(t.TempDir(), "sessions"), Now: func() time.Time { return now }}
	snap := saveForTest(t, s, time.Hour)
	path := filepath.Join(s.Dir, snap.ID+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	valid := string(data)
	replace := func(old, new string) string { return strings.Replace(valid, old, new, 1) }
	for label, contents := range map[string]string{
		"malformed":       valid[:len(valid)-1],
		"unknown":         replace(`{`, `{"private":"secret",`),
		"nested field":    replace(`"at":`, `"private":"secret","at":`),
		"trailing JSON":   valid + `{}`,
		"trailing junk":   valid + `secret`,
		"future version":  replace(`"version":1`, `"version":2`),
		"old version":     replace(`"version":1`, `"version":0`),
		"wrong ID":        replace(snap.ID, "1234567890abcdef"),
		"invalid history": replace("POD003", "secret"),
		"unknown check":   replace(`"pods"`, `"change"`),
		"duplicate check": replace(`"pods"`, `"pods","pods"`),
		"negative count":  replace(`"POD003":1`, `"POD003":-1`),
		"size limit":      valid + strings.Repeat(" ", (64<<10)-len(valid)),
	} {
		t.Run(label, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
				t.Fatal(err)
			}
			now = snap.Created
			if _, err := s.Load(snap.ID); err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "secret") {
				t.Fatal("invalid snapshot accepted or disclosed")
			}
			if got, err := s.List(); err != nil || len(got) != 0 {
				t.Fatalf("expected invalid snapshot skipped: %v, %v", got, err)
			}
			now = snap.Expires
			if n, err := s.Prune(); err != nil || n != 0 {
				t.Fatalf("prune invalid snapshot: %d, %v", n, err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != contents {
				t.Fatal("invalid snapshot modified")
			}
		})
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	now = snap.Created.Add(-time.Nanosecond)
	if _, err := s.Load(snap.ID); err == nil {
		t.Fatal("accepted snapshot before creation")
	}
	if err := s.Delete(snap.ID); err != nil {
		t.Fatal(err)
	}
}

func TestStoreLeavesUnrelatedFilesAndDirectories(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sessions")}
	snap := saveForTest(t, s, time.Hour)
	path := filepath.Join(s.Dir, snap.ID+".json")
	backup := path + ".bak"
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(s.Dir, snap.ID+".JSON")
	if err := os.Rename(backup, other); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(snap.ID); err == nil {
		t.Fatal("loaded unrelated file with uppercase extension")
	}
	if err := s.Delete(snap.ID); err == nil {
		t.Fatal("deleted unrelated file with uppercase extension")
	}
	if err := os.Rename(other, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(snap.ID); err == nil {
		t.Fatal("deleted directory")
	}
	s.Now = func() time.Time { return snap.Expires }
	if n, err := s.Prune(); err != nil || n != 0 {
		t.Fatalf("prune unrelated files: %d, %v", n, err)
	}
	if files, err := os.ReadDir(s.Dir); err != nil || len(files) != 2 {
		t.Fatal("unrelated files changed")
	}
}

func TestStoreRejectsSymlinks(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sessions")}
	snap := saveForTest(t, s, time.Hour)
	path := filepath.Join(s.Dir, snap.ID+".json")
	target := filepath.Join(t.TempDir(), "original")
	if err := os.Rename(path, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := s.Load(snap.ID); err == nil {
		t.Fatal("loaded symlink")
	}
	if err := s.Delete(snap.ID); err == nil {
		t.Fatal("deleted symlink")
	}
	s.Now = func() time.Time { return snap.Expires }
	if n, err := s.Prune(); err != nil || n != 0 {
		t.Fatalf("prune symlink: %d, %v", n, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("symlink or target removed")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(s.Dir, link); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{link, filepath.Join(link, "nested")} {
		unsafe := Store{Dir: dir}
		if _, err := unsafe.Save(storeHistory(time.Now().UTC()), time.Hour); err == nil {
			t.Fatal("saved through symlink")
		}
	}
}

func TestStoreRejectsSharedPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions only")
	}
	s := Store{Dir: filepath.Join(t.TempDir(), "sessions")}
	snap := saveForTest(t, s, time.Hour)
	if err := os.Chmod(filepath.Join(s.Dir, snap.ID+".json"), 0640); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(snap.ID); err == nil {
		t.Fatal("loaded shared file")
	}
	if err := os.Chmod(s.Dir, 0750); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(snap.History, time.Hour); err == nil {
		t.Fatal("saved to shared directory")
	}
}
