package change

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type rolloutFixture struct {
	live     source.RolloutState
	writes   []source.RolloutState
	reads    int
	scenario string
}

func (*rolloutFixture) Evidence() string { return digest("isolated") }
func (d *rolloutFixture) Get(context.Context) (source.RolloutState, error) {
	d.reads++
	switch d.reads {
	case 2:
		if d.scenario == "stale" {
			d.live.Version = "changed"
		}
	case 3:
		d.live.Version = "controller-update"
		if d.scenario == "success" {
			d.live.Ready = true
		} else {
			d.live.Failed = true
		}
		if d.scenario == "lost-read" {
			return source.RolloutState{}, errors.New("cannot verify")
		}
	case 4:
		d.live.Version = "before-restore"
		switch d.scenario {
		case "new-deployment":
			d.live.UID = "other"
		case "new-generation":
			d.live.Generation++
		case "new-spec":
			d.live.SpecHash = digest("external-change")
		case "late-ready":
			d.live.Ready, d.live.Failed = true, false
		}
	}
	return d.live, nil
}
func (d *rolloutFixture) Set(_ context.Context, before source.RolloutState, to string) (source.RolloutState, error) {
	d.writes = append(d.writes, before)
	if before != d.live || d.scenario == "lost-write" || len(d.writes) == 2 && d.scenario == "lost-restore" {
		return source.RolloutState{}, errors.New("patch uncertain")
	}
	d.live.Generation++
	d.live.Image = to
	d.live.Version = "applied"
	d.live.Ready = len(d.writes) == 2
	d.live.Failed = false
	return d.live, nil
}

func TestRolloutApprovalAndConditionalRecovery(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		writes       int
	}{
		{"decline", "declined", 0}, {"stale", "stale", 0}, {"success", "verified", 1}, {"late-ready", "verified", 1},
		{"lost-write", "write_uncertain", 1}, {"lost-read", "verify_failed", 1},
		{"new-deployment", "rollback_skipped", 1}, {"new-generation", "rollback_skipped", 1}, {"new-spec", "rollback_skipped", 1},
		{"failed", "rolled_back", 2}, {"lost-restore", "rollback_uncertain", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := source.RolloutSpec{Name: "private-app", Namespace: "staging", Context: "lab", Kubeconfig: filepath.Join(dir, "config"), Container: "server",
				From: "example.org/demo@sha256:" + strings.Repeat("a", 64), To: "example.org/demo@sha256:" + strings.Repeat("b", 64)}
			d := &rolloutFixture{scenario: tc.name, live: source.RolloutState{UID: "uid", Version: "v1", Generation: 10, Image: s.From, Ready: true, SpecHash: digest("spec")}}
			r, err := runRollout(t.Context(), dir, s, d, func(_ context.Context, id string) string {
				if tc.name == "decline" {
					return "yes"
				}
				return id
			}, func(string) {})
			if r.Status != tc.status || (err == nil) != (r.Status == "verified") || len(d.writes) != tc.writes {
				t.Fatalf("status %s, writes %d, error %v", r.Status, len(d.writes), err)
			}
			if tc.writes == 2 && (d.writes[1].Version != "before-restore" || d.writes[1].Image != s.To) {
				t.Fatal("restore lacks current version precondition")
			}
			if r.Status == "rolled_back" && (d.live.Image != s.From || !d.live.Ready) {
				t.Fatal("prior revision not restored")
			}
			log, err := os.ReadFile(filepath.Join(dir, auditName))
			if err != nil || !strings.Contains(string(log), r.Status) || strings.Contains(string(log), s.From) {
				t.Fatal("incorrect audit trail")
			}
		})
	}
}
