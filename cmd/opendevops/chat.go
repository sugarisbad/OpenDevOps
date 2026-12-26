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

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
)

const chatHelp = `Describe a read-only investigation, e.g. "Review my Git changes" or "Check Docker".
Try "Check CI", "Create a release checklist", "Run a team investigation",
"Investigate an incident", "Scale the deployment" or "Fix the Dockerfile".
For a local project, try "Create cloud infrastructure" («Разверни инфраструктуру в облаке»).
For Yandex Cloud, try "Provision a Kubernetes cluster" or "Destroy the cluster".
Можно также сказать «Создай кластер Kubernetes» или «Удали кластер».
For an existing cluster, try "Deploy an application" or «Разверни приложение».
Try "Set up CI/CD" («Настрой CI/CD») or "Update deployment image" («Обнови образ приложения»).
Try "Set up monitoring" («Настрой мониторинг») or "Plan cluster maintenance" («Спланируй обслуживание кластера»).
Type /do to list dialogs. Supply targets separately; never put secrets in messages.
Use setup --connections in a terminal, then chat --saved to attach those live targets.
For Kubernetes, Helm or GitOps, supply a context or start chat with --snapshots DIR.
Use --prometheus, --loki and --grafana with explicit URLs or --snapshots DIR --until RFC3339.
For VM inventory, attach provider scopes or use --cloud-snapshots DIR and ask "Check VMs".
For Linux, attach an SSH host and trusted key files or use --linux-snapshots DIR and ask "Check Linux".
Use /ask QUESTION for model advice about the last report, /clear to forget it, /exit to quit.
Use /agent QUESTION for a bounded investigation with a tool-capable model.
Use /history, /save, /sessions, /resume ID or /rerun. Saving is opt-in.
Model setup: opendevops models, then opendevops setup --provider local --model ID.
For OpenAI, configure a key and select --provider openai. Writes require exact approval.`

type chat struct {
	reader       *bufio.Reader
	out, prompts io.Writer
	opts         planner.Options
	complete     advisor.Complete
	decide       advisor.Decide
	agent        bool
	provider     string
	namespaceSet bool
	stopInput    bool
	summary      string
	memory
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
	save := fs.Bool("save", false, "save new investigation history on successful exit")
	var resume *string
	fs.Func("resume", "load a saved session ID without restoring scope or approvals", func(id string) error {
		resume = &id
		return nil
	})
	fs.DurationVar(&c.ttl, "ttl", session.DefaultTTL, "lifetime of new snapshots (1h to 720h)")
	fs.BoolVar(&c.agent, "agent", false, "let the selected model propose up to three batches of checks per request")
	regional := fs.String("regional-snapshot", "", "investigate a local release snapshot with --agent and one question")
	targetFlags(fs, &c.opts)
	saved := savedFlag(fs, len(args) == 0 && automaticSetup(nil) && interactive(in, out, stderr))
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
	if regionalRequested(fs) {
		return c.regionalInvestigation(ctx, fs, *regional, *provider)
	}
	if err := savedTargets(fs, &c.opts, *saved); err != nil {
		return fail(err)
	}
	if *saved {
		fmt.Fprintln(stderr, "Using saved live connections where configured. Review each target before confirming.")
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "namespace" {
			c.namespaceSet = true
		}
	})
	if c.opts.Snapshots != "" && c.opts.Context != "" {
		return fail(errors.New("choose --snapshots or --context"))
	}
	if err := session.ValidateTTL(c.ttl); err != nil {
		return fail(err)
	}
	if resume != nil {
		if err := c.resume(*resume); err != nil {
			return fail(err)
		}
	}
	cfg, err := settings()
	if err != nil {
		return fail(err)
	}
	cfg, err = cfg.ChatModel(*provider)
	if err != nil {
		return fail(err)
	}
	c.provider = cfg.Provider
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
	finish := func(status int) int {
		if *save && status == 0 && c.dirty && ctx.Err() == nil {
			if err := c.save(); err != nil {
				return fail(err)
			}
		}
		return status
	}
	if fs.NArg() == 1 {
		if err := c.turn(ctx, strings.TrimSpace(fs.Arg(0))); err != nil {
			return fail(err)
		}
		return finish(0)
	}
	fmt.Fprintln(out, `OpenDevOps | Try "Check my containers", /help or /exit.`)
	status := 0
	for {
		line, err := c.read(ctx, "> ")
		if err == io.EOF || line == "/exit" || line == "/quit" {
			return finish(status)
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
			if c.stopInput || ctx.Err() != nil || errors.Is(err, bufio.ErrBufferFull) || errors.Is(err, context.DeadlineExceeded) {
				return status
			}
		}
	}
}

// Use a single bounded reader for the whole session, including confirmations.
// On interrupt the session ends, even if the terminal is blocked on input.
func (c *chat) read(ctx context.Context, prompt string) (string, error) {
	if _, err := fmt.Fprint(c.prompts, prompt); err != nil {
		return "", err
	}
	line, err := c.rawLine(ctx)
	return strings.TrimSpace(line), err
}

func (c *chat) rawLine(ctx context.Context) (string, error) {
	if c.stopInput {
		return "", io.EOF
	}
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		b, err := c.reader.ReadSlice('\n')
		done <- result{string(b), err}
	}()
	select {
	case <-ctx.Done():
		c.stopInput = true
		return "", ctx.Err()
	case r := <-done:
		if r.err != nil {
			c.stopInput = true
		}
		return r.text, r.err
	}
}

func (c *chat) turn(ctx context.Context, line string) error {
	if line == "" || len(line) > 16<<10 || strings.ContainsAny(line, "\r\n") {
		return errors.New("enter one request of up to 16 KiB")
	}
	cmd, rest, _ := strings.Cut(line, " ")
	switch cmd {
	case "/do":
		if rest == "" {
			fmt.Fprintln(c.out, "Local dialogs:", strings.Join(planner.Workflows(), ", "))
			return nil
		}
		return c.workflow(ctx, strings.TrimSpace(rest), false)
	case "/help":
		fmt.Fprintln(c.out, chatHelp)
		return nil
	case "/clear":
		c.summary = ""
		c.memory = memory{ttl: c.ttl}
		fmt.Fprintln(c.out, "In-memory history cleared. Saved snapshots are unchanged.")
		return nil
	case "/history":
		printHistory(c.out, c.history)
		return nil
	case "/save":
		return c.save()
	case "/sessions":
		return sessions([]string{"list"}, c.out)
	case "/resume":
		if c.dirty {
			return errors.New("use /save or /clear before replacing your current history")
		}
		return c.resume(strings.TrimSpace(rest))
	case "/rerun":
		return c.rerun(ctx)
	case "/ask":
		if strings.TrimSpace(rest) == "" {
			return errors.New("usage: /ask QUESTION")
		}
		return c.explain(ctx, rest)
	}
	if cmd == "/agent" {
		line = rest
	} else if strings.HasPrefix(line, "/") {
		return errors.New("unknown chat command; type /help")
	}
	name, terraformDestroy := planner.MatchChatRequest(line)
	if terraformDestroy {
		_, err := fmt.Fprintln(c.out, `No resources were deleted. Review a separate Terraform destroy plan in the original project directory, using the original state, workspace and cloud account.
Ресурсы не удалены. Проверьте отдельный план удаления Terraform в исходном каталоге проекта с исходным состоянием, рабочей областью и облачным аккаунтом.
  terraform plan -destroy -out=destroy.tfplan
  terraform show destroy.tfplan`)
		return err
	}
	if cmd == "/agent" {
		return c.investigate(ctx, line)
	}
	if name != "" {
		return c.workflow(ctx, name, false)
	}
	if c.agent {
		return c.investigate(ctx, line)
	}
	var kinds []planner.Kind
	if c.complete == nil {
		kinds = c.opts.Match(line)
	} else if kinds = c.opts.DirectMatch(line); len(kinds) == 0 {
		decision, err := c.complete.Route(ctx, line)
		if err != nil {
			return err
		}
		if decision.Workflow != "" {
			return c.workflow(ctx, decision.Workflow, true)
		}
		kinds = decision.Checks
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
	c.remember(result.Steps, result.Findings)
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
	c.historical = false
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
