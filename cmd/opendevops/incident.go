package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"github.com/sugarisbad/OpenDevOps/v2/internal/team"
)

type incidentOptions struct {
	change.Request
	permissions
	opts                 planner.Options
	run, remediate, json bool
	provider, question   string
}

type incidentReport struct {
	Command      string            `json:"command"`
	Status       string            `json:"status"`
	From         int               `json:"from"`
	To           int               `json:"to"`
	Engine       string            `json:"engine,omitempty"`
	Remediate    bool              `json:"remediate"`
	Replay       bool              `json:"replay"`
	Assignments  []team.Assignment `json:"assignments"`
	Observed     *int              `json:"observed,omitempty"`
	DesiredDelta *int              `json:"desired_delta,omitempty"`
	Before       *teamReport       `json:"before,omitempty"`
	Change       *change.Result    `json:"change,omitempty"`
	After        *teamReport       `json:"after,omitempty"`
	RuleDelta    map[string]int    `json:"rule_delta,omitempty"`
}

func (o *incidentOptions) parse(args []string, stderr io.Writer) (team.Plan, error) {
	fs := flag.NewFlagSet("incident", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: opendevops incident (--context NAME | --snapshots DIR) --namespace NS --deployment NAME --from N --to N --allow pods,events [--run] [--remediate] "Check Kubernetes"
Preview by default. Collection and a live scale change require separate confirmations.`)
		fs.PrintDefaults()
	}
	o.flags(fs)
	saved := savedFlag(fs, false)
	targets := flag.NewFlagSet("targets", flag.ContinueOnError)
	targetFlags(targets, &o.opts)
	o.opts.Namespace = ""
	for _, name := range []string{"context", "namespace", "snapshots", "name", "prometheus", "loki", "grafana", "until", "window", "limit"} {
		f := targets.Lookup(name)
		fs.Var(f.Value, name, f.Usage)
	}
	fs.StringVar(&o.Target.Name, "deployment", "", "explicit Deployment for the desired replica comparison")
	for _, count := range []struct {
		name, description string
		value             *int
	}{
		{"from", "expected current desired replicas (1 to 100)", &o.From},
		{"to", "operator-specified target replicas (1 to 100)", &o.To},
	} {
		fs.Func(count.name, count.description, func(v string) error {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 100 || *count.value != 0 {
				return errors.New("supply one decimal count between 1 and 100")
			}
			*count.value = n
			return nil
		})
	}
	fs.Func("engine", "optional terraform or ansible patch engine for live remediation", func(v string) error {
		if o.Engine != "" || v == "" {
			return errors.New("select one patch engine")
		}
		o.Engine = v
		return nil
	})
	fs.BoolVar(&o.run, "run", false, "confirm diagnosis before collecting")
	fs.BoolVar(&o.remediate, "remediate", false, "review a live scale change and repeat checks after verification or recovery")
	fs.BoolVar(&o.json, "json", false, "write an aggregate JSON report")
	fs.StringVar(&o.provider, "provider", "offline", "offline, local or openai")
	fs.StringVar(&o.question, "ask", "", "send this question and each specialist's initial counts separately")
	var empty team.Plan
	if err := fs.Parse(args); err != nil {
		return empty, err
	}
	if err := savedTargets(fs, &o.opts, *saved); err != nil {
		return empty, err
	}
	if err := o.validate(); err != nil {
		return empty, err
	}
	if fs.NArg() != 1 || len(fs.Arg(0)) > 4096 {
		return empty, errors.New("quote one investigation request of up to 4096 bytes")
	}
	return o.build(o.opts.Match(fs.Arg(0)))
}

func (o *incidentOptions) build(checks []planner.Kind) (team.Plan, error) {
	var empty team.Plan
	if o.remediate && (!o.run || o.opts.Snapshots != "") {
		return empty, errors.New("--remediate requires --run with a live --context")
	}
	if o.opts.Until != "" && o.opts.Snapshots == "" {
		return empty, errors.New("use --until only with snapshots; live checks use a fresh window")
	}
	if o.run && !o.remediate && o.Engine != "" {
		return empty, errors.New("an engine requires --remediate for live execution")
	}
	if o.question != "" {
		if !o.run || (o.provider != "local" && o.provider != "openai") || len(o.question) > 4096 || strings.TrimSpace(o.question) == "" {
			return empty, errors.New("use --ask QUESTION (up to 4096 bytes) with --run and --provider local or openai")
		}
	} else if o.provider != "offline" {
		return empty, errors.New("--provider requires an explicit --ask question")
	}
	o.Target.Context, o.Target.Namespace = o.opts.Context, o.opts.Namespace
	if o.opts.Snapshots != "" {
		if o.opts.Context != "" || o.Engine != "" {
			return empty, errors.New("snapshot replay cannot select a live context or engine")
		}
		o.Target.Context = "snapshot"
	}
	if err := o.Request.Validate(); err != nil {
		return empty, err
	}
	for _, k := range o.allow {
		if !slices.Contains(team.Allowed(team.Rollout), k) && !slices.Contains(team.Allowed(team.Telemetry), k) {
			return empty, errors.New("incident supports rollout and telemetry checks only")
		}
	}
	if !slices.Contains(checks, planner.Pods) || !slices.Contains(checks, planner.Events) {
		return empty, errors.New("include Kubernetes or a rollout in the investigation request")
	}
	cost := len(checks)
	if o.remediate {
		cost *= 2
	}
	if cost > o.budget {
		return empty, errors.New("shared check budget must cover all diagnostic passes")
	}
	return team.Build(o.opts, checks, o.allow)
}

func runIncident(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer, cluster change.Scaler) int {
	var o incidentOptions
	p, err := o.parse(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
		return 2
	}
	return o.execute(ctx, p, in, out, stderr, cluster)
}

func (o incidentOptions) execute(ctx context.Context, p team.Plan, in io.Reader, out, stderr io.Writer, cluster change.Scaler) int {
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	var err error
	if err := p.ValidateRun(); err != nil {
		return fail(err)
	}
	r := incidentReport{Command: "incident", Status: "preview", From: o.From, To: o.To, Engine: o.Engine,
		Remediate: o.remediate, Replay: o.opts.Snapshots != "", Assignments: p.Assignments()}
	var preview strings.Builder
	fmt.Fprintln(&preview, "Deployment capacity investigation |", describeScale(o.Request))
	if r.Replay {
		fmt.Fprintln(&preview, "Read scale.json and local snapshots only.")
	}
	printSteps(&preview, p.Steps())
	fmt.Fprintf(&preview, "Shared budget: %d diagnostic checks. Read desired scale before the first pass.\n", o.budget)
	if o.remediate {
		fmt.Fprintln(&preview, "Review scale separately. Repeat these checks after a verified change or conditional recovery.")
	}
	if o.question != "" {
		fmt.Fprintf(&preview, "%s: send --ask and initial role counts separately (%d calls maximum).\n", o.provider, len(r.Assignments))
	}
	if o.run {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		if _, err := fmt.Fprint(stderr, preview.String(), "Collect this evidence? Type yes to continue: "); err != nil {
			return fail(err)
		}
		if !confirmed(ctx, in) {
			return fail(errors.New("cancelled before collection"))
		}
		fmt.Fprintln(stderr)
		err = r.investigate(ctx, o, p, cluster, in, stderr)
	}
	if o.json {
		err = errors.Join(err, json.NewEncoder(out).Encode(r))
	} else if !o.run {
		fmt.Fprint(out, preview.String(), "Preview only. Add --run for read-only diagnosis.\n")
	} else {
		fmt.Fprintln(out, "Incident |", r.Status)
		r.diagnosis(out)
		if r.Change != nil {
			fmt.Fprintln(out, "Scale:", r.Change.Status, "| plan:", r.Change.PlanID)
		}
		if r.After != nil {
			fmt.Fprintln(out, "Follow-up | desired replicas verified separately from pod readiness")
			r.After.print(out)
			if len(r.RuleDelta) > 0 {
				fmt.Fprintln(out, "Rule count changes (after minus before):", r.RuleDelta)
			}
		}
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

func (r incidentReport) diagnosis(w io.Writer) {
	if r.Observed != nil {
		fmt.Fprintf(w, "Desired replicas: observed %d, target %d, difference %+d.\n", *r.Observed, r.To, *r.DesiredDelta)
	}
	if r.Before != nil {
		r.Before.print(w)
	}
}

func (r *incidentReport) investigate(ctx context.Context, o incidentOptions, p team.Plan, cluster change.Scaler, in io.Reader, stderr io.Writer) error {
	r.Status = "incomplete"
	var state source.ScaleState
	var err error
	if r.Replay {
		state, err = source.SnapshotScale(o.opts.Snapshots, o.Target)
	} else {
		state, err = cluster.Get(ctx, o.Target)
	}
	if err != nil {
		return errors.New("cannot confirm the selected Deployment scale")
	}
	delta := o.To - state.Replicas
	r.Observed, r.DesiredDelta = &state.Replicas, &delta
	newPass := func() *teamReport { return &teamReport{Command: "team", Budget: o.budget, Assignments: r.Assignments} }
	r.Before = newPass()
	if err := r.Before.collect(ctx, p, o.provider, o.question); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !o.remediate {
		r.Status = "diagnosed"
		return nil
	}
	if state.Replicas != o.From {
		r.Status = "stale"
		return errors.New("observed desired count differs from --from; no change attempted")
	}
	// Only deterministic evidence is printed next to an approval prompt.
	// Model replies belong to the final report and never enter change review.
	var review strings.Builder
	initial := *r.Before
	initial.Advice = nil
	initial.print(&review)
	fmt.Fprintf(&review, "Observed desired replicas: %d. Namespace signals do not establish that scaling fixes them. Check ownership and capacity before approving.\n", state.Replicas)
	if _, err := io.WriteString(stderr, review.String()); err != nil {
		return err
	}
	audit, err := openScaleAudit()
	if err != nil {
		return err
	}
	runner := change.Runner{Cluster: cluster, Record: audit.Record,
		Confirm: func(ctx context.Context, p change.Review) string { return approveScale(ctx, p, in, stderr) }}
	result, runErr := runner.RunObserved(ctx, o.Request, state)
	r.Change = &result
	runErr = errors.Join(runErr, audit.Close())
	r.Status = result.Status
	if result.Status != "verified" && result.Status != "rolled_back" {
		return runErr
	}
	if ctx.Err() != nil {
		r.Status = "incomplete"
		return errors.Join(runErr, ctx.Err())
	}
	r.After = newPass()
	postErr := r.After.collect(ctx, p, "offline", "")
	if postErr != nil || (result.Status == "verified" && runErr != nil) {
		r.Status = "incomplete"
	}
	if postErr == nil {
		r.RuleDelta = ruleDifference(r.Before, r.After)
	}
	return errors.Join(runErr, postErr)
}

func ruleDifference(before, after *teamReport) map[string]int {
	counts := map[string]int{}
	add := func(pass *teamReport, sign int) {
		for _, s := range pass.Results {
			for id, n := range s.Rules {
				counts[id] += sign * n
			}
		}
		counts["OBS003"] += sign * pass.Coordination.CorrelatedPods
	}
	add(before, -1)
	add(after, 1)
	for id, n := range counts {
		if n == 0 {
			delete(counts, id)
		}
	}
	return counts
}
