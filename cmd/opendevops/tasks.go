package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/sugarisbad/OpenDevOps/v2/internal/taskapi"
)

func runTasks(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	const usage = "Usage: opendevops tasks serve | fingerprint | collect | preflight | runner"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) < 1 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("tasks", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		switch args[0] {
		case "fingerprint":
			fmt.Fprintln(out, "tasks fingerprint --project NAME --target ALIAS --state-sha256 HEX < plan.json")
			return 0
		case "preflight":
			fmt.Fprintln(out, "tasks preflight --project NAME --build-root ABSOLUTE_DIRECTORY (local Deployment GET, no claim)")
			return 0
		case "collect", "runner", "serve":
			fs.SetOutput(out)
		}
	}
	switch args[0] {
	case "collect":
		project := fs.String("project", "", "broker project")
		root := fs.String("build-root", "", "absolute broker root with prepared project inputs")
		repo := fs.String("repo", "", "local Git checkout")
		target := fs.String("target", "", "reviewed target alias")
		if err := fs.Parse(args[1:]); err == flag.ErrHelp {
			return 0
		} else if err != nil || fs.NArg() != 0 {
			return 2
		}
		hash, state, reason := taskapi.Collect(ctx, *root, *project, *repo, *target)
		if reason != "" {
			fmt.Fprintln(stderr, "Collection refused:", reason, "(see docs/manual.md, tasks collect)")
			return 1
		}
		if json.NewEncoder(out).Encode(map[string]string{"fingerprint": hash, "state_sha256": state}) != nil {
			return 2
		}
		return 0
	case "preflight":
		project := fs.String("project", "", "assigned project")
		root := fs.String("build-root", "", "trusted signed plan directory")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || *root == "" || *project == "" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		hash, reason := taskapi.Preflight(*root, *project)
		if reason != "" {
			fmt.Fprintln(stderr, "Preflight refused:", reason)
			return 1
		}
		fmt.Fprintln(out, hash)
	case "serve":
		root := fs.String("build-root", "", "absolute broker-owned signed plan directory")
		oidc := fs.String("oidc", "", "absolute opt-in OIDC membership policy, TLS and journal required")
		journal := fs.String("journal", "", "absolute audit file path")
		initJournal := fs.Bool("init-journal", false, "create new journal exclusively")
		addr := fs.String("listen", "127.0.0.1:8787", "literal IP:port, TLS required off loopback")
		cert := fs.String("tls-cert", "", "server certificate path")
		key := fs.String("tls-key", "", "private key path")
		if err := fs.Parse(args[1:]); err == flag.ErrHelp {
			return 0
		} else if err != nil || fs.NArg() != 0 {
			return 2
		}
		if taskapi.ServeJournal(ctx, *addr, *cert, *key, in, out, *journal, *initJournal, *root, *oidc) != nil {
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
		if err := fs.Parse(args[1:]); err == flag.ErrHelp {
			return 0
		} else if err != nil || fs.NArg() != 0 {
			return 2
		}
		if args[0] == "fingerprint" {
			if fs.NFlag() != 3 || *project == "" || *target == "" || *stateSHA == "" {
				fmt.Fprintln(stderr, "Expected --project, --target and --state-sha256. Supply plan JSON on stdin.")
				return 2
			}
			b, err := io.ReadAll(io.LimitReader(in, 2097153))
			h, e := taskapi.PlanFingerprint(*project, *target, *stateSHA, b)
			if err != nil || e != nil {
				fmt.Fprintln(stderr, "Check the project, target, lowercase SHA-256 and saved plan or Deployment JSON (2 MiB maximum).")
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
		if state == "idle" && *review {
			fmt.Fprintln(stderr, "No matching approved task. Check project, fingerprint, expiry and task history.")
		}
		fmt.Fprintln(out, state)
	default:
		return 2
	}
	return 0
}
