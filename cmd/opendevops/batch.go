package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"io"
	"strings"
	"time"
)

type batchEdit struct {
	Path   string
	Line   int
	Digest string
	Port   int
}

func runBatch(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("fix batch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", "", "local repository")
	base := fs.String("base", "", "local branch")
	sha := fs.String("commit", "", "required full base SHA")
	if fs.Parse(args) != nil || fs.NArg() != 0 || len(*sha) != 40 {
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	patch, err := batchPreview(ctx, *repo, *base, *sha, in)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stderr, "PASS: static image/probe checks, git apply and byte comparison at", *sha, ". Registry and endpoint health unverified. Preview only.")
	if _, err = io.WriteString(out, patch); err != nil {
		return 1
	}
	return 0
}

func batchPreview(ctx context.Context, repo, base, sha string, in io.Reader) (string, error) {
	bad := errors.New("expected 2-8 distinct edits with path, line and either digest or port")
	r := &io.LimitedReader{R: in, N: 16385}
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var edits []batchEdit
	if dec.Decode(&edits) != nil || dec.Decode(new(any)) != io.EOF || r.N == 0 || len(edits) < 2 || len(edits) > 8 {
		return "", bad
	}
	stale := errors.New("base changed: review a fresh commit before retrying")
	var files []source.PatchFile
	var diff strings.Builder
	for _, e := range edits {
		if (e.Digest == "") == (e.Port == 0) {
			return "", bad
		}
		if e.Digest != "" && analysis.ValidatePin(e.Path, e.Line, e.Digest) != nil {
			return "", bad
		}
		snap, err := source.ReadFixSnapshot(ctx, repo, base, e.Path)
		if err != nil {
			return "", err
		}
		if snap.Commit != sha {
			return "", stale
		}
		f := source.PatchFile{Path: e.Path, Original: snap.Content}
		if e.Digest != "" {
			f.Updated, f.Diff, err = analysis.PinImage(e.Path, e.Line, e.Digest, snap.Content)
		} else {
			f.Updated, f.Diff, err = analysis.RepairReadiness(e.Path, e.Line, e.Port, snap.Content)
		}
		if err != nil {
			return "", err
		}
		files = append(files, f)
		diff.WriteString(f.Diff)
	}
	if err := source.TestBatch(ctx, files); err != nil {
		return "", err
	}
	last, err := source.ReadFixSnapshot(ctx, repo, base, files[0].Path)
	if err != nil || last.Commit != sha {
		return "", stale
	}
	return diff.String(), nil
}
