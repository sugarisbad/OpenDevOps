package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"io"
	"path/filepath"
	"strings"
	"time"
)

func runBatch(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("fix batch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", "", "local repository")
	base := fs.String("base", "", "local branch")
	sha := fs.String("commit", "", "required full base SHA")
	dest := fs.String("publish", "", "GitHub owner/repo for approved branch, commit and draft")
	edits := fs.String("edits", "", "inline JSON required for publication, leaving stdin for approval")
	if fs.Parse(args) != nil || fs.NArg() != 0 || len(*sha) != 40 {
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	runner := change.FixRunner{}
	input := in
	if *edits != "" {
		input = strings.NewReader(*edits)
	}
	if *dest != "" {
		if *edits == "" || source.ValidateFixRepo(*dest) != nil {
			return 2
		}
		path, err := config.Path()
		if err != nil {
			return 1
		}
		audit, err := change.OpenAudit(filepath.Dir(path))
		if err != nil {
			return 1
		}
		runner.GitHub = source.FixGitHub{}
		runner.Record = audit.RecordFix
		runner.Confirm = func(ctx context.Context, p change.FixReview) string {
			fmt.Fprintln(stderr, "Batch approval covers ALL files in the diff. Verify digest and HTTP endpoint separately.")
			return approveFix(ctx, p, in, stderr)
		}
		res, err := runner.Batch(ctx, *repo, *base, *sha, *dest, input)
		err = errors.Join(err, audit.Close())
		fmt.Fprintf(out, "Status %s | branch %s | commit %s | draft %d\n", res.Status, res.Branch, res.Commit, res.PullRequest)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	res, err := runner.Batch(ctx, *repo, *base, *sha, "", input)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stderr, "PASS: static image/probe checks, git apply and byte comparison at", *sha, ". Registry and endpoint health unverified. Preview only.")
	if _, err = io.WriteString(out, res.Diff); err != nil {
		return 1
	}
	return 0
}
