package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"io"
	"strings"
)

func runInvestigation(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fail := func() int {
		fmt.Fprintln(stderr, "Expected agent investigate [--budget 1..5] [--local URL --model NAME --allow-local] < incident.log (optional separator line ---followup---)")
		return 2
	}
	if len(args) == 0 || args[0] == "--help" {
		fmt.Fprintln(out, "agent investigate --help")
		return 0
	}
	if args[0] != "investigate" {
		return fail()
	}
	fs := flag.NewFlagSet("agent investigate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	budget := fs.Int("budget", 5, "")
	local := fs.String("local", "", "")
	model := fs.String("model", "", "")
	allow := fs.Bool("allow-local", false, "")
	if err := fs.Parse(args[1:]); err == flag.ErrHelp {
		fmt.Fprintln(out, "agent investigate [--budget 1..5] [--local http://127.0.0.1:PORT/v1 --model NAME --allow-local] < incident.log\nSeparate snapshots with a line containing ---followup---. JSON journal only. No writes.")
		return 0
	} else if err != nil || fs.NArg() != 0 {
		return fail()
	}
	var rank analysis.RankIncident
	if *allow || *local != "" || *model != "" {
		if config.ValidateLocalURL(*local) != nil || !*allow || *local == "" || *model == "" {
			return fail()
		}
		rank = func(c context.Context, ids []string) (string, error) {
			v, e := advisor.RankRules(c, "local", "", *local, *model, ids, func(string) bool { return *allow })
			if e != nil || v.State == "rejected" {
				return "", nil
			}
			if v.State != "advisory" {
				return "", errors.New("unavailable")
			}
			return v.Priority, nil
		}
	}
	b, e := io.ReadAll(io.LimitReader(in, 65537))
	if e != nil || len(b) > 65536 {
		return fail()
	}
	parts := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n---followup---\n")
	if len(parts) > 2 {
		return fail()
	}
	follow := ""
	if len(parts) == 2 {
		follow = parts[1]
	}
	r := analysis.Investigate(ctx, parts[0], follow, analysis.IncidentPolicy{Budget: *budget, AllowLocal: *allow}, rank)
	if json.NewEncoder(out).Encode(r) != nil || r.State == "stopped" {
		return 1
	}
	return 0
}
