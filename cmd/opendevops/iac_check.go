package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"io"
)

func runIaCCheck(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("iac-check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tool := fs.String("local-tool", "", "absolute terraform or tofu path for generated local template only")
	pin := fs.String("sha256", "", "independently verified binary SHA-256")
	replicas := fs.Int("replicas", 1, "synthetic terraform_data input (1-100)")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	var r analysis.PlanRisk
	var err error
	if fs.NFlag() == 0 {
		b, e := io.ReadAll(io.LimitReader(in, 2097153))
		if e != nil {
			return 2
		}
		r, err = analysis.ReviewSavedPlan(b)
	} else {
		if *tool == "" || *pin == "" {
			return 2
		}
		r, err = source.LocalPlan(ctx, *tool, *pin, *replicas)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if json.NewEncoder(out).Encode(r) != nil {
		return 2
	}
	if r.Blocked {
		return 1
	}
	return 0
}

func runRecap(args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "Usage: opendevops ansible-check < recap.json")
		return 2
	}
	b, e := io.ReadAll(io.LimitReader(in, 2097153))
	if e != nil {
		return 2
	}
	r, e := analysis.ReviewRecap(b)
	if e != nil {
		fmt.Fprintln(stderr, e)
		return 2
	}
	if json.NewEncoder(out).Encode(r) != nil {
		return 2
	}
	if r.Blocked {
		return 1
	}
	return 0
}
