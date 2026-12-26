package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/sugarisbad/OpenDevOps/v2/internal/taskapi"
)

func runTasks(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "Usage: opendevops tasks serve | runner")
		return 2
	}
	fs := flag.NewFlagSet("tasks", flag.ContinueOnError)
	fs.SetOutput(stderr)
	switch args[0] {
	case "serve":
		root := fs.String("build-root", "", "absolute broker-owned signed plan directory")
		journal := fs.String("journal", "", "absolute audit file path")
		initJournal := fs.Bool("init-journal", false, "create new journal exclusively")
		addr := fs.String("listen", "127.0.0.1:8787", "literal IP:port, TLS required off loopback")
		cert := fs.String("tls-cert", "", "server certificate path")
		key := fs.String("tls-key", "", "private key path")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
			return 2
		}
		if taskapi.ServeJournal(ctx, *addr, *cert, *key, in, out, *journal, *initJournal, *root) != nil {
			fmt.Fprintln(stderr, "Task server configuration or listener failed")
			return 1
		}
	case "runner", "fingerprint":
		target := fs.String("target", "", "reviewed workspace alias")
		stateFile := fs.String("state-file", "", "absolute local state snapshot to recheck before claim")
		stateSHA := fs.String("state-sha256", "", "SHA-256 of trusted state snapshot")
		review := fs.Bool("reviewed", false, "send SHA-256 of stdin for approval matching")
		base := fs.String("server", "http://127.0.0.1:8787", "trusted broker IP origin")
		project := fs.String("project", "", "assigned project")
		kind := fs.String("action", "", "iac-plan, iac, ansible or triage")
		local := fs.String("local-url", "", "explicit loopback model root for triage only")
		model := fs.String("model", "", "local model name for triage only")
		ca := fs.String("ca", "", "private CA bundle")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
			return 2
		}
		if args[0] == "fingerprint" {
			if fs.NFlag() != 3 {
				return 2
			}
			b, err := io.ReadAll(io.LimitReader(in, 2097153))
			h, e := taskapi.PlanFingerprint(*project, *target, *stateSHA, b)
			if err != nil || e != nil {
				return 1
			}
			fmt.Fprintln(out, h)
			return 0
		}
		state, e := taskapi.RunBound(ctx, *base, *project, *kind, *ca, os.Getenv("OPENDEVOPS_RUNNER_TOKEN"), in, *local, *model, *review, *target, *stateSHA, *stateFile)
		if e != nil {
			fmt.Fprintln(stderr, "Runner could not confirm delivery. Check task history before retrying.")
			return 1
		}
		fmt.Fprintln(out, state)
	default:
		return 2
	}
	return 0
}
