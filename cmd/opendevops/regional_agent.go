package main

import (
	"context"
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func regionalRequested(fs *flag.FlagSet) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if strings.HasPrefix(f.Name, "regional-") {
			found = true
		}
	})
	return found
}

// regionalInvestigation is a one-shot, read-only scope. It cannot inherit
// saved targets, enter a workflow or interpret model arguments as paths.
func (c *chat) regionalInvestigation(ctx context.Context, fs *flag.FlagSet, options releaseOptions, provider string) (code int) {
	parent := ctx
	defer func() {
		state := "completed"
		if code != 0 {
			state = "stopped"
		} else if options.pause != "" {
			state = "paused"
		}
		if parent.Err() != nil {
			state = "cancelled"
		}
		fmt.Fprintln(c.prompts, "Task state:", state)
	}()

	fail := func(msg string) int { fmt.Fprintln(c.prompts, "opendevops:", msg); return 2 }
	invalid := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "regional-project", "regional-env", "regional-event", "regional-snapshot", "regional-live", "regional-recheck", "provider", "agent", "regional-pause", "regional-resume", "regional-calls", "regional-output-tokens", "regional-max-micros", "regional-call-micros":
			if (f.Name == "regional-pause" || f.Name == "regional-resume") && f.Value.String() == "" {
				invalid = true
			}
		default:
			invalid = true
		}
	})
	question := strings.TrimSpace(fs.Arg(0))
	if invalid || !c.agent || !options.valid(fs) || question == "" || len(question) > 16<<10 || strings.ContainsAny(question, "\r\n") || provider != "offline" && provider != "local" && provider != "openai" {
		return fail("use only --agent --provider offline|local|openai --regional-snapshot FILE or --regional-live FILE and one question")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if options.live != "" {
		fmt.Fprintln(c.prompts, "Live investigation | scope file only, separate approval for each service. No changes.")
	} else {
		fmt.Fprintln(c.prompts, "Regional release investigation | one local snapshot, no live infrastructure or changes.")
	}
	if options.pause != "" {
		fmt.Fprintln(c.prompts, "Pause after evidence collection and create a new checkpoint. No model request.")
	} else if provider != "offline" {
		fmt.Fprintf(c.prompts, "Send your question and selected status labels to %s. Keep identifiers and secrets out of the question.\n", provider)
	}
	answer, err := c.read(ctx, "Read input and proceed? Type yes: ")
	if err != nil || answer != "yes" || ctx.Err() != nil {
		return fail("investigation cancelled")
	}
	if options.resume != "" {
		previous, e := readCheckpoint(options.resume)
		if e != nil {
			return fail("invalid checkpoint")
		}
		options.prior = &previous
	}
	var scope source.RegionalScope
	var evidence analysis.RegionalEvidence
	label := "Regional snapshot | historical observations only"
	if options.live != "" {
		label = "Regional live reads | point-in-time observations only"
		scope, evidence, err = c.releaseLive(ctx, options, source.ReadRegionalApproved)
		if err != nil {
			return fail(err.Error())
		}
	} else {
		path := options.snapshot
		scope, evidence, err = decodeRegional(source.ReadSnapshot(filepath.Dir(path), filepath.Base(path)))
		if err != nil {
			return fail("invalid or unreadable snapshot")
		}
	}
	checks := regionalChecks(scope, evidence)
	record := checkpointFor(scope, evidence, checks, options.live != "", time.Now())
	if ctx.Err() != nil {
		return fail("investigation cancelled")
	}
	if previous := options.prior; previous != nil {
		if !previous.validFor(record.Scope, record.Recorded) || previous.Identity != record.Identity {
			return fail("checkpoint expired or target changed")
		}
		if previous.Evidence == record.Evidence {
			fmt.Fprintln(c.prompts, "Resumed | evidence unchanged")
		} else {
			fmt.Fprintln(c.prompts, "Resumed | evidence changed, verify service health separately")
		}
	}
	if options.projectEvent != "" {
		if err := options.compareHistory(c.prompts, checks); err != nil {
			return fail("project history unavailable")
		}
	}
	reportRelease(c.prompts, checks, record)
	var available []planner.Kind
	fmt.Fprintln(c.out, label)
	for _, v := range checks {
		k := planner.ReleaseSection(v)
		if k == "" {
			return fail("unsupported regional evidence")
		}
		if !slices.Contains(available, k) {
			available = append(available, k)
		}
		fmt.Fprintf(c.out, "%s: %s %s\n", v.Source, v.State, v.Next)
	}
	if options.pause != "" {
		if record.write(options.pause) != nil {
			return fail("checkpoint creation failed; use a new path")
		}
		fmt.Fprintln(c.prompts, "Task paused | expires in one hour")
		return 0
	}
	if provider == "offline" {
		return 0
	}
	if !options.canRequest(0) {
		return fail("model budget exhausted; local observations retained")
	}
	cfg, err := settings()
	if err != nil {
		return fail("model settings unavailable")
	}
	cfg, err = cfg.ChatModel(provider)
	if err != nil {
		return fail("model configuration unavailable")
	}
	_, decide, err := clients(cfg)
	if err != nil {
		return fail("model unavailable")
	}
	var used []string
	var history strings.Builder
	fmt.Fprintf(&history, "Question: %s\n%s. Inspect the relevant sections before answering.\n", question, label)
	for n := 0; n <= maxBatches; n++ {
		if ctx.Err() != nil {
			return fail("investigation cancelled")
		}
		if !options.canRequest(n) {
			return fail("model budget exhausted; local observations retained")
		}
		decision, e := decide(ctx, history.String(), slices.Clone(available), false)
		if e != nil {
			return fail("model request failed; local observations retained")
		}
		if ctx.Err() != nil {
			return fail("investigation cancelled")
		}
		if decision.Workflow != "" {
			return fail("workflows disabled for snapshots")
		}
		if len(decision.Checks) == 0 {
			if n == 0 || strings.TrimSpace(decision.Text) == "" {
				return fail("no grounded model assessment")
			}
			fmt.Fprintln(c.out, "Model advice only | no automatic cause or recovery verdict")
			fmt.Fprintln(c.out, "Evidence supplied:", strings.Join(used, ", "))
			fmt.Fprintln(c.out, "Model assessment | verify before acting")
			printAdvice(c.out, &decision.Advice)
			return 0
		}
		if decision.Text != "" || !planner.RegionalBatch(decision.Checks) {
			return fail("invalid regional request")
		}
		for _, k := range decision.Checks {
			i := slices.Index(available, k)
			if i < 0 {
				return fail("repeated or unavailable regional section")
			}
			available = slices.Delete(available, i, i+1)
			fmt.Fprintf(c.prompts, "Inspect %s\n", k)
			fmt.Fprintf(&history, "%s:\n", k)
			for _, v := range checks {
				if planner.ReleaseSection(v) == k {
					used = append(used, v.Source+"="+v.State)
					fmt.Fprintf(&history, "%s=%s\n", v.Source, v.State)
				}
			}
		}
	}
	return fail("investigation budget exhausted")
}
