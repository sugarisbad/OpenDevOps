package change

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type fakePlatform struct {
	live           map[int]source.PlatformRecord
	created        []int
	failWait, lost int
}

func (*fakePlatform) Scope() string                 { return "fixture-namespace-uid" }
func (*fakePlatform) Evidence() string              { return digest("fixture") }
func (*fakePlatform) Recheck(context.Context) error { return nil }
func (d *fakePlatform) Read(_ context.Context, i int, _ string) (source.PlatformRecord, error) {
	return d.live[i], nil
}
func (d *fakePlatform) Create(_ context.Context, i int, owner string) (source.PlatformRecord, error) {
	d.created = append(d.created, i)
	if _, exists := d.live[i]; exists {
		return source.PlatformRecord{}, errors.New("already exists")
	}
	d.live[i] = source.PlatformRecord{UID: fmt.Sprint("uid-", i), SpecHash: digest(owner)}
	if i == d.lost {
		return source.PlatformRecord{}, errors.New("lost response")
	}
	return d.live[i], nil
}
func (d *fakePlatform) Wait(_ context.Context, i int, _ string, want source.PlatformRecord) error {
	if i == d.failWait || d.live[i] != want {
		return errors.New("unavailable")
	}
	return nil
}

func TestPlatformGuardedRecovery(t *testing.T) {
	dir := t.TempDir()
	s := source.PlatformSpec{Name: "private-app", Namespace: "staging", Context: "lab", Kubeconfig: filepath.Join(dir, "config"),
		Port: 8080, Replicas: 1, Image: "registry.example.org/private@sha256:" + strings.Repeat("a", 64),
		Database: "postgres", DBSecret: "db-login", StorageGiB: 10, SnapshotClass: "csi"}
	d := &fakePlatform{live: map[int]source.PlatformRecord{}, failWait: 2, lost: 1}
	approve := func(_ context.Context, id string) string { return id }
	r := platformRunner{d, approve, func(string) {}}
	run := func(want string) PlatformResult {
		t.Helper()
		result, err := runStack(t.Context(), dir, r, s)
		if result.Status != want || (err == nil) != (want == "verified") {
			t.Fatalf("expected %s, got %+v: %v", want, result, err)
		}
		return result
	}
	r.confirm = func(context.Context, string) string { return "yes" }
	run("declined")
	r.confirm = func(_ context.Context, id string) string {
		d.live[4] = source.PlatformRecord{UID: "racing-deployment"}
		return id
	}
	run("stale")
	run("read_failed")
	if len(d.created) != 0 {
		t.Fatal("wrote with an unapproved or stale plan")
	}
	delete(d.live, 4)
	r.confirm = approve
	first := run("write_uncertain")
	if first.Completed != 1 {
		t.Fatal(first)
	}
	r.confirm = func(context.Context, string) string { return first.PlanID }
	run("declined")
	r.confirm = approve
	run("verify_failed")
	if !slices.Equal(d.created, []int{0, 1, 2}) {
		t.Fatal("created app or backup before database readiness", d.created)
	}
	d.failWait = -1
	if run("verified").Completed != 6 {
		t.Fatal("incomplete platform")
	}
	run("verified")
	s.StorageGiB++
	run("invalid")
	s.StorageGiB--
	d.live[0] = source.PlatformRecord{UID: "replacement", SpecHash: d.live[0].SpecHash}
	run("read_failed")
	if !slices.Equal(d.created, []int{0, 1, 2, 3, 4, 5}) {
		t.Fatal("duplicate or unapproved write", d.created)
	}
	if err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		for _, value := range []string{s.Name, s.Image, s.Namespace, s.DBSecret, s.Kubeconfig} {
			if strings.Contains(string(data), value) {
				t.Fatal("unexpected local input in platform audit or state")
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestObserveResumeRequiresSameReceiverAndConfig(t *testing.T) {
	dir := t.TempDir()
	s := source.ObserveSpec{Kubeconfig: filepath.Join(dir, "config"), Context: "kind", Namespace: "lab", Name: "demo",
		AdminSecret: "admin-auth", TelegramSecret: "message-auth", TelegramChatID: -2307819}
	d := &fakePlatform{live: map[int]source.PlatformRecord{}, failWait: -1, lost: 0}
	approvals := 0
	r := platformRunner{d, func(_ context.Context, id string) string { approvals++; return id }, func(string) {}}
	check := func(want string, approved, written int) {
		t.Helper()
		result, err := runStack(t.Context(), dir, r, s)
		if result.Status != want || (err == nil) != (want == "verified") || approvals != approved || len(d.created) != written {
			t.Fatalf("want %s, got %+v: %v, approvals %d writes %v", want, result, err, approvals, d.created)
		}
	}
	check("write_uncertain", 1, 1)
	s.TelegramChatID++
	check("invalid", 1, 1)
	s.TelegramChatID--
	d.failWait = 4
	check("verify_failed", 2, 9)
	d.failWait = -1
	check("verified", 3, 9)
	d.live[0] = source.PlatformRecord{UID: d.live[0].UID, SpecHash: digest("different-config")}
	check("read_failed", 3, 9)
	log, err := os.ReadFile(filepath.Join(dir, auditName))
	if err != nil || !strings.Contains(string(log), `"operation":"observe"`) || strings.Contains(string(log), "2307819") || strings.Contains(string(log), s.AdminSecret) {
		t.Fatal("unexpected observation audit", err)
	}
}
