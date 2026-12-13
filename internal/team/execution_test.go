package team

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

func TestSpecialistCatalog(t *testing.T) {
	roles := Roles()
	if !slices.Equal(roles, []Role{Rollout, Telemetry, Infrastructure, Cloud, Linux, Workspace}) {
		t.Fatal(roles)
	}
	var covered []planner.Kind
	for _, role := range roles {
		checks := Allowed(role)
		covered = append(covered, checks...)
		checks[0] = "changed"
		if Allowed(role)[0] == "changed" {
			t.Fatalf("mutable catalog for %s", role)
		}
	}
	roles[0] = "changed"
	if Roles()[0] != Rollout || len(Allowed("unknown")) != 0 {
		t.Fatal("role catalog changed or allowed an unknown role")
	}
	want := planner.Kinds()
	slices.Sort(covered)
	slices.Sort(want)
	if !slices.Equal(covered, want) {
		t.Fatalf("each planner check must have exactly one owner: %v", covered)
	}
}

func TestExecutionRejectsInvalidLists(t *testing.T) {
	pods := []planner.Kind{planner.Pods}
	for _, tc := range []struct {
		checks, allow []planner.Kind
	}{
		{nil, pods}, {pods, nil}, {pods, []planner.Kind{}},
		{[]planner.Kind{planner.Pods, planner.Pods}, pods},
		{pods, []planner.Kind{planner.Pods, planner.Pods}},
		{[]planner.Kind{"private-input"}, pods},
		{pods, []planner.Kind{planner.Pods, "private-input"}},
		{[]planner.Kind{planner.Events}, Allowed(Rollout)},
		{[]planner.Kind{planner.Releases}, []planner.Kind{planner.Events, planner.Releases}},
		{[]planner.Kind{planner.Pods, planner.Releases}, pods},
	} {
		p, err := Build(planner.Options{}, tc.checks, tc.allow)
		if err == nil || strings.Contains(err.Error(), "private-input") || len(p.Steps()) != 0 || p.ValidateRun() == nil {
			t.Errorf("checks %v, allow %v: got %v, %v", tc.checks, tc.allow, p.Steps(), err)
		}
	}
}

func TestExecutionSnapshotBoundaries(t *testing.T) {
	for _, tc := range []struct {
		opts   planner.Options
		checks []planner.Kind
	}{
		{planner.Options{Snapshots: "snap"}, []planner.Kind{planner.Pods, planner.Docker}},
		{planner.Options{LinuxSnapshots: "snap"}, []planner.Kind{planner.Git}},
		{planner.Options{Snapshots: "snap", Context: "live"}, []planner.Kind{planner.Pods}},
		{planner.Options{Snapshots: "snap", Window: time.Minute, Limit: 1}, []planner.Kind{planner.Loki}},
		{planner.Options{Snapshots: "snap", LokiURL: "https://logs.example", Until: "2026-01-15T12:15:00Z", Window: time.Minute, Limit: 1}, []planner.Kind{planner.Loki}},
		{planner.Options{LinuxSnapshots: "snap", Context: "live"}, []planner.Kind{planner.Disk, planner.Pods}},
		{planner.Options{CloudOptions: planner.CloudOptions{CloudSnapshots: "snap"}, LokiURL: "https://logs.example", Window: time.Minute, Limit: 1}, []planner.Kind{planner.AWS, planner.Loki}},
	} {
		if p, err := Build(tc.opts, tc.checks, planner.Kinds()); err == nil || len(p.Steps()) != 0 {
			t.Errorf("unexpected replay plan for %v: %+v, %v", tc.checks, p.Steps(), err)
		}
	}
}

func TestExecutionPreflight(t *testing.T) {
	opts := planner.Options{TerraformFile: "../../examples/iac/terraform.json"}
	p, err := Build(opts, []planner.Kind{planner.Terraform, planner.Pods}, planner.Kinds())
	if err != nil || len(p.Steps()) != 2 || p.ValidateRun() == nil {
		t.Fatalf("expected preview awaiting context: %v, %v", p.Steps(), err)
	}
	if got, err := p.Run(t.Context()); err == nil || len(got) != 0 {
		t.Fatalf("started collection before validating all roles: %v, %v", got, err)
	}
}

func TestExecutionFixtureBatch(t *testing.T) {
	opts := planner.Options{
		Namespace: "staging", Snapshots: "../../examples/rollout",
		Until: "2026-01-15T12:15:00Z", Window: 15 * time.Minute, Limit: 50,
		TerraformFile: "../../examples/iac/terraform.json", OpenTofuFile: "../../examples/iac/opentofu.json",
		AnsibleFile: "unused.json", Name: "unused",
		CloudOptions:   planner.CloudOptions{CloudSnapshots: "../../examples/cloud"},
		LinuxSnapshots: "../../examples/linux/incident",
	}
	checks := []planner.Kind{planner.Disk, planner.AWS, planner.Loki, planner.OpenTofu, planner.Events,
		planner.Terraform, planner.Releases, planner.Prometheus, planner.Pods, planner.Grafana}
	allow := planner.Kinds()
	p, err := Build(opts, checks, allow)
	if err != nil {
		t.Fatal(err)
	}
	want := []Assignment{
		{Rollout, []planner.Kind{planner.Pods, planner.Events, planner.Releases}},
		{Telemetry, []planner.Kind{planner.Prometheus, planner.Loki, planner.Grafana}},
		{Infrastructure, []planner.Kind{planner.Terraform, planner.OpenTofu}},
		{Cloud, []planner.Kind{planner.AWS}},
		{Linux, []planner.Kind{planner.Disk}},
	}
	// Mutating any input or preview must not change a confirmed batch.
	clear(checks)
	clear(allow)
	opts.Snapshots, opts.Until, opts.TerraformFile = "", "", "missing"
	p.Steps()[0] = planner.Step{Kind: planner.Git}
	preview := p.Assignments()
	preview[0].Role, preview[0].Checks[0] = Workspace, planner.Git
	if got := p.Assignments(); !reflect.DeepEqual(got, want) {
		t.Fatalf("assignments: %v", got)
	}
	got, err := p.Run(t.Context())
	if err != nil || len(got) != len(want) {
		t.Fatalf("observations: %v, %v", got, err)
	}
	steps := p.Steps()
	for i, o := range got {
		if o.Role != want[i].Role || len(o.Result.Steps) != len(want[i].Checks) {
			t.Fatalf("unexpected specialist %d: %+v", i, o)
		}
		for j, step := range o.Result.Steps {
			if step.Kind != want[i].Checks[j] || step.Status != "ok" || steps[0].Status != "planned" ||
				step.Target != steps[0].Target || step.Kind != steps[0].Kind {
				t.Fatalf("preview %+v; ran %+v", steps[0], step)
			}
			steps = steps[1:]
		}
	}
	if len(steps) != 0 || len(got[0].Result.Evidence) != 1 || got[0].Result.Evidence[0].Revision != "12" ||
		len(got[1].Result.Telemetry) != 3 || got[1].Result.Telemetry[1].Count != 2 ||
		got[2].Result.Comparison == nil || got[2].Result.Ansible != nil ||
		len(got[3].Result.Inventory) != 1 || len(got[4].Result.Linux) != 1 {
		t.Fatalf("missing or unexpected fixture results: %+v", got)
	}
}

func TestExecutionPartialFailure(t *testing.T) {
	opts := planner.Options{
		Namespace: "staging", Name: "checkout", Snapshots: "../../examples/rollout",
		TerraformFile: filepath.Join(t.TempDir(), "private-input.json"),
		AnsibleFile:   "../../examples/ansible/healthy.json", LinuxSnapshots: "../../examples/linux/healthy",
	}
	checks := []planner.Kind{planner.Pods, planner.ArgoCD, planner.Terraform, planner.Ansible, planner.Service}
	p, err := Build(opts, checks, checks)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Steps()[1].Target, "workload: checkout") {
		t.Fatal(p.Steps())
	}
	got, err := p.Run(t.Context())
	if err == nil || strings.Contains(err.Error(), "private-input") || len(got) != 3 {
		t.Fatalf("expected sanitized partial failure: %+v, %v", got, err)
	}
	if got[0].Result.Steps[0].Status != "ok" || got[0].Result.Steps[1].Status != "failed" ||
		got[1].Result.Steps[0].Status != "failed" || strings.Contains(got[1].Result.Steps[0].Error, "private-input") ||
		got[1].Result.Ansible == nil || len(got[2].Result.Linux) != 1 {
		t.Fatalf("partial results: %+v", got)
	}
}

// Hold each planner at its first cancellation check to prove all roles start
// independently, without using wall-clock timing or live sources.
type executionBarrier struct {
	context.Context
	waiting atomic.Int32
	release chan struct{}
}

func (b *executionBarrier) Err() error {
	b.waiting.Add(1)
	<-b.release
	return b.Context.Err()
}

func TestExecutionConcurrentCancellation(t *testing.T) {
	p, err := Build(planner.Options{Snapshots: "missing", TerraformFile: "missing", LinuxSnapshots: "missing"},
		[]planner.Kind{planner.Pods, planner.Disk, planner.Terraform}, planner.Kinds())
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		gate := &executionBarrier{Context: ctx, release: make(chan struct{})}
		var got []Observation
		var runErr error
		go func() { got, runErr = p.Run(gate) }()
		synctest.Wait()
		if waiting := gate.waiting.Load(); waiting != 3 {
			t.Errorf("expected three concurrent specialists, got %d", waiting)
		}
		cancel()
		close(gate.release)
		synctest.Wait()
		if !errors.Is(runErr, context.Canceled) || len(got) != 3 {
			t.Fatalf("canceled batch: %+v, %v", got, runErr)
		}
		for _, o := range got {
			if o.Result.Steps[0].Status != "skipped" {
				t.Fatalf("ignored cancellation: %+v", o)
			}
		}
	})
}
