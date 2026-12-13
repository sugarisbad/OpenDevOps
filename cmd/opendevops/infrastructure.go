package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func newTaskReport(cmd string) taskReport {
	return taskReport{Command: cmd, Result: planner.Result{Steps: []planner.Step{}, Findings: []analysis.Finding{}}}
}

func runInfrastructure(ctx context.Context, cmd string, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("file", "", "input JSON file (- for stdin)")
	asJSON := fs.Bool("json", false, "write a JSON report")
	gate := fs.Bool("fail-on-finding", false, "exit 1 for any finding")
	var compare, kind, name, namespace, kubeContext string
	switch cmd {
	case "terraform":
		fs.StringVar(&compare, "compare", "", "compare with OpenTofu plan JSON")
	case "gitops":
		fs.StringVar(&kind, "kind", "", "argocd, flux or helmrelease")
		fs.StringVar(&name, "name", "", "workload name")
		fs.StringVar(&namespace, "namespace", "default", "controller resource namespace")
		fs.StringVar(&kubeContext, "context", "", "kubeconfig context for a live check")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	if fs.NArg() != 0 {
		return fail(errors.New("unexpected positional argument; see --help"))
	}
	if cmd == "gitops" {
		if (*path == "") == (kubeContext == "") {
			return fail(errors.New("choose exactly one of --file or --context"))
		}
		if err := source.ValidateGitOps(kind, namespace, name); err != nil {
			return fail(err)
		}
	} else if *path == "" {
		return fail(errors.New("supply --file FILE or --file -"))
	}
	if compare == "-" && *path == "-" {
		return fail(errors.New("only one plan can use stdin"))
	}

	var data string
	var err error
	if kubeContext != "" {
		data, err = source.GitOps(ctx, kind, kubeContext, namespace, name)
	} else {
		data, err = source.Read(*path, in)
	}
	if err != nil {
		return fail(err)
	}
	r := newTaskReport(cmd)
	switch cmd {
	case "terraform":
		if compare == "" {
			r.Terraform, err = analysis.Terraform(data)
		} else {
			other, readErr := source.Read(compare, in)
			if readErr != nil {
				return fail(readErr)
			}
			r.Comparison, err = analysis.ComparePlans(data, other)
			if err == nil {
				r.Terraform = &r.Comparison.Terraform
				r.OpenTofu = &r.Comparison.OpenTofu
			}
		}
	case "opentofu":
		r.OpenTofu, err = analysis.OpenTofu(data)
	case "ansible":
		r.Ansible, err = analysis.Ansible(data)
	case "gitops":
		var summary *analysis.GitOpsSummary
		summary, err = analysis.GitOps(data, kind, namespace, name)
		if err == nil {
			r.GitOps = []*analysis.GitOpsSummary{summary}
		}
	}
	if err != nil {
		return fail(err)
	}
	r.Findings = r.Infrastructure.Findings()
	if *asJSON {
		if err := json.NewEncoder(out).Encode(r); err != nil {
			return fail(err)
		}
	} else {
		printInfrastructure(out, r.Infrastructure)
		if len(r.Findings) > 0 {
			report{Command: cmd, Findings: r.Findings}.print(out)
		}
	}
	if *gate && len(r.Findings) > 0 {
		return 1
	}
	return 0
}

func printInfrastructure(out io.Writer, r analysis.Infrastructure) {
	printActions := func(tool string, s *analysis.TerraformSummary) {
		if s != nil {
			fmt.Fprintf(out, "%s | %d create, %d update, %d delete, %d replace, %d read, %d no-op, %d forget\n", tool, s.Create, s.Update, s.Delete, s.Replace, s.Read, s.NoOp, s.Forget)
		}
	}
	printActions("Terraform", r.Terraform)
	printActions("OpenTofu", r.OpenTofu)
	if c := r.Comparison; c != nil {
		fmt.Fprintf(out, "Actions | %d matched, %d changed, %d only in Terraform, %d only in OpenTofu\n", c.Matched, c.Changed, c.OnlyTerraform, c.OnlyOpenTofu)
	}
	if a := r.Ansible; a != nil {
		fmt.Fprintf(out, "Ansible | %d tasks, %d changed, %d failed, %d unreachable\n", a.Tasks, a.Changed, a.Failed, a.Unreachable)
		for _, t := range a.Issues {
			fmt.Fprintf(out, "  %s | hosts: %d changed, %d failed, %d unreachable\n", printable(t.Name), t.Changed, t.Failed, t.Unreachable)
		}
	}
	for _, g := range r.GitOps {
		fmt.Fprintf(out, "%s %s/%s | sync: %s, health: %s", printable(g.Kind), printable(g.Namespace), printable(g.Name), printable(g.Sync), printable(g.Health))
		if g.Revision != "" {
			fmt.Fprintf(out, ", revision: %s", printable(g.Revision))
		}
		fmt.Fprintln(out)
	}
}
