// Package planner maps English intent to a closed set of read-only checks.
package planner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/sugarisbad/OpenDevOps/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/internal/source"
)

type Kind string

const (
	Git         Kind = "git"
	Docker      Kind = "docker"
	Pods        Kind = "pods"
	Events      Kind = "events"
	Releases    Kind = "releases"
	Terraform   Kind = "terraform"
	OpenTofu    Kind = "opentofu"
	Ansible     Kind = "ansible"
	ArgoCD      Kind = "argocd"
	Flux        Kind = "flux"
	HelmRelease Kind = "helmrelease"
)

type Options struct {
	Namespace, Context, Snapshots, TerraformFile string
	OpenTofuFile, AnsibleFile, Name              string
}

type Step struct {
	Kind   Kind   `json:"kind"`
	Target string `json:"target"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type Plan struct {
	Steps []Step `json:"steps"`
	opts  Options
}

var intents = []struct {
	pattern *regexp.Regexp
	kinds   []Kind
}{
	{regexp.MustCompile(`\b(git|diff|patch|code changes|commit|pull request)\b`), []Kind{Git}},
	{regexp.MustCompile(`\b(docker|containers?)\b`), []Kind{Docker}},
	{regexp.MustCompile(`\b(kubernetes|k8s|pods?|kubectl|events?|crashloopbackoff)\b`), []Kind{Pods, Events}},
	{regexp.MustCompile(`\b(helm|releases?|charts?)\b`), []Kind{Releases}},
	{regexp.MustCompile(`\b(deployments?|deploy|rollouts?|upgrades?)\b`), []Kind{Pods, Events, Releases}},
	{regexp.MustCompile(`\b(terraform|tfplan)\b`), []Kind{Terraform}},
	{regexp.MustCompile(`\b(opentofu|tofu)\b`), []Kind{OpenTofu}},
	{regexp.MustCompile(`\bansible\b`), []Kind{Ansible}},
	{regexp.MustCompile(`\bargo[ -]?cd\b`), []Kind{ArgoCD}},
	{regexp.MustCompile(`\b(flux|fluxcd|kustomization)\b`), []Kind{Flux}},
	{regexp.MustCompile(`\bhelmrelease\b`), []Kind{HelmRelease}},
}

// Build does no I/O. Only explicit flags supply paths and cluster targets.
func Build(request string, opts Options) (Plan, error) {
	var p Plan
	wanted := map[Kind]bool{}
	request = strings.ToLower(request)
	for _, intent := range intents {
		if intent.pattern.MatchString(request) {
			for _, k := range intent.kinds {
				wanted[k] = true
			}
		}
	}
	// "Flux HelmRelease" describes one resource, not a second Kustomization.
	if wanted[HelmRelease] && !strings.Contains(request, "kustomization") {
		delete(wanted, Flux)
	}
	if len(wanted) == 0 {
		return p, errors.New("mention Git, Docker, Kubernetes, Helm, a rollout, Terraform, OpenTofu, Ansible, Argo CD or Flux")
	}
	for _, target := range []string{opts.Context, opts.Snapshots, opts.TerraformFile, opts.OpenTofuFile, opts.AnsibleFile} {
		if strings.IndexFunc(target, unicode.IsControl) >= 0 {
			return p, errors.New("invalid target")
		}
	}
	if opts.Namespace == "" {
		opts.Namespace = "default"
	}
	if !source.ValidNamespace(opts.Namespace) {
		return p, errors.New("invalid namespace")
	}
	if opts.Snapshots != "" && opts.Context != "" {
		return p, errors.New("choose --snapshots or --context")
	}
	if opts.Snapshots != "" && (wanted[Git] || wanted[Docker]) {
		return p, errors.New("snapshot plans cannot include live Git or Docker checks")
	}
	for _, k := range []Kind{Terraform, OpenTofu, Ansible} {
		path := opts.file(k)
		if wanted[k] && (path == "" || path == "-") {
			return p, fmt.Errorf("supply --%s FILE for this plan", k)
		}
		if path != "" && !wanted[k] {
			return p, fmt.Errorf("mention %s to include --%s FILE", k, k)
		}
	}
	if opts.Name != "" && !(wanted[ArgoCD] || wanted[Flux] || wanted[HelmRelease]) {
		return p, errors.New("--name requires Argo CD, Flux or HelmRelease in the request")
	}
	p.opts = opts
	for _, k := range []Kind{Git, Docker, Pods, Events, Releases, Terraform, OpenTofu, Ansible, ArgoCD, Flux, HelmRelease} {
		if !wanted[k] {
			continue
		}
		var target string
		switch k {
		case Git:
			target = "tracked changes against HEAD in the current repository"
		case Docker:
			target = "all containers in the current Docker context"
		case Terraform, OpenTofu, Ansible:
			target = opts.file(k)
		default:
			if opts.Snapshots != "" {
				target = filepath.Join(opts.Snapshots, string(k)+".json")
			} else {
				target = opts.Context
				if target == "" {
					target = "<supply --context to run>"
				}
			}
			target += " (namespace: " + opts.Namespace + ")"
			if k == ArgoCD || k == Flux || k == HelmRelease {
				if opts.Name == "" {
					return p, errors.New("supply --name WORKLOAD for GitOps checks")
				}
				if err := source.ValidateGitOps(string(k), opts.Namespace, opts.Name); err != nil {
					return p, err
				}
				target += " workload: " + opts.Name
			}
		}
		p.Steps = append(p.Steps, Step{Kind: k, Target: target, Status: "planned"})
	}
	return p, nil
}

func (o Options) file(k Kind) string {
	switch k {
	case Terraform:
		return o.TerraformFile
	case OpenTofu:
		return o.OpenTofuFile
	case Ansible:
		return o.AnsibleFile
	default:
		return ""
	}
}

type Result struct {
	Steps    []Step              `json:"steps"`
	Findings []analysis.Finding  `json:"findings"`
	Evidence []analysis.Evidence `json:"evidence,omitempty"`
	analysis.Infrastructure
}

func (p Plan) collect(ctx context.Context, k Kind) (string, error) {
	switch k {
	case Git:
		return source.Diff(ctx, false, "")
	case Docker:
		return source.Snapshot(ctx, "docker", "")
	case Terraform, OpenTofu, Ansible:
		return source.Read(p.opts.file(k), nil)
	case Pods, Events, Releases, ArgoCD, Flux, HelmRelease:
		if p.opts.Snapshots != "" {
			return source.Read(filepath.Join(p.opts.Snapshots, string(k)+".json"), nil)
		}
		if k == ArgoCD || k == Flux || k == HelmRelease {
			return source.GitOps(ctx, string(k), p.opts.Context, p.opts.Namespace, p.opts.Name)
		}
		return source.Cluster(ctx, string(k), p.opts.Context, p.opts.Namespace)
	default:
		return "", errors.New("unknown check")
	}
}

func (p Plan) Run(ctx context.Context) (Result, error) {
	if err := p.ValidateRun(); err != nil {
		return Result{}, err
	}
	return p.execute(ctx, p.collect)
}

func (p Plan) ValidateRun() error {
	for _, s := range p.Steps {
		switch s.Kind {
		case Pods, Events, Releases, ArgoCD, Flux, HelmRelease:
			if p.opts.Context == "" && p.opts.Snapshots == "" {
				return errors.New("provide --context NAME for live cluster checks or --snapshots DIR for local snapshots")
			}
		}
	}
	return nil
}

func (p Plan) execute(ctx context.Context, collect func(context.Context, Kind) (string, error)) (Result, error) {
	r := Result{Steps: append([]Step(nil), p.Steps...), Findings: []analysis.Finding{}}
	var cluster analysis.Cluster
	var terraformData string
	var failed int
	for i := range r.Steps {
		s := &r.Steps[i]
		if ctx.Err() != nil {
			s.Status = "skipped"
			continue
		}
		data, err := collect(ctx, s.Kind)
		var findings []analysis.Finding
		if err == nil {
			switch s.Kind {
			case Git:
				findings, err = analysis.Review(data)
			case Docker:
				findings = analysis.Diagnose(data, true)
			case Terraform:
				r.Terraform, err = analysis.Terraform(data)
				if err == nil && p.opts.OpenTofuFile != "" {
					terraformData = data
				}
			case OpenTofu:
				if terraformData != "" {
					r.Comparison, err = analysis.ComparePlans(terraformData, data)
					if err == nil {
						r.OpenTofu = &r.Comparison.OpenTofu
					}
				} else {
					r.OpenTofu, err = analysis.OpenTofu(data)
				}
			case Ansible:
				r.Ansible, err = analysis.Ansible(data)
			case ArgoCD, Flux, HelmRelease:
				var summary *analysis.GitOpsSummary
				summary, err = analysis.GitOps(data, string(s.Kind), p.opts.Namespace, p.opts.Name)
				if err == nil {
					r.GitOps = append(r.GitOps, summary)
				}
			default:
				err = cluster.Add(string(s.Kind), data)
			}
		}
		if err != nil {
			s.Status, s.Error = "failed", err.Error()
			failed++
			continue
		}
		s.Status = "ok"
		r.Findings = append(r.Findings, findings...)
	}
	evidence, findings := cluster.Correlate(p.opts.Namespace)
	r.Evidence = evidence
	r.Findings = append(r.Findings, findings...)
	r.Findings = append(r.Findings, r.Infrastructure.Findings()...)
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	if failed > 0 {
		return r, fmt.Errorf("%d of %d checks failed; report is incomplete", failed, len(r.Steps))
	}
	return r, nil
}
