package planner

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestIntentSelection(t *testing.T) {
	p, err := Build("Review Git and Docker before the Kubernetes rollout; check Helm too", Options{Context: "dev", Namespace: "staging"})
	if err != nil {
		t.Fatal(err)
	}
	var got []Kind
	for _, s := range p.Steps {
		got = append(got, s.Kind)
	}
	if !slices.Equal(got, []Kind{Git, Docker, Pods, Events, Releases}) || !strings.Contains(p.Steps[2].Target, "staging") {
		t.Fatalf("%+v", p.Steps)
	}
	for _, tc := range []struct {
		request string
		opts    Options
	}{
		{"run something", Options{}},
		{"Terraform changes", Options{}},
		{"Why did this rollout fail?", Options{Namespace: "-A"}},
		{"Docker and Kubernetes", Options{Snapshots: "fixtures"}},
		{"Kubernetes", Options{Snapshots: "fixtures", Context: "prod"}},
	} {
		if _, err := Build(tc.request, tc.opts); err == nil {
			t.Errorf("accepted %q: %+v", tc.request, tc.opts)
		}
	}
}

func TestCancellationStopsCollection(t *testing.T) {
	p, err := Build("Git and Docker", Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r, err := p.execute(ctx, func(ctx context.Context, k Kind) (string, error) {
		if k != Git {
			t.Fatalf("started %s after cancellation", k)
		}
		cancel()
		return "", ctx.Err()
	})
	if !errors.Is(err, context.Canceled) || r.Steps[1].Status != "skipped" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestGitOpsPlanRequiresExplicitScope(t *testing.T) {
	p, err := Build("Check Flux HelmRelease", Options{Name: "checkout", Namespace: "staging"})
	if err != nil || len(p.Steps) != 1 || p.Steps[0].Kind != HelmRelease || p.ValidateRun() == nil {
		t.Fatalf("unexpected preview: %+v %v", p.Steps, err)
	}
	if _, err := Build("Check Argo CD checkout", Options{Context: "dev"}); err == nil {
		t.Fatal("request supplied an implicit target")
	}
	if _, err := Build("Check Flux", Options{Name: "../prod", Context: "dev"}); err == nil {
		t.Fatal("invalid workload name accepted")
	}
}

func TestPartialFailurePreservesOtherSources(t *testing.T) {
	p, err := Build("Investigate rollout", Options{Namespace: "staging", Snapshots: "../../examples/rollout"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.execute(t.Context(), func(ctx context.Context, k Kind) (string, error) {
		if k == Events {
			return "", errors.New("events unavailable")
		}
		return p.collect(ctx, k)
	})
	if err == nil || r.Steps[1].Status != "failed" || r.Steps[2].Status != "ok" || len(r.Evidence) != 1 || r.Evidence[0].Revision != "12" || len(r.Findings) != 3 {
		t.Fatalf("%+v %v", r, err)
	}
}

func FuzzBuildRejectsUnsafeTargets(f *testing.F) {
	for _, seed := range []string{
		"Kubernetes",
		"Why did the rollout fail?",
		"Terraform changes",
		"Check Flux HelmRelease",
		"docker\n--privileged",
		"cluster\u0085namespace",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, request string) {
		t.Helper()
		p, err := Build(request, Options{
			Context:       "dev",
			Namespace:     "staging",
			TerraformFile: "fixtures/terraform.json",
		})
		if err != nil {
			return
		}
		if len(p.Steps) == 0 {
			t.Fatalf("successful build returned no steps: %+v", p)
		}
		if err := p.ValidateRun(); err != nil {
			t.Fatalf("built plan failed validation: %+v %v", p.Steps, err)
		}
		for _, step := range p.Steps {
			if strings.IndexFunc(step.Target, unicode.IsControl) >= 0 {
				t.Fatalf("built plan contains a control-character target: %+v", step)
			}
		}
	})
}
