package change

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

var pinRequest = FixRequest{Repo: ".", Base: "main", File: "Dockerfile", Line: 1, Digest: "sha256:" + strings.Repeat("a", 64), Destination: "example/project"}
var pinSnapshot = source.FixSnapshot{Commit: strings.Repeat("1", 40), Content: "FROM alpine:latest\nRUN echo private\n"}

type fakePublisher struct {
	t      *testing.T
	mode   string
	refs   source.FixRefs
	branch string
	reads  int
	writes []string
}

func (g *fakePublisher) Inspect(_ context.Context, repo, base, branch string) (source.FixRefs, error) {
	g.reads++
	if repo != pinRequest.Destination || base != "main" || !strings.HasPrefix(branch, "opendevops/pin-") || g.branch != "" && branch != g.branch {
		g.t.Fatal("wrong review scope")
	}
	g.branch = branch
	switch {
	case g.mode == "base drift" && g.reads == 2, g.mode == "late drift" && g.reads == 4:
		g.refs.Base = strings.Repeat("3", 40)
	case g.mode == "head drift" && g.reads == 3:
		g.refs.Head = strings.Repeat("4", 40)
	case g.mode == "repo drift" && g.reads == 2:
		g.refs.RepoID = "other"
	case g.mode == "ref drift" && g.reads == 3:
		g.refs.HeadID = "replaced"
	case g.mode == "read failure" && g.reads == 3:
		return source.FixRefs{}, errors.New("private")
	}
	return g.refs, nil
}

func (g *fakePublisher) CreateBranch(_ context.Context, repoID, branch, sha string) (string, error) {
	g.writes = append(g.writes, "branch")
	if repoID != "R" || branch != g.branch || sha != pinSnapshot.Commit || g.refs.Head != "" {
		g.t.Fatal("wrong new branch")
	}
	if g.mode == "collision" {
		return "", errors.New("private")
	}
	g.refs.Head = sha
	g.refs.HeadID = "REF"
	return g.refs.HeadID, nil
}

func (g *fakePublisher) CommitPin(_ context.Context, refID, expected, path, updated string) (string, error) {
	g.writes = append(g.writes, "commit")
	if refID != "REF" || expected != g.refs.Head || path != "Dockerfile" ||
		updated != "FROM alpine@"+pinRequest.Digest+"\nRUN echo private\n" {
		g.t.Fatal("unexpected commit")
	}
	if g.mode == "commit race" {
		return "", errors.New("private")
	}
	g.refs.Head = strings.Repeat("2", 40)
	return g.refs.Head, nil
}

func (g *fakePublisher) Draft(_ context.Context, repoID, base, branch, expected, head string) (int, error) {
	g.writes = append(g.writes, "draft")
	if repoID != "R" || base != "main" || branch != g.branch || expected != g.refs.Base || head != g.refs.Head {
		g.t.Fatal("unexpected draft")
	}
	if g.mode == "draft race" {
		return 0, errors.New("private")
	}
	return 42, nil
}

func pinRunner(g *fakePublisher) FixRunner {
	return FixRunner{
		GitHub:  g,
		read:    func(context.Context, string, string, string) (source.FixSnapshot, error) { return pinSnapshot, nil },
		test:    func(context.Context, string, string, string, string) error { return nil },
		Record:  func(FixEvent) error { return nil },
		Confirm: func(_ context.Context, p FixReview) string { return p.ID() },
	}
}

func TestFixPublication(t *testing.T) {
	for _, tc := range []struct {
		mode, status string
		writes       int
	}{
		{"ok", "draft_created", 3}, {"test failure", "test_failed", 0}, {"decline", "declined", 0},
		{"cancel", "cancelled", 0}, {"expire", "expired", 0}, {"changed approval", "declined", 0},
		{"base drift", "stale", 0}, {"local drift", "stale", 0}, {"repo drift", "stale", 0},
		{"collision", "branch_uncertain", 1}, {"head drift", "stale", 1}, {"read failure", "read_failed", 1},
		{"ref drift", "stale", 1},
		{"late drift", "stale", 2}, {"commit race", "commit_uncertain", 2}, {"draft race", "draft_uncertain", 3},
		{"branch_started", "branch_started", 0}, {"commit_started", "commit_started", 1}, {"draft_started", "draft_started", 2},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			g := &fakePublisher{t: t, mode: tc.mode, refs: source.FixRefs{RepoID: "R", Base: pinSnapshot.Commit}}
			r := pinRunner(g)
			now := time.Now()
			r.now = func() time.Time { return now }
			var events []string
			r.Record = func(e FixEvent) error {
				events = append(events, e.Stage)
				if e.Stage == tc.mode {
					return errors.New("audit unavailable")
				}
				return nil
			}
			local := pinSnapshot
			r.read = func(context.Context, string, string, string) (source.FixSnapshot, error) { return local, nil }
			if tc.mode == "test failure" {
				r.test = func(context.Context, string, string, string, string) error { return errors.New("private") }
			}
			r.Confirm = func(_ context.Context, p FixReview) string {
				if p.Tests != "passed" || strings.Contains(p.Diff, "private") || p.BaseSHA != pinSnapshot.Commit {
					t.Fatal("unreviewable proposal")
				}
				switch tc.mode {
				case "decline":
					return "yes"
				case "changed approval":
					p.Diff += " "
				case "cancel":
					cancel()
				case "expire":
					now = p.Expires
				case "local drift":
					local.Commit = strings.Repeat("5", 40)
				}
				return p.ID()
			}
			got, err := r.Run(ctx, pinRequest)
			if (err == nil) != (tc.mode == "ok") || got.Status != tc.status || len(g.writes) != tc.writes || err != nil && strings.Contains(err.Error(), "private") {
				t.Fatalf("status %s, error %v, writes %v, audit %v", got.Status, err, g.writes, events)
			}
			if tc.mode == "ok" && (got.PullRequest != 42 || !slices.Equal(events, []string{"prepared", "approved", "branch_started", "branch_created", "commit_started", "committed", "draft_started", "draft_created"})) {
				t.Fatal(events)
			}
			if tc.mode == "test failure" && (g.reads != 0 || len(events) != 0) {
				t.Fatal("test failure reached GitHub or approval")
			}
		})
	}
}

func TestFixApprovalCannotBeReplayed(t *testing.T) {
	g := &fakePublisher{t: t, refs: source.FixRefs{RepoID: "R", Base: pinSnapshot.Commit}}
	r := pinRunner(g)
	var old string
	r.Confirm = func(_ context.Context, p FixReview) string { old = p.ID(); return "" }
	a, err := r.Run(t.Context(), pinRequest)
	if err == nil || a.PlanID != old {
		t.Fatal(a, err)
	}
	g.branch = ""
	r.Confirm = func(context.Context, FixReview) string { return old }
	b, err := r.Run(t.Context(), pinRequest)
	if err == nil || b.Status != "declined" || a.Branch == b.Branch || len(g.writes) != 0 {
		t.Fatal(b, err)
	}
}

func TestFixAuditDoesNotStoreTargets(t *testing.T) {
	dir := t.TempDir()
	a, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	g := &fakePublisher{t: t, refs: source.FixRefs{RepoID: "R", Base: pinSnapshot.Commit}}
	r := pinRunner(g)
	r.Record = a.RecordFix
	got, err := r.Run(t.Context(), pinRequest)
	if err != nil {
		t.Fatal(err)
	}
	if a.RecordFix(FixEvent{Time: time.Now().UTC(), PlanID: got.PlanID, Stage: "private"}) == nil {
		t.Fatal("accepted unknown stage")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(dir, auditName))
	if err != nil || strings.Count(string(log), got.PlanID) != 8 {
		t.Fatal("missing audit events", err)
	}
	for _, label := range []string{"private", "Dockerfile", "alpine", got.Branch, got.Destination, got.BaseSHA, got.Digest} {
		if strings.Contains(string(log), label) {
			t.Fatal("audit leaked proposal data")
		}
	}
}
