package source

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTraceBackoff(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	if retryStatus(now.Add(15*time.Second).Format(http.TimeFormat), now) != "rate_limited_retry_after_15s" {
		t.Fatal("date")
	}
	for raw, want := range map[string]string{"CANARY": "rate_limited", "999999": "rate_limited", "17": "rate_limited_retry_after_17s"} {
		c := regionalServer(t, "Authorization", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Retry-After", raw); w.WriteHeader(429) })
		if got := c.get(t.Context(), "/test", nil); got != want {
			t.Fatal(got)
		}
		ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
		if c.get(ctx, "/test", nil) != "timeout" {
			t.Fatal("timeout")
		}
		cancel()
	}
}
func TestTraceMembership(t *testing.T) {
	for _, tc := range []struct{ provider, owner, cluster, raw, want string }{
		{"timeweb", "42", "1", "[" + twPage + "]", "ok"},
		{"timeweb", "43", "1", "[" + twPage + "]", "scope_mismatch"},
		{"timeweb", "42", "1", "[" + twPage + "," + twPage + "]", "incomplete"},
		{"mws", "demo", "test", "[" + mwPage + "]", "ok"},
		{"mws", "other", "test", "[" + mwPage + "]", "incomplete"},
		{"mws", "demo", "test", "[" + strings.Replace(mwPage, "{", `{"nextPageToken":"CANARY",`, 1) + "]", "incomplete"},
		{"cloudru", "demo", "test", "{}", "unverified"},
		{"vk", "demo", "test", `{"servers":[{"tenant_id":"other"}]}`, "unverified"},
	} {
		if got := inventoryState(tracePolicy{Provider: tc.provider, Owner: tc.owner, Cluster: tc.cluster}, []byte(tc.raw)); got != tc.want {
			t.Fatal(tc.provider, got)
		}
	}
}
