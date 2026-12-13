package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func runCI(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("ci", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("file", "", "GitHub Actions jobs JSON (- for stdin)")
	gate := fs.Bool("fail-on-finding", false, "exit 1 for failed, cancelled or incomplete jobs")
	asJSON := fs.Bool("json", false, "write a JSON report")
	question := fs.String("ask", "", "send this question and rule counts to the selected model")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	if *path == "" || fs.NArg() != 0 {
		return fail(errors.New("usage: opendevops ci --file JOBS.json [--json] [--fail-on-finding]"))
	}
	data, err := source.Read(*path, in)
	if err != nil {
		return fail(err)
	}
	s, err := analysis.CI(data)
	if err != nil {
		return fail(err)
	}
	r := report{Command: "ci", Findings: s.Findings()}
	if *question != "" {
		r.Advice, err = ask(ctx, *question, r.Findings)
	}
	if *asJSON {
		payload := struct {
			report
			CI *analysis.CISummary `json:"ci"`
		}{r, s}
		if writeErr := json.NewEncoder(out).Encode(payload); writeErr != nil {
			return fail(writeErr)
		}
	} else {
		fmt.Fprintf(out, "GitHub Actions | %d jobs: %d passed, %d failed, %d cancelled, %d skipped, %d pending\n", s.Total, s.Passed, s.Failed, s.Cancelled, s.Skipped, s.Pending)
		for _, j := range s.Problems {
			fmt.Fprintf(out, "  [%s] %s\n", printable(j.Conclusion), printable(j.Name))
			if len(j.Steps) > 0 {
				fmt.Fprintln(out, "    Steps:", printable(strings.Join(j.Steps, ", ")))
			}
		}
		if len(r.Findings) > 0 || r.Advice != nil {
			r.print(out)
		}
	}
	if err != nil {
		return fail(err)
	}
	if *gate && len(r.Findings) > 0 {
		return 1
	}
	return 0
}
