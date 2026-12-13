package change

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

var example = Request{Target: source.ScaleTarget{Context: "lab", Namespace: "staging", Name: "checkout"}, From: 2, To: 3}
var original = source.ScaleState{UID: "uid-1", ResourceVersion: "10", Replicas: 2}

// Model server-side preconditions, including changes between reads and writes.
type fakeScale struct {
	state         source.ScaleState
	reads, writes int
	failRead      int
	beforeWrite   func(*fakeScale)
	beforeRead    func(*fakeScale)
}

func (s *fakeScale) Get(_ context.Context, _ source.ScaleTarget) (source.ScaleState, error) {
	s.reads++
	if s.beforeRead != nil {
		s.beforeRead(s)
	}
	if s.failRead == s.reads {
		return source.ScaleState{}, errors.New("private read failure")
	}
	return s.state, nil
}

func (s *fakeScale) Set(_ context.Context, _ source.ScaleTarget, expected source.ScaleState, to int) (source.ScaleState, error) {
	s.writes++
	if s.beforeWrite != nil {
		s.beforeWrite(s)
	}
	if s.state != expected {
		return source.ScaleState{}, errors.New("private conflict")
	}
	s.state.Replicas = to
	s.state.ResourceVersion += "1"
	return s.state, nil
}

func approve(_ context.Context, p Review) string { return p.ID() }
func discard(Event) error                        { return nil }

func TestApprovalBindsEveryField(t *testing.T) {
	p := Review{Request: example, Before: original, Expires: time.Now().UTC(), Nonce: "one"}
	for _, modify := range []func(*Review){
		func(q *Review) { q.Target.Context = "another" },
		func(q *Review) { q.Target.Namespace = "other" },
		func(q *Review) { q.Target.Name = "another" },
		func(q *Review) { q.From++ }, func(q *Review) { q.To++ },
		func(q *Review) { q.Before.ResourceVersion = "11" }, func(q *Review) { q.Before.UID = "replaced" },
		func(q *Review) { q.Before.Replicas++ }, func(q *Review) { q.Nonce = "two" },
		func(q *Review) { q.Expires = q.Expires.Add(time.Second) },
		func(q *Review) { q.Engine = "terraform" },
		func(q *Review) { q.ToolVersion = "1.17.3" },
		func(q *Review) { q.KubectlVersion = "v1.35.0" },
		func(q *Review) { q.InputSHA256 = strings.Repeat("a", 64) },
		func(q *Review) { q.WorkspaceSHA256 = strings.Repeat("b", 64) },
	} {
		q := p
		modify(&q)
		if q.ID() == p.ID() {
			t.Fatalf("unbound review field: %+v", q)
		}
	}
}

func TestMissingEngineNeverFallsBackToDirectScale(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, engine := range []string{"terraform", "ansible"} {
		s := &fakeScale{state: original}
		req := example
		req.Engine = engine
		var audit []Event
		r := Runner{Cluster: s, Record: func(e Event) error { audit = append(audit, e); return nil },
			Confirm: func(context.Context, Review) string { t.Fatal("unreviewable plan reached prompt"); return "" }}
		got, err := r.Run(t.Context(), req)
		if err == nil || got.Status != "engine_failed" || len(audit) != 1 || !audit[0].valid() || audit[0].Engine != engine || audit[0].PlanID != got.PlanID || s.writes != 0 {
			t.Fatalf("unsafe fallback: %+v %v %+v", got, err, audit)
		}
	}
}

func TestApprovalCannotBeReused(t *testing.T) {
	s := &fakeScale{state: original}
	var old string
	now := time.Now()
	r := Runner{Cluster: s, Record: discard, now: func() time.Time { return now }, Confirm: func(_ context.Context, p Review) string { old = p.ID(); return "yes" }}
	first, err := r.Run(t.Context(), example)
	if err == nil || first.Status != "declined" {
		t.Fatal(first, err)
	}
	r.Confirm = func(context.Context, Review) string { return old }
	next, err := r.Run(t.Context(), example)
	if err == nil || next.Status != "declined" || first.PlanID == next.PlanID || s.writes != 0 {
		t.Fatal(next, err)
	}
}

func TestScaleLifecycle(t *testing.T) {
	for _, tc := range []struct {
		mode, status     string
		writes, replicas int
	}{
		{"success", "verified", 1, 3},
		{"expired", "expired", 0, 2},
		{"cancelled", "cancelled", 0, 2},
		{"modified", "declined", 0, 2},
		{"mismatch", "stale", 0, 4},
		{"recreated", "stale", 0, 2},
		{"new version", "stale", 0, 2},
		{"read failed", "read_failed", 0, 2},
		{"write conflict", "write_uncertain", 1, 4},
		{"later writer", "rollback_skipped", 1, 4},
		{"transient read", "rolled_back", 2, 2},
		{"rollback conflict", "rollback_uncertain", 2, 4},
		{"rollback drift", "rollback_uncertain", 2, 4},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s := &fakeScale{state: original}
			now := time.Now()
			var events []Event
			r := Runner{Cluster: s, Record: func(e Event) error { events = append(events, e); return nil }, now: func() time.Time { return now }}
			r.Confirm = func(_ context.Context, p Review) string {
				switch tc.mode {
				case "modified":
					p.To = 4
				case "cancelled":
					cancel()
				case "expired":
					now = p.Expires
				case "recreated":
					s.state.UID = "replacement"
				case "new version":
					s.state.ResourceVersion = "12"
				}
				return p.ID()
			}
			switch tc.mode {
			case "mismatch":
				s.state.Replicas = 4
			case "read failed":
				s.failRead = 2
			case "rollback conflict", "transient read", "rollback drift":
				s.failRead = 3
			}
			s.beforeWrite = func(s *fakeScale) {
				if tc.mode == "write conflict" || (tc.mode == "rollback conflict" && s.writes == 2) {
					s.state.Replicas = 4
					s.state.ResourceVersion = "99"
				}
			}
			s.beforeRead = func(s *fakeScale) {
				if tc.mode == "later writer" && s.reads == 3 || tc.mode == "rollback drift" && s.reads == 4 {
					s.state.Replicas = 4
				}
			}
			got, err := r.Run(ctx, example)
			if (err == nil) != (tc.status == "verified") || got.Status != tc.status || s.writes != tc.writes || s.state.Replicas != tc.replicas {
				t.Fatalf("result %+v, err %v, cluster %+v", got, err, s)
			}
			if err != nil && strings.Contains(err.Error(), "private") {
				t.Fatal("raw tool error exposed")
			}
			var stages []string
			for _, e := range events {
				if e.PlanID != got.PlanID || e.From != 2 || e.To != 3 {
					t.Fatal(e)
				}
				stages = append(stages, e.Stage)
			}
			if len(stages) == 0 || stages[len(stages)-1] != tc.status {
				t.Fatal(stages)
			}
			if tc.mode == "transient read" && !slices.Equal(stages, []string{"prepared", "approved", "write_started", "applied", "verify_failed", "rollback_started", "rolled_back"}) {
				t.Fatal(stages)
			}
		})
	}
}

func TestAuditRequiredBeforeEachWrite(t *testing.T) {
	for _, stage := range []string{"prepared", "approved", "write_started", "applied", "verify_failed", "rollback_started"} {
		t.Run(stage, func(t *testing.T) {
			s := &fakeScale{state: original, failRead: 3}
			stop := errors.New("audit unavailable")
			r := Runner{Cluster: s, Confirm: approve, Record: func(e Event) error {
				if e.Stage == stage {
					return stop
				}
				return nil
			}}
			_, err := r.Run(t.Context(), example)
			want := 0
			if stage == "applied" || stage == "verify_failed" || stage == "rollback_started" {
				want = 1
			}
			if !errors.Is(err, stop) || s.writes != want {
				t.Fatalf("writes %d, err %v", s.writes, err)
			}
		})
	}
}
