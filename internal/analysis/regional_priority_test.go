package analysis

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRegionalIncidentMatrix(t *testing.T) {
	raw, e := os.ReadFile("../../examples/cloud/ru-release.json")
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct{ name, source, state string }{
		{"failed deployment", "pods.container", "image_pull_failed"},
		{"healthy", "", ""},
		{"conflicting sha", "gitflic.pipeline", "missing"},
		{"iam denied", "yandex", "forbidden"},
		{"missing topology", "pods.container", "missing"},
		{"failed collection", "kubectl", "timeout"},
		{"recovery", "", ""},
		{"duplicate pipeline", "gitflic.pipeline", "invalid_response"},
		{"ambiguous cluster", "yandex", "scope_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var f struct {
				Scope    struct{ Cluster, SHA, Digest, Namespace, Deployment, Container string }
				Evidence RegionalEvidence
			}
			if e := json.Unmarshal(raw, &f); e != nil {
				t.Fatal(e)
			}
			r, s := &f.Evidence, f.Scope
			evaluate := func() (RegionalCheck, bool) {
				checks := r.InspectCloud("yandex", s.Cluster)
				checks = append(checks, r.InspectWorkload(true, s.Namespace, s.Deployment, s.Container, s.Digest)...)
				checks = append(checks, r.InspectPipeline(s.SHA))
				return RegionalPriority(checks)
			}
			if tc.name == "recovery" {
				if v, ok := evaluate(); !ok || v.State != "image_pull_failed" {
					t.Fatal("missing failure baseline")
				}
			}
			if tc.name != "failed deployment" {
				c := &r.Pods.Items[0].Status.ContainerStatuses[0]
				c.Ready = true
				c.State.Waiting.Reason = ""
				c.ImageID = s.Digest
				r.Pipelines[1].Status = "success"
			}
			switch tc.name {
			case "conflicting sha":
				s.SHA = strings.Repeat("e", 40)
			case "iam denied":
				r.CloudError = "forbidden"
			case "missing topology":
				r.ReplicaSets.Items = nil
			case "failed collection":
				r.KubeError = "timeout"
			case "ambiguous cluster":
				r.Cluster.ID = "other"
			case "duplicate pipeline":
				r.Pipelines = append(r.Pipelines, r.Pipelines[1])
			}
			v, ok := evaluate()
			if ok != (tc.state != "") || v.State != tc.state || v.Source != tc.source || ok && v.Next == "" {
				t.Fatalf("got %v", v)
			}
		})
	}
}
