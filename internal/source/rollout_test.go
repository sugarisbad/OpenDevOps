package source

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

const rolloutDeployment = `{
	"apiVersion":"apps/v1","kind":"Deployment",
	"metadata":{"name":"demo","namespace":"staging","uid":"deploy-uid","resourceVersion":"41","generation":7},
	"spec":{"replicas":2,"template":{"spec":{
		"securityContext":{"runAsUser":9007199254740992},
		"initContainers":[{"name":"init","image":"bootstrap"}],
		"containers":[{"name":"proxy","image":"sidecar"},{"name":"web","image":"FROM","command":["serve"]}]
	}}},
	"status":{"observedGeneration":7,"replicas":2,"readyReplicas":2,"updatedReplicas":2,"availableReplicas":2}
}`

func rolloutFixture(t *testing.T) (*RolloutClient, string) {
	t.Helper()
	p := platformTestSpec(t)
	s := RolloutSpec{Kubeconfig: p.Kubeconfig, Context: p.Context, Namespace: p.Namespace, Name: p.Name,
		Container: "web", From: p.Image, To: strings.Replace(p.Image, strings.Repeat("a", 64), strings.Repeat("b", 64), 1)}
	return &RolloutClient{spec: s}, strings.Replace(rolloutDeployment, "FROM", s.From, 1)
}

func TestRolloutDeploymentSelection(t *testing.T) {
	c, raw := rolloutFixture(t)
	for _, change := range [][2]string{
		{"apps/v1", "apps/v2"}, {"Deployment", "StatefulSet"}, {"demo", "other"}, {"staging", "other"},
		{"deploy-uid", ""}, {`"41"`, `" "`}, {`"generation":7`, `"generation":0`},
		{`"generation":7`, `"generation":7,"deletionTimestamp":"private-data"`},
		{`"replicas":2`, `"paused":true,"replicas":2`}, {`"replicas":2`, `"replicas":0`},
		{`"replicas":2`, `"replicas":null`}, {`"containers"`, `"other"`},
		{`"proxy"`, `"web"`}, {`"web"`, `"other"`}, {c.spec.From, ""},
		{`"readyReplicas":2`, `"readyReplicas":"private-data"`},
	} {
		got, _, err := c.inspect([]byte(strings.Replace(raw, change[0], change[1], 1)))
		if err == nil || got != (RolloutState{}) || strings.Contains(err.Error(), "private-data") {
			t.Errorf("unsafe response for %q: %+v, %v", change, got, err)
		}
	}
	c.spec.Container = "init"
	if _, _, err := c.inspect([]byte(raw)); err == nil {
		t.Fatal("selected an init container")
	}
}

func TestRolloutHashAndHealth(t *testing.T) {
	c, raw := rolloutFixture(t)
	inspect := func(body string) RolloutState {
		t.Helper()
		got, index, err := c.inspect([]byte(body))
		if err != nil || index != 1 {
			t.Fatalf("inspect: index=%d, err=%v", index, err)
		}
		return got
	}
	before := inspect(raw)
	if !before.Ready || before.Failed || before.Image != c.spec.From || before.SpecHash == "" {
		t.Fatalf("unexpected healthy state: %+v", before)
	}
	reordered := strings.NewReplacer(c.spec.From, c.spec.To, `"name":"proxy","image":"sidecar"`, `"image":"sidecar", "name":"proxy"`).Replace(raw)
	if got := inspect(reordered); got.SpecHash != before.SpecHash || got.Image != c.spec.To {
		t.Fatal("selected image or key order changed spec hash")
	}
	for _, change := range [][2]string{
		{"sidecar", "other"}, {"bootstrap", "other"}, {"serve", "other"},
		{`"replicas":2`, `"replicas":3`}, {"9007199254740992", "9007199254740993"},
	} {
		if inspect(strings.Replace(raw, change[0], change[1], 1)).SpecHash == before.SpecHash {
			t.Errorf("missed spec change %q", change)
		}
	}
	if got := inspect(strings.Replace(raw, `"availableReplicas":2`, `"availableReplicas":1`, 1)); got.Ready || got.Failed {
		t.Fatal("partial availability should remain pending")
	}
	for _, condition := range []string{
		`{"type":"Progressing","status":"False","reason":"ProgressDeadlineExceeded"}`,
		`{"type":"ReplicaFailure","status":"True"}`,
	} {
		body := strings.Replace(raw, `"status":{`, `"status":{"conditions":[`+condition+`],`, 1)
		if got := inspect(body); got.Ready || !got.Failed || got.SpecHash != before.SpecHash {
			t.Fatalf("missed terminal failure: %+v", got)
		}
		if got := inspect(strings.Replace(body, `"observedGeneration":7`, `"observedGeneration":6`, 1)); got.Ready || got.Failed {
			t.Fatal("stale failure should remain pending")
		}
	}
}

type rolloutStub struct {
	*PlatformClient
	live, result string
	calls        [][]string
	failWrite    bool
	driftAt      int
}

func (s *rolloutStub) Recheck(context.Context) error {
	s.calls = append(s.calls, []string{"recheck"})
	if len(s.calls) == s.driftAt {
		return errPlatformDrift
	}
	return nil
}

func (s *rolloutStub) command(_ context.Context, _ []byte, args ...string) ([]byte, error) {
	s.calls = append(s.calls, args)
	if args[0] == "get" {
		return []byte(s.live), nil
	}
	if s.failWrite {
		return nil, errors.New("private-data")
	}
	return []byte(s.result), nil
}

func TestRolloutConditionalPatchAndRecovery(t *testing.T) {
	c, raw := rolloutFixture(t)
	stub := &rolloutStub{live: raw}
	c.client = stub
	before, err := c.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ from, to, version, next, generation, updated string }{
		{c.spec.From, c.spec.To, "41", "42", "7", "8"},
		{c.spec.To, c.spec.From, "42", "43", "8", "9"},
	} {
		stub.calls = nil
		stub.result = strings.NewReplacer(step.from, step.to, `"`+step.version+`"`, `"`+step.next+`"`,
			`"generation":`+step.generation, `"generation":`+step.updated).Replace(stub.live)
		after, err := c.Set(t.Context(), before, step.to)
		if err != nil || after.Ready || after.Failed || after.Image != step.to || after.Version != step.next || after.Generation != before.Generation+1 {
			t.Fatalf("Set: %+v, %v", after, err)
		}
		patch := `[{"op":"test","path":"/metadata/uid","value":"deploy-uid"},` +
			`{"op":"test","path":"/metadata/resourceVersion","value":"` + step.version + `"},` +
			`{"op":"test","path":"/spec/template/spec/containers/1/name","value":"web"},` +
			`{"op":"test","path":"/spec/template/spec/containers/1/image","value":"` + step.from + `"},` +
			`{"op":"replace","path":"/spec/template/spec/containers/1/image","value":"` + step.to + `"}]`
		want := [][]string{
			{"recheck"}, {"get", "deployments.apps", "demo", "-o", "json"}, {"recheck"},
			{"patch", "deployments.apps", "demo", "--type=json", "-p", patch, "-o", "json"},
		}
		if !slices.EqualFunc(stub.calls, want, slices.Equal[[]string]) {
			t.Fatalf("unexpected operations: %q", stub.calls)
		}
		before, stub.live = after, stub.result
	}
}

func TestRolloutRefusesDriftAndUnconfirmedWrites(t *testing.T) {
	c, raw := rolloutFixture(t)
	stub := &rolloutStub{live: raw}
	c.client = stub
	before, err := c.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	reject := func(to string, wantCalls int) {
		t.Helper()
		stub.calls = nil
		got, err := c.Set(t.Context(), before, to)
		if err == nil || got != (RolloutState{}) || strings.Contains(err.Error(), "private-data") || len(stub.calls) != wantCalls {
			t.Fatalf("rejected update: %+v, %v, calls=%q", got, err, stub.calls)
		}
	}
	reject("unreviewed", 0)
	reject(c.spec.From, 0)
	stub.live = strings.Replace(raw, `"41"`, `"42"`, 1)
	reject(c.spec.To, 2)
	stub.live, stub.driftAt = raw, 3
	reject(c.spec.To, 3)
	stub.driftAt, stub.failWrite = 0, true
	reject(c.spec.To, 4)
	stub.failWrite = false
	result := strings.NewReplacer(c.spec.From, c.spec.To, `"41"`, `"42"`, `"generation":7`, `"generation":8`).Replace(raw)
	for _, change := range [][2]string{
		{"deploy-uid", "replacement"}, {`"42"`, `"41"`}, {`"generation":8`, `"generation":9`},
		{c.spec.To, c.spec.From}, {"sidecar", "unexpected"}, {"{", "private-data"},
	} {
		stub.result = strings.Replace(result, change[0], change[1], 1)
		reject(c.spec.To, 4)
	}
}
