package agentwire

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientRefusesUnsafePlans(t *testing.T) {
	for _, bad := range []string{"shell", "other", "stale", "self", "hash", "memory", "device"} {
		t.Run(bad, func(t *testing.T) {
			_, key, _ := ed25519.GenerateKey(nil)
			p := Plan{ID: "test", Project: strings.Repeat("a", 36), Owner: "one", Reviewer: "two", Device: strings.Repeat("b", 64), Kind: "platform", Until: time.Now().Unix() + 250}
			c := Client{Key: key, Project: p.Project}
			p.Device = c.Device()
			switch bad {
			case "shell", "memory":
				p.Kind = bad
			case "other":
				p.Project = "foreign"
			case "stale":
				p.Until = 1
			case "self":
				p.Reviewer = p.Owner
			case "device":
				p.Device = "other"
			}
			j := Job{State: "running", Deadline: time.Now().Unix() + 30, Plan: p, Digest: p.Digest()}
			if bad == "hash" {
				j.Digest = "changed"
			}
			var calls atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				json.NewEncoder(w).Encode(Response{Project: c.Project, Job: &j})
			}))
			defer srv.Close()
			c.HTTP = srv.Client()
			c.Origin = srv.URL
			if done, e := c.Once(context.Background(), false); done || e == nil || calls.Load() != 1 {
				t.Fatal("untrusted task accepted")
			}
		})
	}
}
