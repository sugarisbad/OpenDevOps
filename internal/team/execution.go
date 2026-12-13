package team

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

type Role string

const (
	Rollout        Role = "rollout"
	Telemetry      Role = "telemetry"
	Infrastructure Role = "infrastructure"
	Cloud          Role = "cloud"
	Linux          Role = "linux"
	Workspace      Role = "workspace"
)

type Assignment struct {
	Role   Role           `json:"role"`
	Checks []planner.Kind `json:"checks"`
}

var catalog = []Assignment{
	{Rollout, []planner.Kind{planner.Pods, planner.Events, planner.Releases, planner.ArgoCD, planner.Flux, planner.HelmRelease}},
	{Telemetry, []planner.Kind{planner.Prometheus, planner.Loki, planner.Grafana}},
	{Infrastructure, []planner.Kind{planner.Terraform, planner.OpenTofu, planner.Ansible}},
	{Cloud, []planner.Kind{planner.AWS, planner.GCP, planner.Azure, planner.Yandex, planner.Selectel, planner.VK}},
	{Linux, []planner.Kind{planner.Service, planner.Disk, planner.Pressure}},
	{Workspace, []planner.Kind{planner.Git, planner.Docker}},
}

func Roles() []Role {
	roles := make([]Role, len(catalog))
	for i, entry := range catalog {
		roles[i] = entry.Role
	}
	return roles
}

func Allowed(role Role) []planner.Kind {
	for _, entry := range catalog {
		if entry.Role == role {
			return slices.Clone(entry.Checks)
		}
	}
	return nil
}

type specialist struct {
	role Role
	plan planner.Plan
}

type Plan struct {
	specialists []specialist
}

type Observation struct {
	Role   Role
	Result planner.Result
}

func validateList(kinds []planner.Kind) error {
	if len(kinds) == 0 {
		return errors.New("team checks and explicit allow list must both be nonempty")
	}
	for i, k := range kinds {
		if !slices.ContainsFunc(catalog, func(a Assignment) bool { return slices.Contains(a.Checks, k) }) {
			return errors.New("unknown team check")
		}
		if slices.Contains(kinds[:i], k) {
			return errors.New("duplicate team check")
		}
	}
	if slices.Contains(kinds, planner.Events) && !slices.Contains(kinds, planner.Pods) {
		return errors.New("team events require pods")
	}
	return nil
}

// Build validates the entire request without I/O before narrowing each planner's scope.
func Build(opts planner.Options, checks, allow []planner.Kind) (Plan, error) {
	if err := validateList(allow); err != nil {
		return Plan{}, err
	}
	if err := validateList(checks); err != nil {
		return Plan{}, err
	}
	for _, k := range checks {
		if !slices.Contains(allow, k) {
			return Plan{}, errors.New("requested team check is not permitted")
		}
	}

	// Attached files and workload names can be available to later batches.
	// Keep snapshot flags intact for the planner's cross-source exclusions.
	has := func(k planner.Kind) bool { return slices.Contains(checks, k) }
	if !has(planner.Terraform) {
		opts.TerraformFile = ""
	}
	if !has(planner.OpenTofu) {
		opts.OpenTofuFile = ""
	}
	if !has(planner.Ansible) {
		opts.AnsibleFile = ""
	}
	if !has(planner.ArgoCD) && !has(planner.Flux) && !has(planner.HelmRelease) {
		opts.Name = ""
	}
	if _, err := planner.Select(checks, opts); err != nil {
		return Plan{}, err
	}

	var p Plan
	for _, entry := range catalog {
		var selected []planner.Kind
		for _, k := range entry.Checks {
			if has(k) {
				selected = append(selected, k)
			}
		}
		if len(selected) == 0 {
			continue
		}
		if (entry.Role == Rollout || entry.Role == Telemetry) && opts.Snapshots == "" &&
			(opts.CloudSnapshots != "" || opts.LinuxSnapshots != "") {
			return Plan{}, errors.New("use --snapshots DIR for rollout or telemetry alongside other snapshots")
		}
		sub, err := planner.Select(selected, specialistOptions(entry.Role, selected, opts))
		if err != nil {
			return Plan{}, err
		}
		p.specialists = append(p.specialists, specialist{entry.Role, sub})
	}
	return p, nil
}

func specialistOptions(role Role, checks []planner.Kind, opts planner.Options) planner.Options {
	var o planner.Options
	has := func(k planner.Kind) bool { return slices.Contains(checks, k) }
	switch role {
	case Workspace:
		if has(planner.Docker) {
			o.DockerContext = opts.DockerContext
		}
	case Rollout:
		o.Namespace, o.Context, o.Snapshots, o.Name = opts.Namespace, opts.Context, opts.Snapshots, opts.Name
	case Telemetry:
		o.Namespace, o.Snapshots = opts.Namespace, opts.Snapshots
		o.Window, o.Until, o.Limit = opts.Window, opts.Until, opts.Limit
		if has(planner.Prometheus) {
			o.PrometheusURL = opts.PrometheusURL
		}
		if has(planner.Loki) {
			o.LokiURL = opts.LokiURL
		}
		if has(planner.Grafana) {
			o.GrafanaURL = opts.GrafanaURL
		}
	case Infrastructure:
		o.TerraformFile, o.OpenTofuFile, o.AnsibleFile = opts.TerraformFile, opts.OpenTofuFile, opts.AnsibleFile
	case Cloud:
		o.CloudSnapshots = opts.CloudSnapshots
		if has(planner.AWS) {
			o.AWS = opts.AWS
		}
		if has(planner.GCP) {
			o.GCP = opts.GCP
		}
		if has(planner.Azure) {
			o.Azure = opts.Azure
		}
		if has(planner.Yandex) {
			o.Yandex = opts.Yandex
		}
		if has(planner.Selectel) {
			o.Selectel = opts.Selectel
		}
		if has(planner.VK) {
			o.VK = opts.VK
		}
	case Linux:
		o.LinuxSnapshots = opts.LinuxSnapshots
		if o.LinuxSnapshots == "" {
			o.SSH = opts.SSH
			if !has(planner.Service) {
				o.SSH.Service = ""
			}
		}
	}
	return o
}

func (p Plan) Steps() []planner.Step {
	var steps []planner.Step
	for _, s := range p.specialists {
		steps = append(steps, s.plan.Steps...)
	}
	return steps
}

func (p Plan) Assignments() []Assignment {
	var assignments []Assignment
	for _, s := range p.specialists {
		a := Assignment{Role: s.role}
		for _, step := range s.plan.Steps {
			a.Checks = append(a.Checks, step.Kind)
		}
		assignments = append(assignments, a)
	}
	return assignments
}

func (p Plan) ValidateRun() error {
	if len(p.specialists) == 0 {
		return errors.New("empty team plan")
	}
	for _, s := range p.specialists {
		if err := s.plan.ValidateRun(); err != nil {
			return err
		}
	}
	return nil
}

// Replay restricts a delegated call to one approved specialist. The
// snapshot-only collector has no path to a live provider.
func (p Plan) Replay(ctx context.Context, role Role) (Summary, error) {
	if len(p.specialists) != 1 || p.specialists[0].role != role || role == Workspace {
		return Summary{}, errors.New("expected a single replay specialist")
	}
	r, err := p.specialists[0].plan.RunSnapshots(ctx)
	if err != nil {
		return Summary{}, err
	}
	return Summarize(Observation{Role: role, Result: r}), nil
}

// Run keeps the planner's within-role correlations and shares cancellation across
// specialists. A failed source does not cancel independent checks.
func (p Plan) Run(ctx context.Context) ([]Observation, error) {
	if err := p.ValidateRun(); err != nil {
		return nil, err
	}
	results := make([]Observation, len(p.specialists))
	var failed atomic.Bool
	var wg sync.WaitGroup
	for i, s := range p.specialists {
		wg.Go(func() {
			result, err := s.plan.Run(ctx)
			if err != nil {
				failed.Store(true)
			}
			for j := range result.Steps {
				if result.Steps[j].Error != "" {
					result.Steps[j].Error = "check failed"
				}
			}
			results[i] = Observation{Role: s.role, Result: result}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return results, err
	}
	if failed.Load() {
		return results, errors.New("one or more team checks failed; report is incomplete")
	}
	return results, nil
}
