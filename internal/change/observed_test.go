package change

import (
	"context"
	"slices"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestRunObservedRejectsInvalidObservation(t *testing.T) {
	for _, observed := range []source.ScaleState{
		{ResourceVersion: "10", Replicas: 2},
		{UID: "uid-1", Replicas: 2},
		{UID: " ", ResourceVersion: "10", Replicas: 2},
		{UID: "uid-1", ResourceVersion: "1\n0", Replicas: 2},
		{UID: "uid-1", ResourceVersion: "10", Replicas: 3},
	} {
		got, err := (Runner{}).RunObserved(t.Context(), example, observed)
		if err == nil || got.Status != "invalid" {
			t.Fatalf("observation %+v: result %+v, err %v", observed, got, err)
		}
	}
}

func TestRunObservedDriftBeforeReview(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		name, engine string
		live         source.ScaleState
	}{
		{"replacement", "", source.ScaleState{UID: "replacement", ResourceVersion: "10", Replicas: 2}},
		{"new version", "terraform", source.ScaleState{UID: "uid-1", ResourceVersion: "11", Replicas: 2}},
		{"changed replicas", "", source.ScaleState{UID: "uid-1", ResourceVersion: "10", Replicas: 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := example
			req.Engine = tc.engine
			s := &fakeScale{state: tc.live}
			var audit []Event
			r := Runner{Cluster: s, Record: func(e Event) error { audit = append(audit, e); return nil },
				Confirm: func(context.Context, Review) string { t.Fatal("stale observation reached approval"); return "" }}
			got, err := r.RunObserved(t.Context(), req, original)
			if err == nil || got.Status != "stale" || s.reads != 1 || s.writes != 0 {
				t.Fatalf("result %+v, err %v, cluster %+v", got, err, s)
			}
			if len(audit) != 1 || !audit[0].valid() || audit[0].Stage != "stale" || audit[0].PlanID != got.PlanID {
				t.Fatalf("unexpected audit: %+v", audit)
			}
		})
	}
}

func TestRunObservedLifecycle(t *testing.T) {
	for _, tc := range []struct {
		status           string
		failRead, writes int
		replicas         int
		stages           []string
	}{
		{"verified", 0, 1, 3, []string{"prepared", "approved", "write_started", "applied", "verified"}},
		{"stale", 0, 0, 2, []string{"prepared", "approved", "stale"}},
		{"rolled_back", 3, 2, 2, []string{"prepared", "approved", "write_started", "applied", "verify_failed", "rollback_started", "rolled_back"}},
	} {
		t.Run(tc.status, func(t *testing.T) {
			s := &fakeScale{state: original, failRead: tc.failRead}
			var stages []string
			r := Runner{Cluster: s, Record: func(e Event) error { stages = append(stages, e.Stage); return nil }}
			r.Confirm = func(_ context.Context, p Review) string {
				if s.reads != 1 || p.Before != original || p.Request != example {
					t.Fatalf("unexpected review after %d reads: %+v", s.reads, p)
				}
				if tc.status == "stale" {
					s.state.ResourceVersion = "11"
				}
				return p.ID()
			}
			got, err := r.RunObserved(t.Context(), example, original)
			if (err == nil) != (tc.status == "verified") || got.Status != tc.status || s.writes != tc.writes || s.state.Replicas != tc.replicas || !slices.Equal(stages, tc.stages) {
				t.Fatalf("result %+v, err %v, cluster %+v, stages %v", got, err, s, stages)
			}
		})
	}
}
