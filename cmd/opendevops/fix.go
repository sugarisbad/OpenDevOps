package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const fixUsage = `Usage: opendevops fix --repo DIR --base BRANCH --file Dockerfile --line N --digest sha256:HEX [--patch | --json] [--publish OWNER/REPO]

       opendevops fix batch --repo DIR --base BRANCH --commit SHA < edits.json
       opendevops fix checks OWNER/REPO SHA

Test a one-line FROM :latest pin against a local commit. The working tree
and index are not edited. Verify the digest independently before use.
--publish uses GH_TOKEN or the GitHub token from setup --connections to review a new branch, commit and draft PR.
Publication requires the exact approval ID.`

func runFix(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "checks" {
		if len(args) != 3 {
			fmt.Fprintln(stderr, "Usage: opendevops fix checks OWNER/REPO SHA")
			return 2
		}
		state, err := (source.FixGitHub{}).Checks(ctx, args[1], args[2])
		if err != nil {
			fmt.Fprintln(stderr, "Cannot verify commit checks")
			return 1
		}
		fmt.Fprintln(out, args[2], state)
		if state != "SUCCESS" {
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "batch" {
		return runBatch(ctx, args[1:], in, out, stderr)
	}
	fs := flag.NewFlagSet("fix", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, fixUsage); fs.PrintDefaults() }
	var req change.FixRequest
	fs.StringVar(&req.Repo, "repo", "", "local Git repository root")
	fs.StringVar(&req.Base, "base", "", "local branch name, also the GitHub base when publishing")
	fs.StringVar(&req.File, "file", "", "repository-relative Dockerfile path")
	fs.IntVar(&req.Line, "line", 0, "1-based FROM line at the selected commit")
	fs.StringVar(&req.Digest, "digest", "", "verified sha256: digest of the image")
	fs.Func("publish", "request publication to GitHub OWNER/REPO", func(v string) error {
		if req.Destination != "" || v == "" {
			return errors.New("supply exactly one GitHub destination")
		}
		req.Destination = v
		return nil
	})
	asJSON := fs.Bool("json", false, "write the local report as JSON")
	patch := fs.Bool("patch", false, "write just the tested unified diff, without publishing")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	if fs.NArg() != 0 {
		return fail(errors.New("unexpected positional argument; see fix --help"))
	}
	if *patch && (*asJSON || req.Destination != "") {
		return fail(errors.New("--patch cannot be combined with --json or --publish"))
	}
	if err := req.Validate(); err != nil {
		return fail(err)
	}
	runner := change.FixRunner{}
	var audit *change.Audit
	if req.Destination != "" {
		path, err := config.Path()
		if err != nil {
			return fail(errors.New("cannot locate audit directory"))
		}
		audit, err = change.OpenAudit(filepath.Dir(path))
		if err != nil {
			return fail(err)
		}
		runner.GitHub = source.FixGitHub{}
		runner.Record = audit.RecordFix
		runner.Confirm = func(ctx context.Context, p change.FixReview) string {
			return approveFix(ctx, p, in, stderr)
		}
	}
	result, runErr := runner.Run(ctx, req)
	if audit != nil {
		runErr = errors.Join(runErr, audit.Close())
	}
	if result.Status != "" {
		var outputErr error
		switch {
		case *patch:
			if runErr == nil {
				_, outputErr = io.WriteString(out, result.Diff)
			}
		case *asJSON:
			outputErr = json.NewEncoder(out).Encode(struct {
				Command string `json:"command"`
				change.FixResult
			}{"fix", result})
		default:
			_, outputErr = fmt.Fprintf(out, "OpenDevOps fix | %s\n%s\n", result.Status, describeFix(result.FixProposal))
			if result.Branch != "" {
				fmt.Fprintf(out, "GitHub: %s | proposed branch: %s\n", req.Destination, result.Branch)
			}
			if result.PlanID != "" {
				fmt.Fprintln(out, "Plan ID:", result.PlanID)
			}
			if result.PullRequest != 0 {
				fmt.Fprintf(out, "Draft: https://github.com/%s/pull/%d\n", req.Destination, result.PullRequest)
			}
		}
		runErr = errors.Join(runErr, outputErr)
	}
	if runErr != nil {
		return fail(runErr)
	}
	return 0
}

func describeFix(p change.FixProposal) string {
	if p.Line == 0 {
		return fmt.Sprintf("Repository %q | %s @ %s\n%sTests: %s (static rules, isolated Git apply, byte comparison). Runtime unverified.", p.Repo, p.Base, p.BaseSHA, printable(p.Diff), p.Tests)
	}
	return fmt.Sprintf("Repository %q | %s @ %s\n%sTests: %s (IMG001 and isolated Git patch comparison)\nImage availability and build not tested.", p.Repo, p.Base, p.BaseSHA, printable(p.Diff), p.Tests)
}

func approveFix(ctx context.Context, p change.FixReview, in io.Reader, stderr io.Writer) string {
	if _, err := fmt.Fprintf(stderr, `%s
GitHub: %s | new branch: %s
Publish one commit and open a draft PR against %s. No merge or automatic cleanup.
Expires %s
Type approve %s to continue: `, describeFix(p.FixProposal), p.Destination, p.Branch, p.Base, p.Expires.Format(time.RFC3339), p.ID()); err != nil {
		return ""
	}
	return readApproval(ctx, in, stderr)
}
