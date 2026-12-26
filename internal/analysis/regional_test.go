package analysis

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRegionalIdentity(t *testing.T) {
	raw, e := os.ReadFile("../../examples/cloud/ru-release.json")
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Scope    struct{ Namespace, Deployment, Container, Digest, SHA string }
		Evidence RegionalEvidence
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	r, s := &f.Evidence, f.Scope
	inspect := func() []RegionalCheck {
		return r.InspectWorkload(true, s.Namespace, s.Deployment, s.Container, s.Digest)
	}
	p := &r.Pods.Items[0]
	c := &p.Status.ContainerStatuses[0]
	c.State.Waiting.Reason = ""
	c.Ready = true
	c.ImageID = "registry.example/app@" + s.Digest
	for _, v := range inspect() {
		if v.State != "ok" {
			t.Fatal(v)
		}
	}
	r.Deployment.Spec.Template.Spec.Containers[0].Image = "example@sha256:other"
	if inspect()[0].State != "digest_mismatch" {
		t.Fatal("wrong digest")
	}
	p.Metadata.OwnerReferences[0].UID = "other"
	if inspect()[1].State != "missing" {
		t.Fatal("foreign pod")
	}
	r.Server = "https://192.0.2.99"
	if inspect()[0].State != "scope_mismatch" {
		t.Fatal("foreign context")
	}
	if r.InspectPipeline("other").State != "missing" {
		t.Fatal("foreign pipeline")
	}
	r.Pipelines[1].Status = "secret"
	if r.InspectPipeline(s.SHA).State != "unknown" {
		t.Fatal("unknown pipeline")
	}
	r.Cluster.IP = "192.0.2.99"
	if !r.Matches(r.Server, false) || r.Matches("http://192.0.2.99", false) {
		t.Fatal("selectel endpoint")
	}
}
