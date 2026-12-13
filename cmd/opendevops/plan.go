package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sugarisbad/OpenDevOps/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/internal/planner"
	"github.com/sugarisbad/OpenDevOps/internal/source"
)

type taskReport struct {
	Command string `json:"command"`
	planner.Result
	Advice *advisor.Advice `json:"advice,omitempty"`
}

func runTask(ctx context.Context, cmd string, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "write a JSON report")
	var opts planner.Options
	var execute bool
	var question string
	if cmd == "terraform" {
		fs.StringVar(&opts.TerraformFile, "file", "", "Terraform show JSON file (- for stdin)")
	} else {
		fs.Usage = func() {
			fmt.Fprintln(stderr, `Usage: opendevops plan [flags] "Why did my deployment fail?"`)
			fs.PrintDefaults()
		}
		fs.BoolVar(&execute, "run", false, "preview and prompt for confirmation before collecting")
		fs.StringVar(&opts.Namespace, "namespace", "default", "Kubernetes and Helm namespace")
		fs.StringVar(&opts.Context, "context", "", "explicit kubeconfig context for live cluster checks")
		fs.StringVar(&opts.Snapshots, "snapshots", "", "read local pods.json, events.json and releases.json")
		fs.StringVar(&opts.TerraformFile, "terraform", "", "Terraform show JSON file")
		fs.StringVar(&question, "ask", "", "send this question and completed finding counts to OpenAI")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	r := taskReport{Command: cmd, Result: planner.Result{Findings: []analysis.Finding{}, Steps: []planner.Step{}}}
	var runErr error
	if cmd == "terraform" {
		if opts.TerraformFile == "" || fs.NArg() != 0 {
			return fail(errors.New("usage: opendevops terraform --file PLAN.json [--json]"))
		}
		raw, err := source.Read(opts.TerraformFile, in)
		if err != nil {
			return fail(err)
		}
		r.Terraform, err = analysis.Terraform(raw)
		if err != nil {
			return fail(err)
		}
	} else {
		if fs.NArg() != 1 {
			return fail(errors.New(`put flags first and quote one request, e.g. plan --namespace staging "Check the rollout"`))
		}
		p, err := planner.Build(fs.Arg(0), opts)
		if err != nil {
			return fail(err)
		}
		r.Steps = p.Steps
		if question != "" && !execute {
			return fail(errors.New("--ask requires --run"))
		}
		if execute {
			if err := p.ValidateRun(); err != nil {
				return fail(err)
			}
			printSteps(stderr, p.Steps)
			if question != "" {
				fmt.Fprintln(stderr, "After successful checks, send the --ask question and finding counts to OpenAI.")
			}
			fmt.Fprint(stderr, "Run these checks? Type yes to continue: ")
			approved := confirmed(ctx, in)
			fmt.Fprintln(stderr)
			if !approved {
				return fail(errors.New("cancelled before collection"))
			}
			r.Result, runErr = p.Run(ctx)
			if runErr == nil && question != "" {
				r.Advice, runErr = advisor.Ask(ctx, os.Getenv("OPENAI_API_KEY"), os.Getenv("OPENDEVOPS_MODEL"), question, r.Findings)
			}
		}
	}
	if *asJSON {
		if err := json.NewEncoder(out).Encode(r); err != nil {
			return fail(err)
		}
	} else {
		if cmd == "plan" {
			printSteps(out, r.Steps)
			if !execute {
				fmt.Fprintln(out, "Preview only. Add --run before the request to confirm and collect.")
				return 0
			}
		}
		if s := r.Terraform; s != nil {
			fmt.Fprintf(out, "Terraform | %d create, %d update, %d delete, %d replace, %d read, %d no-op, %d forget\n", s.Create, s.Update, s.Delete, s.Replace, s.Read, s.NoOp, s.Forget)
		}
		for _, row := range r.Evidence {
			fmt.Fprintf(out, "\nPod %s\n", printable(row.Pod))
			for _, detail := range row.Containers {
				fmt.Fprintln(out, "  "+printable(detail))
			}
			if len(row.Warnings) > 0 {
				fmt.Fprintln(out, "  Warnings:", printable(strings.Join(row.Warnings, ", ")))
			}
			if row.Release != "" {
				fmt.Fprintf(out, "  Helm: %s revision %s (%s)\n", printable(row.Release), row.Revision, printable(row.Status))
			}
		}
		if cmd == "plan" && (len(r.Findings) > 0 || r.Advice != nil || r.Terraform == nil) {
			report{Command: cmd, Findings: r.Findings, Advice: r.Advice}.print(out)
		}
	}
	if runErr != nil {
		return fail(runErr)
	}
	return 0
}

func printSteps(w io.Writer, steps []planner.Step) {
	fmt.Fprintln(w, "OpenDevOps | read-only plan")
	for i, s := range steps {
		fmt.Fprintf(w, "  %d. [%s] %s: %s\n", i+1, s.Status, s.Kind, s.Target)
		if s.Error != "" {
			fmt.Fprintln(w, "     "+printable(s.Error))
		}
	}
}

func confirmed(ctx context.Context, in io.Reader) bool {
	answer := make(chan bool, 1)
	go func() {
		line, err := bufio.NewReader(io.LimitReader(in, 64)).ReadString('\n')
		answer <- err == nil && strings.TrimSpace(line) == "yes"
	}()
	select {
	case <-ctx.Done():
		return false
	case yes := <-answer:
		return yes && ctx.Err() == nil
	}
}
