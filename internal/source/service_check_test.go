package source

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func serviceFixture(t *testing.T) (ServiceSample, ServiceSample) {
	t.Helper()
	var pair struct{ Before, After ServiceSample }
	b, err := os.ReadFile("../../examples/cloud/service-check.json")
	if err != nil || json.Unmarshal(b, &pair) != nil {
		t.Fatal("fixture unavailable")
	}
	return pair.Before, pair.After
}
func TestServiceComparison(t *testing.T) {
	b, a := serviceFixture(t)
	r, e := CompareService(&b, a)
	if e != nil || r.Transition != "indicator_failed_to_target_and_indicator_ready" || r.After.DNS != "ready" || len(r.Before.Pressure) != 1 || r.Before.Unbound == nil || *r.Before.Unbound != 1 || r.Before.Ingress != "no_address" || r.Before.Access != "not_allowed" || len(r.Before.Previous) < 2 {
		t.Fatal(r, e)
	}
	a.History[0].Status = "SECRET_CANARY"
	a.Slices.Items[0].Endpoints[0].TargetRef.UID = "id0"
	r, e = CompareService(&b, a)
	raw, _ := json.Marshal(r)
	if e != nil || r.After.Observation != "target_not_ready" || strings.Contains(string(raw), "SECRET_CANARY") {
		t.Fatal("unsafe report")
	}
	for _, edit := range []func(*ServiceSample){
		func(s *ServiceSample) { s.At = b.At },
		func(s *ServiceSample) { s.Cluster = "other" },
		func(s *ServiceSample) { s.History[1].Revision = 1 },
		func(s *ServiceSample) { s.Slices.Items[0].Metadata.Namespace = "other" },
		func(s *ServiceSample) { v := strings.Repeat("x", 16385); s.Previous = &v },
		func(s *ServiceSample) { v := strings.Repeat("x\n", 101); s.Previous = &v },
	} {
		_, s := serviceFixture(t)
		edit(&s)
		if _, err := CompareService(&b, s); err == nil {
			t.Fatal("accepted invalid evidence")
		}
	}
}

type serviceReader struct {
	sample     ServiceSample
	log, drift bool
	reads      int
}

func (r *serviceReader) Recheck(context.Context) error { return nil }
func (r *serviceReader) command(_ context.Context, _ []byte, args ...string) ([]byte, error) {
	switch strings.Join(args, " ") {
	case "get pod api-1 -o json":
		r.reads++
		if r.reads > 1 && r.drift {
			r.sample.Pod.Metadata.UID = "other"
		}
		return json.Marshal(r.sample.Pod)
	case "get endpointslices.discovery.k8s.io --selector=kubernetes.io/service-name=api -o json":
		return json.Marshal(r.sample.Slices)
	case "get events --field-selector=involvedObject.uid=id1 -o json":
		return json.Marshal(r.sample.Events)
	case "logs api-1 --container=api --previous --tail=100 --limit-bytes=16384 --since=1h":
		r.log = true
		return []byte("OOMKilled SECRET_CANARY"), nil
	}
	return nil, errors.New("unexpected command")
}
func TestServiceReader(t *testing.T) {
	_, a := serviceFixture(t)
	for _, mode := range []string{"normal", "logs", "drift"} {
		reader := &serviceReader{sample: a, drift: mode == "drift"}
		s, err := collectService(t.Context(), reader, "lab", "demo", "api", "api-1", "api", mode == "logs")
		if (err != nil) != reader.drift || reader.log != (mode == "logs") {
			t.Fatal(mode, err)
		}
		if err == nil {
			r, e := CompareService(nil, s)
			if e != nil || r.After.Observation != "unknown" {
				t.Fatal("no service indicator", e)
			}
		}
	}
}
