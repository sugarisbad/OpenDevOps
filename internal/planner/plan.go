// Package planner maps English and Russian intent to a closed set of read-only checks.
package planner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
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
	Prometheus  Kind = "prometheus"
	Loki        Kind = "loki"
	Grafana     Kind = "grafana"
)

var checkOrder = slices.Concat(
	[]Kind{Git, Docker, Pods, Events, Releases, Terraform, OpenTofu, Ansible, ArgoCD, Flux, HelmRelease, Prometheus, Loki, Grafana},
	cloudKinds, []Kind{Service, Disk, Pressure},
)

// Kinds returns the public read-only catalog in execution order.
func Kinds() []Kind { return slices.Clone(checkOrder) }

type Options struct {
	CloudOptions
	SSH                                          source.SSHScope
	DockerContext                                string
	LinuxSnapshots                               string
	Namespace, Context, Snapshots, TerraformFile string
	OpenTofuFile, AnsibleFile, Name              string
	PrometheusURL, LokiURL, GrafanaURL           string
	Window                                       time.Duration
	Limit                                        int
	Until                                        string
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
	end   time.Time
}

// Go's regexp \b only recognizes ASCII word boundaries.
func words(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^\pL\pN_])(?:` + pattern + `)(?:$|[^\pL\pN_])`)
}

var intents = []struct {
	pattern *regexp.Regexp
	kinds   []Kind
}{
	{words(`git|diff|patch|code changes|commit|pull request|` +
		`(гит|дифф?|патч|коммит)(а|ы|и|ов|ей|е)?|репозитори(й|я|и|ев|ях)|изменения (в коде|кода)`), []Kind{Git}},
	{words(`docker|containers?|(докер|контейнер)(а|у|е|ом|ы|ов|ам|ами|ах)?`), []Kind{Docker}},
	// Bare "под" is also the preposition "under".
	{words(`kubernetes|k8s|pods?|kubectl|events?|crashloopbackoff|` +
		`(кубер(нет[еи]?с)?|кластер)(а|е|ы|ов)?|под(а|у|е|ом|ы|ов|ам|ами|ах)|событи(е|я|й|ях)`), []Kind{Pods, Events}},
	{words(`helm|releases?|charts?|(хель?м|релиз|чарт)(а|у|е|ом|ы|ов|ам|ами|ах)?`), []Kind{Releases}},
	{words(`deployments?|deploy|rollouts?|upgrades?|депло(й|я|ю|е|ем|и|ев)|` +
		`(деплоймент|роллаут)(а|е|ы|ов)?|выкатк(а|и|у|е|ой)|(разв[её]ртывани|обновлени)(е|я|ю|ем|и|й)`), []Kind{Pods, Events, Releases}},
	{regexp.MustCompile(`\b(terraform|tfplan)\b`), []Kind{Terraform}},
	{regexp.MustCompile(`\b(opentofu|tofu)\b`), []Kind{OpenTofu}},
	{regexp.MustCompile(`\bansible\b`), []Kind{Ansible}},
	{regexp.MustCompile(`\bargo[ -]?cd\b`), []Kind{ArgoCD}},
	{regexp.MustCompile(`\b(flux|fluxcd|kustomization)\b`), []Kind{Flux}},
	{regexp.MustCompile(`\bhelmrelease\b`), []Kind{HelmRelease}},
	{words(`prometheus|промете(й|я|е)`), []Kind{Prometheus}},
	{words(`loki|локи`), []Kind{Loki}},
	{words(`grafana|графан(а|е|у|ы)`), []Kind{Grafana}},
	{words(`aws|ec2|amazon web services`), []Kind{AWS}},
	{words(`gcp|gce|google cloud`), []Kind{GCP}},
	{words(`azure|ажур(е|а)?`), []Kind{Azure}},
	{words(`yandex|яндекс(а|е)?|yc`), []Kind{Yandex}},
	{words(`selectel|селектел(а|е)?`), []Kind{Selectel}},
	{words(`vk|вк`), []Kind{VK}},
}

// Match returns built-in checks in plan order. Generic terms like "logs"
// only select services already attached to this invocation.
func (o Options) Match(request string) []Kind {
	wanted := map[Kind]bool{}
	request = strings.ToLower(request)
	for _, intent := range intents {
		if intent.pattern.MatchString(request) {
			for _, k := range intent.kinds {
				wanted[k] = true
			}
		}
	}
	for k, pattern := range telemetryTerms {
		if o.HasTelemetry(k) && pattern.MatchString(request) {
			wanted[k] = true
		}
	}
	// "Check Yandex VMs" must not also select other attached providers.
	if vmTerms.MatchString(request) && !slices.ContainsFunc(cloudKinds, func(k Kind) bool { return wanted[k] }) {
		for _, k := range cloudKinds {
			// Include partial scopes so validation reports missing flags
			// instead of silently omitting a requested provider.
			scope, _, _ := o.scope(k)
			if o.CloudSnapshots != "" || scope.Account != "" || scope.Location != "" {
				wanted[k] = true
			}
		}
	}
	o.matchLinux(request, wanted)
	// "Flux HelmRelease" describes one resource, not a second Kustomization.
	if wanted[HelmRelease] && !strings.Contains(request, "kustomization") {
		delete(wanted, Flux)
	}
	return ordered(wanted)
}

var directAction = regexp.MustCompile(`^(check|inspect|investigate|review|compare|diagnose|проверь|проверьте|посмотри|сравни|исследуй|проанализируй)\s`)
var qualifier = words(`no|not|except|without|exclude|skip|only|instead|don't|never|не|нет|только|кроме|исключая|без`)
var failure = words(`fail(ed|ing)?|unhealthy|crash(ing|ed)?|stuck|упал(а|и)?|падает|падают|завис(ла|ли)?|сломал(ся|ась|ись)`)

// DirectMatch keeps simple explicit requests reliable even on a small model.
// General questions and qualified requests need interpretation instead.
func (o Options) DirectMatch(request string) []Kind {
	text := strings.ToLower(strings.TrimSpace(request))
	why := strings.HasPrefix(text, "why ") || strings.HasPrefix(text, "почему ")
	if qualifier.MatchString(text) || !(directAction.MatchString(text) || (why && failure.MatchString(text))) {
		return nil
	}
	return o.Match(text)
}

func ordered(wanted map[Kind]bool) []Kind {
	var kinds []Kind
	for _, k := range checkOrder {
		if wanted[k] {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// Build does no I/O. Only caller-supplied options provide target parameters.
func Build(request string, opts Options) (Plan, error) {
	return Select(opts.Match(request), opts)
}

// Select validates explicit check kinds and builds a read-only preview without I/O.
func Select(kinds []Kind, opts Options) (Plan, error) {
	var p Plan
	if err := ValidateKinds(kinds); err != nil {
		return p, err
	}
	wanted := map[Kind]bool{}
	for _, k := range kinds {
		wanted[k] = true
	}
	return build(wanted, opts)
}

// ValidateKinds rejects an entire proposal before asking for any target input.
func ValidateKinds(kinds []Kind) error {
	if len(kinds) == 0 {
		return errors.New("mention Git, Docker, Kubernetes, Helm, a rollout, Terraform, OpenTofu, Ansible, Argo CD, Flux, Prometheus, Loki, Grafana, AWS, GCP, Azure, Yandex, Selectel, VK Cloud or Linux")
	}
	for _, k := range kinds {
		if !slices.Contains(checkOrder, k) {
			return errors.New("unknown check")
		}
	}
	return nil
}

func build(wanted map[Kind]bool, opts Options) (Plan, error) {
	var p Plan
	for _, target := range []string{opts.Context, opts.Snapshots, opts.CloudSnapshots, opts.LinuxSnapshots, opts.TerraformFile, opts.OpenTofuFile, opts.AnsibleFile} {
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
	if (opts.Snapshots != "" || opts.CloudSnapshots != "" || opts.LinuxSnapshots != "") && (wanted[Git] || wanted[Docker]) {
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
	if err := opts.validateCloud(wanted); err != nil {
		return Plan{}, err
	}
	if err := p.scopeTelemetry(wanted); err != nil {
		return Plan{}, err
	}
	for _, k := range ordered(wanted) {
		var target string
		switch k {
		case Git:
			target = "tracked changes against HEAD in the current repository"
		case Docker:
			target = "all containers in the current Docker context"
			if opts.DockerContext != "" {
				if err := source.ValidateDockerContext(opts.DockerContext); err != nil {
					return Plan{}, err
				}
				target = "all containers in Docker context " + opts.DockerContext
			}
		case Terraform, OpenTofu, Ansible:
			target = opts.file(k)
		case Prometheus, Loki, Grafana:
			target = p.telemetryTarget(k)
		case AWS, GCP, Azure, Yandex, Selectel, VK:
			target = opts.cloudTarget(k)
		case Service, Disk, Pressure:
			if err := opts.linuxScope(k); err != nil {
				return Plan{}, err
			}
			target = opts.linuxTarget(k)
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
					return Plan{}, errors.New("supply --name WORKLOAD for GitOps checks")
				}
				if err := source.ValidateGitOps(string(k), opts.Namespace, opts.Name); err != nil {
					return Plan{}, err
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
	Steps     []Step                `json:"steps"`
	Findings  []analysis.Finding    `json:"findings"`
	Evidence  []analysis.Evidence   `json:"evidence,omitempty"`
	Telemetry []analysis.Telemetry  `json:"telemetry,omitempty"`
	Inventory []analysis.Inventory  `json:"inventory,omitempty"`
	Linux     []analysis.LinuxCheck `json:"linux,omitempty"`
	analysis.Infrastructure
}

func (p Plan) collect(ctx context.Context, k Kind) (string, error) {
	switch k {
	case Git:
		return source.Diff(ctx, false, "")
	case Docker:
		return source.Docker(ctx, p.opts.DockerContext)
	case Terraform, OpenTofu, Ansible:
		return source.Read(p.opts.file(k), nil)
	case Service, Disk, Pressure:
		if p.opts.LinuxSnapshots != "" {
			return source.Read(p.opts.linuxTarget(k), nil)
		}
		return source.SSH(ctx, string(k), p.opts.SSH)
	case AWS, GCP, Azure, Yandex, Selectel, VK:
		if p.opts.CloudSnapshots != "" {
			return source.Read(p.opts.cloudTarget(k), nil)
		}
		scope, _, _ := p.opts.scope(k)
		return source.Inventory(ctx, string(k), scope)
	case Prometheus, Loki, Grafana:
		if p.opts.Snapshots != "" {
			return source.Read(filepath.Join(p.opts.Snapshots, string(k)+".json"), nil)
		}
		return source.Telemetry(ctx, string(k), p.opts.Endpoint(k), p.opts.Namespace, p.end.Add(-p.opts.Window), p.end, p.opts.Limit)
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
	// All sources in a confirmed batch share one end time.
	if p.end.IsZero() {
		p.end = time.Now().UTC().Truncate(time.Second)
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
		if _, ok := telemetryTerms[s.Kind]; ok {
			s.Target = p.telemetryTarget(s.Kind)
		}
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
			case Service, Disk, Pressure:
				var summary analysis.LinuxCheck
				summary, err = analysis.ParseLinux(string(s.Kind), data)
				if err == nil {
					r.Linux = append(r.Linux, summary)
					findings = summary.Findings()
				}
			case AWS, GCP, Azure, Yandex, Selectel, VK:
				var summary analysis.Inventory
				summary, err = analysis.ParseInventory(string(s.Kind), data)
				if err == nil {
					r.Inventory = append(r.Inventory, summary)
					findings = summary.Findings()
				}
			case ArgoCD, Flux, HelmRelease:
				var summary *analysis.GitOpsSummary
				summary, err = analysis.GitOps(data, string(s.Kind), p.opts.Namespace, p.opts.Name)
				if err == nil {
					r.GitOps = append(r.GitOps, summary)
				}
			case Prometheus, Loki, Grafana:
				var summary analysis.Telemetry
				summary, err = analysis.ParseTelemetry(string(s.Kind), data, p.opts.Namespace, p.end.Add(-p.opts.Window), p.end, p.opts.Limit)
				if err == nil {
					r.Telemetry = append(r.Telemetry, summary)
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
	r.Findings = append(r.Findings, analysis.CorrelateTelemetry(r.Evidence, r.Telemetry)...)
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	if failed > 0 {
		return r, fmt.Errorf("%d of %d checks failed; report is incomplete", failed, len(r.Steps))
	}
	return r, nil
}
