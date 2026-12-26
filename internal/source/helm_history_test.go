package source

import (
	"context"
	"strings"
	"testing"
)

func TestBoundedHistory(t *testing.T) {
	_, a := serviceFixture(t)
	calls := 0
	runner := func(_ context.Context, args ...string) ([]byte, error) {
		calls++
		if strings.Join(args, " ") != "history api --kubeconfig temp --kube-context lab --namespace demo --max 32 --output json" {
			t.Fatal(args)
		}
		return []byte(`[{"revision":4,"status":"CANARY","description":"private"},{"revision":3,"status":"failed"}]`), nil
	}
	if collectHistory(t.Context(), &a, "other", "temp", runner) == nil || calls != 0 {
		t.Fatal("wrong release")
	}
	if collectHistory(t.Context(), &a, "api", "temp", runner) != nil || a.History[0].Revision != 3 || a.History[1].Status != "unknown" {
		t.Fatal(a.History)
	}
	for _, raw := range []string{"[]", "null", "bad", strings.Repeat(" ", 262145), `[{"revision":1},{"revision":1}]`} {
		if collectHistory(t.Context(), &a, "api", "temp", func(context.Context, ...string) ([]byte, error) { return []byte(raw), nil }) == nil {
			t.Fatal("bad history accepted")
		}
	}
}
