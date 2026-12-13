package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/mcp"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/team"
)

func runMCP(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: opendevops mcp --serve --allow CHECKS [snapshot flags]
Start a five-minute stdio session. --serve authorizes replay of the named checks without further prompts.`)
		fs.PrintDefaults()
	}
	serve := fs.Bool("serve", false, "authorize bounded, local snapshot reads over MCP stdio")
	var grant permissions
	grant.flags(fs)
	var opts planner.Options
	targets := flag.NewFlagSet("targets", flag.ContinueOnError)
	targetFlags(targets, &opts)
	for _, name := range []string{"namespace", "name", "snapshots", "cloud-snapshots", "linux-snapshots", "until", "window", "limit", "terraform", "opentofu", "ansible"} {
		f := targets.Lookup(name)
		fs.Var(f.Value, name, f.Usage)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	if !*serve || fs.NArg() != 0 {
		return fail(errors.New("mcp requires --serve, --allow and snapshot flags"))
	}
	if err := grant.validate(); err != nil {
		return fail(err)
	}
	plan, err := team.Build(opts, grant.allow, grant.allow)
	if err != nil {
		return fail(err)
	}
	if err := plan.ValidateRun(); err != nil {
		return fail(errors.New("supply snapshots for every allowed check"))
	}
	var tools []mcp.Tool
	scopes := map[string]team.Assignment{}
	for _, a := range plan.Assignments() {
		if a.Role == team.Workspace {
			return fail(errors.New("MCP cannot run workspace checks"))
		}
		tool := mcp.Tool{Name: "inspect_" + string(a.Role), Description: "Replay local " + string(a.Role) + " snapshots. Returns rule counts only; empty counts do not prove health."}
		for _, k := range a.Checks {
			tool.Checks = append(tool.Checks, string(k))
			if k == planner.Events {
				tool.Description += " Request pods together with events."
			}
		}
		tools = append(tools, tool)
		scopes[tool.Name] = a
	}
	ctx, cancel := context.WithTimeout(ctx, sessionLimit)
	defer cancel()
	if err := mcp.Serve(ctx, in, out, version, tools, replayHandler(opts, scopes, grant.budget)); err != nil {
		return fail(errors.New("MCP session stopped"))
	}
	return 0
}

// Serve dispatches at most one call at a time. Charge a complete reservation
// before any file read, including failed and subsequently cancelled calls.
func replayHandler(opts planner.Options, scopes map[string]team.Assignment, remaining int) mcp.Handler {
	calls := 16
	return func(ctx context.Context, name string, names []string) (string, error) {
		denied := errors.New("check unavailable")
		a, ok := scopes[name]
		if !ok || calls == 0 || len(names) == 0 || len(names) > remaining || ctx.Err() != nil {
			return "", denied
		}
		checks := make([]planner.Kind, len(names))
		for i, n := range names {
			checks[i] = planner.Kind(n)
		}
		p, err := team.Build(opts, checks, a.Checks)
		if err != nil || p.ValidateRun() != nil {
			return "", denied
		}
		calls--
		remaining -= len(checks)
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		r, err := p.Replay(ctx, a.Role)
		if err != nil || ctx.Err() != nil {
			return "", denied
		}
		data, err := json.Marshal(r)
		return string(data), err
	}
}
