package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/team"
)

const (
	sessionLimit = 5 * time.Minute
	maxChecks    = 32
)

type permissions struct {
	allow  []planner.Kind
	budget int
}

func (p *permissions) flags(fs *flag.FlagSet) {
	fs.IntVar(&p.budget, "budget", 12, "shared check limit (1 to 32)")
	fs.Func("allow", "required comma-separated list of permitted checks", func(text string) error {
		if len(p.allow) > 0 {
			return errors.New("supply --allow only once")
		}
		for name := range strings.SplitSeq(text, ",") {
			k := planner.Kind(name)
			if !slices.Contains(planner.Kinds(), k) || slices.Contains(p.allow, k) {
				return errors.New("expected unique, known check names")
			}
			p.allow = append(p.allow, k)
		}
		return nil
	})
}

func (p permissions) validate() error {
	if len(p.allow) == 0 {
		return errors.New("provide explicit permissions with --allow CHECKS")
	}
	if p.budget < 1 || p.budget > maxChecks {
		return errors.New("--budget must be between 1 and 32")
	}
	return nil
}

type teamReport struct {
	Command      string                        `json:"command"`
	Status       string                        `json:"status"`
	Budget       int                           `json:"budget"`
	Assignments  []team.Assignment             `json:"assignments"`
	Results      []team.Summary                `json:"results,omitempty"`
	Coordination *team.Coordination            `json:"coordination,omitempty"`
	Advice       map[team.Role]*advisor.Advice `json:"advice,omitempty"`
}

func runTeam(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("team", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: opendevops team --allow CHECKS [--run] [flags] "REQUEST"`)
		fs.PrintDefaults()
	}
	var opts planner.Options
	var grant permissions
	targetFlags(fs, &opts)
	saved := savedFlag(fs, false)
	grant.flags(fs)
	execute := fs.Bool("run", false, "confirm all assignments before parallel collection")
	asJSON := fs.Bool("json", false, "write an aggregate JSON report")
	gate := fs.Bool("fail-on-finding", false, "exit 1 for any finding")
	question := fs.String("ask", "", "send this question and each role's own counts in separate model calls")
	provider := fs.String("provider", "offline", "offline, local or openai; choose explicitly with --ask")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	if err := grant.validate(); err != nil {
		return fail(err)
	}
	if fs.NArg() != 1 || len(fs.Arg(0)) > 4096 {
		return fail(errors.New("quote one request of up to 4096 bytes"))
	}
	if (*gate || *question != "") && !*execute {
		return fail(errors.New("--ask and --fail-on-finding require --run"))
	}
	if *question == "" && *provider != "offline" {
		return fail(errors.New("--provider requires an explicit --ask question"))
	}
	if *question != "" && (*provider != "local" && *provider != "openai" || strings.TrimSpace(*question) == "" || len(*question) > 4096) {
		return fail(errors.New("use --ask QUESTION (up to 4096 bytes) with --provider local or openai"))
	}
	if err := savedTargets(fs, &opts, *saved); err != nil {
		return fail(err)
	}
	checks := opts.Match(fs.Arg(0))
	if len(checks) > grant.budget {
		return fail(errors.New("assignments exceed the shared check budget"))
	}
	p, err := team.Build(opts, checks, grant.allow)
	if err != nil {
		return fail(err)
	}
	r := teamReport{Command: "team", Status: "preview", Assignments: p.Assignments(), Budget: grant.budget}
	if *execute {
		if err := p.ValidateRun(); err != nil {
			return fail(err)
		}
		r.preview(stderr, p.Steps())
		if *question != "" {
			fmt.Fprintf(stderr, "%s: send --ask and each specialist's own aggregate findings separately (%d calls maximum).\n", *provider, len(r.Assignments))
		}
		ctx, cancel := context.WithTimeout(ctx, sessionLimit)
		defer cancel()
		fmt.Fprint(stderr, "Run these assignments? Type yes to continue: ")
		approved := confirmed(ctx, in)
		fmt.Fprintln(stderr)
		if !approved {
			return fail(errors.New("cancelled before collection"))
		}
		err = r.collect(ctx, p, *provider, *question)
	}
	if *asJSON {
		if e := json.NewEncoder(out).Encode(r); e != nil {
			return fail(e)
		}
	} else if !*execute {
		r.preview(out, p.Steps())
		fmt.Fprintln(out, "Preview only. Add --run before the request to confirm and collect.")
	} else {
		r.print(out)
	}
	if err != nil {
		return fail(err)
	}
	if *gate && slices.ContainsFunc(r.Results, func(s team.Summary) bool { return len(s.Rules) > 0 }) {
		return 1
	}
	return 0
}

func (r *teamReport) collect(ctx context.Context, p team.Plan, provider, question string) error {
	observations, err := p.Run(ctx)
	for _, o := range observations {
		r.Results = append(r.Results, team.Summarize(o))
	}
	c := team.Coordinate(observations)
	r.Coordination = &c
	if err == nil && question != "" {
		err = r.explain(ctx, provider, question)
	}
	r.Status = "complete"
	if err != nil {
		r.Status = "incomplete"
	}
	return err
}

func (r teamReport) preview(w io.Writer, steps []planner.Step) {
	fmt.Fprintf(w, "Team | %d/%d checks | 5 minutes\n", len(steps), r.Budget)
	for _, a := range r.Assignments {
		fmt.Fprintf(w, "  %s: %v\n", a.Role, a.Checks)
	}
	printSteps(w, steps)
}

func (r teamReport) print(w io.Writer) {
	fmt.Fprintln(w, "Team |", r.Status)
	for _, s := range r.Results {
		fmt.Fprintf(w, "%s %v\n", s.Role, s.Checks)
		for _, id := range slices.Sorted(maps.Keys(s.Rules)) {
			fmt.Fprintf(w, "  %s × %d: %s\n", id, s.Rules[id], analysis.RuleTitle(id))
		}
		if len(s.Rules) == 0 && len(s.Failed) == 0 {
			fmt.Fprintln(w, "  No matching rules.")
		}
		if len(s.Failed) > 0 {
			fmt.Fprintln(w, "  Failed or skipped:", s.Failed)
		}
		if a := r.Advice[s.Role]; a != nil {
			printAdvice(w, a)
		}
	}
	if n := r.Coordination.DeployedWithSymptoms; n > 0 {
		fmt.Fprintf(w, "Conflicting signals: %d pod(s) with symptoms linked to deployed Helm releases. Verify pod readiness and timing separately.\n", n)
	}
	if n := r.Coordination.CorrelatedPods; n > 0 {
		fmt.Fprintf(w, "OBS003: %d pod name match(es) across symptoms, scrape failures and log errors. Verify identity and timing.\n", n)
	}
}

func (r *teamReport) explain(ctx context.Context, provider, question string) error {
	cfg, err := settings()
	if err != nil {
		return err
	}
	cfg, err = cfg.ChatModel(provider)
	if err != nil {
		return err
	}
	complete, _, err := clients(cfg)
	if err != nil {
		return err
	}
	r.Advice = make(map[team.Role]*advisor.Advice)
	// Only the explicit question is shared. Never pass another role's
	// conversation, model output, target, or raw observations into this call.
	for _, s := range r.Results {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		counts := map[string]int{}
		for id, n := range s.Rules {
			counts[id+" "+analysis.RuleTitle(id)] = n
		}
		data, _ := json.Marshal(counts)
		summary := fmt.Sprintf("Your specialist role: %s. Checks: %v. Rule counts: %s. Stay within this scope; empty counts do not prove health.", s.Role, s.Checks, data)
		advice, err := complete.Explain(ctx, question, summary)
		if err != nil {
			return err
		}
		r.Advice[s.Role] = advice
	}
	return ctx.Err()
}
