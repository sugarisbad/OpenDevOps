package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func rolloutTarget(t *testing.T) source.RolloutSpec {
	const prefix = "registry.example.org/team/checkout@sha256:"
	return source.RolloutSpec{
		Kubeconfig: filepath.Join(t.TempDir(), "private kubeconfig"), Context: "lab", Namespace: "staging",
		Name: "checkout", Container: "server", From: prefix + strings.Repeat("a", 64), To: prefix + strings.Repeat("b", 64),
	}
}

func TestRolloutOffline(t *testing.T) {
	s := rolloutTarget(t)
	args := []string{"rollout", "--kubeconfig", s.Kubeconfig, "--context", s.Context, "--namespace", s.Namespace,
		"--name", s.Name, "--container", s.Container, "--from", s.From, "--to", s.To}
	raw := checkDeliveryOffline(t, args,
		[]string{s.Kubeconfig, `Context "lab"`, "Deployment staging/checkout", "container server", s.From, s.To, "verify", "rollback", "generation and spec"},
		[]string{"--kubeconfig relative", "--context -invalid", "--container INVALID", "--from repo:old", "--to repo:latest", "--to " + s.From, "--force"})
	var r deliveryReport[source.RolloutSpec]
	s.Kubeconfig = ""
	if json.Unmarshal([]byte(raw), &r) != nil || r.Command != "rollout" || r.Status != "preview" || r.Spec != s {
		t.Fatal(raw)
	}
}

func TestRolloutReview(t *testing.T) {
	d := newRollout()
	d.spec = rolloutTarget(t)
	checkDeliveryReview(t, d, "Deployment UID abc", change.DeliveryResult{Status: "verified"})
}
