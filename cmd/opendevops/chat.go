package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/sugarisbad/OpenDevOps/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/internal/planner"
)

const chatHelp = `Describe a read-only investigation, e.g. "Review my Git changes" or "Check Docker".
For Kubernetes, Helm or GitOps, supply a context or start chat with --snapshots DIR.
Use /ask QUESTION for model advice about the last report, /clear to forget it, /exit to quit.
Use /agent QUESTION for a bounded investigation with a tool-capable model.
Model setup: opendevops models, then opendevops setup --provider local --model ID.
For OpenAI, configure a key and select --provider openai. Changes require opendevops change.`

type chat struct {
	reader       *bufio.Reader
	out, prompts io.Writer
	opts         planner.Options
	complete     advisor.Complete
	decide       advisor.Decide
	agent        bool
	summary      string
}

func runChat(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	c := chat{reader: bufio.NewReaderSize(in, 16<<10), out: out, prompts: stderr}
	fs := flag.NewFlagSet("chat", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: opendevops chat [flags] ["REQUEST"]`)
		fmt.Fprintln(stderr, chatHelp)
		fs.PrintDefaults()
	}
	provider := fs.String("provider", "", "offline, local or openai (overrides the saved provider)")
	fs.BoolVar(&c.agent, "agent", false, "let the selected model propose up to three batches of checks per request")
	targetFlags(fs, &c.opts)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
		return 2
	}
	if fs.NArg() > 1 {
		return fail(errors.New("put flags first and quote one request"))
	}
	if c.opts.Snapshots != "" && c.opts.Context != "" {
		return fail(errors.New("choose --snapshots or --context"))
	}
	cfg, err := settings()
	if err != nil {
		return fail(err)
	}
	cfg, err = cfg.ChatModel(*provider)
	if err != nil {
		return fail(err)
	}
	if cfg.Provider != "offline" {
		c.complete, c.decide, err = clients(cfg)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(stderr, "Chat | %s: sends your messages and successful finding counts to the model. Keep secrets out of messages.\n", cfg.Provider)
	} else if c.agent {
		return fail(noModel)
	} else {
		fmt.Fprintln(stderr, "Chat | offline keyword checks. Use /help for model setup.")
	}
	if fs.NArg() == 1 {
		if err := c.turn(ctx, strings.TrimSpace(fs.Arg(0))); err != nil {
			return fail(err)
		}
		return 0
	}
	fmt.Fprintln(out, `OpenDevOps | Try "Check my containers", /help or /exit.`)
	status := 0
	for {
		line, err := c.read(ctx, "> ")
		if err == io.EOF || line == "/exit" || line == "/quit" {
			return status
		}
		if err != nil {
			return fail(err)
		}
		if line == "" {
			continue
		}
		status = 0
		if err := c.turn(ctx, line); err != nil {
			status = fail(err)
			if ctx.Err() != nil || errors.Is(err, bufio.ErrBufferFull) || errors.Is(err, context.DeadlineExceeded) {
				return status
			}
		}
	}
}

// Use a single bounded reader for the whole session, including confirmations.
// On interrupt the session ends, even if the terminal is blocked on input.
func (c *chat) read(ctx context.Context, prompt string) (string, error) {
	fmt.Fprint(c.prompts, prompt)
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		b, err := c.reader.ReadSlice('\n')
		done <- result{strings.TrimSpace(string(b)), err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-done:
		return r.text, r.err
	}
}

func (c *chat) turn(ctx context.Context, line string) error {
	if line == "" || len(line) > 16<<10 || strings.ContainsAny(line, "\r\n") {
		return errors.New("enter one request of up to 16 KiB")
	}
	cmd, rest, _ := strings.Cut(line, " ")
	switch cmd {
	case "/help":
		fmt.Fprintln(c.out, chatHelp)
		return nil
	case "/clear":
		c.summary = ""
		fmt.Fprintln(c.out, "Previous findings cleared.")
		return nil
	case "/agent":
		return c.investigate(ctx, rest)
	case "/ask":
		if strings.TrimSpace(rest) == "" {
			return errors.New("usage: /ask QUESTION")
		}
		return c.explain(ctx, rest)
	}
	if strings.HasPrefix(line, "/") {
		return errors.New("unknown chat command; type /help")
	}
	if c.agent {
		return c.investigate(ctx, line)
	}
	var kinds []planner.Kind
	if c.complete == nil {
		kinds = planner.Match(line)
	} else if kinds = planner.DirectMatch(line); len(kinds) == 0 {
		var err error
		kinds, err = c.complete.Route(ctx, line)
		if err != nil {
			return err
		}
		if len(kinds) == 0 {
			return c.explain(ctx, line)
		}
	} else {
		fmt.Fprintln(c.prompts, "Matched locally. After successful checks the model will explain the findings.")
	}
	result, err := c.collect(ctx, kinds)
	if err != nil {
		return err
	}
	c.summary = advisor.Summary(result.Findings)
	if c.complete != nil {
		return c.explain(ctx, line)
	}
	return nil
}

func (c *chat) collect(ctx context.Context, kinds []planner.Kind) (planner.Result, error) {
	p, err := c.plan(ctx, kinds)
	if err != nil {
		return planner.Result{}, err
	}
	printSteps(c.prompts, p.Steps)
	answer, err := c.read(ctx, "Run these checks? Type yes to continue: ")
	if err != nil && err != io.EOF {
		return planner.Result{}, err
	}
	if err != nil || answer != "yes" || ctx.Err() != nil {
		return planner.Result{}, errors.New("cancelled before collection")
	}
	c.summary = ""
	result, err := p.Run(ctx)
	printSteps(c.out, result.Steps)
	taskReport{Command: "plan", Result: result}.printResults(c.out)
	return result, err
}

func (c *chat) explain(ctx context.Context, question string) error {
	if c.complete == nil {
		return noModel
	}
	advice, err := c.complete.Explain(ctx, question, c.summary)
	if err != nil {
		return err
	}
	printAdvice(c.out, advice)
	return nil
}

// Targets are explicit input, never extracted from the request or model output.
func (c *chat) plan(ctx context.Context, kinds []planner.Kind) (planner.Plan, error) {
	if err := planner.ValidateKinds(kinds); err != nil {
		return planner.Plan{}, err
	}
	opts := c.opts
	has := func(k planner.Kind) bool { return slices.Contains(kinds, k) }
	gitops := has(planner.ArgoCD) || has(planner.Flux) || has(planner.HelmRelease)
	cluster := gitops || has(planner.Pods) || has(planner.Events) || has(planner.Releases)
	for _, field := range []struct {
		needed bool
		value  *string
		label  string
	}{
		{cluster && opts.Snapshots == "", &opts.Context, "Kubernetes context"},
		{gitops, &opts.Name, "GitOps workload name"},
		{has(planner.Terraform), &opts.TerraformFile, "Terraform JSON file"},
		{has(planner.OpenTofu), &opts.OpenTofuFile, "OpenTofu JSON file"},
		{has(planner.Ansible), &opts.AnsibleFile, "Ansible JSON file"},
	} {
		if !field.needed {
			*field.value = ""
		} else if *field.value == "" {
			text, err := c.read(ctx, field.label+" (blank cancels): ")
			if err != nil && err != io.EOF {
				return planner.Plan{}, err
			}
			if err != nil || text == "" {
				return planner.Plan{}, errors.New("cancelled before collection")
			}
			*field.value = text
		}
	}
	p, err := planner.Select(kinds, opts)
	if err == nil && c.agent {
		if cluster {
			c.opts.Context = opts.Context
		}
		if gitops {
			c.opts.Name = opts.Name
		}
	}
	return p, err
}
