package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type PatchFile struct{ Path, Original, Updated, Diff string }

// TestBatch builds a separate Git worktree without checking out repository
// attributes, hooks or executable files. Discard the entire tree on failure.
func TestBatch(ctx context.Context, files []PatchFile) (result error) {
	bad := errors.New("invalid or conflicting patch set")
	if len(files) < 2 || len(files) > 8 {
		return bad
	}
	seen := map[string]bool{}
	var diff strings.Builder
	for _, f := range files {
		key := strings.ToLower(f.Path)
		if seen[key] || !validFixPath(f.Path) || !validFixDiff(f.Path, f.Diff) || len(f.Original) > limit || len(f.Updated) > limit || len(f.Diff) > limit || f.Original == f.Updated {
			return bad
		}
		seen[key] = true
		diff.WriteString(f.Diff)
	}
	dir, err := os.MkdirTemp("", "opendevops-batch-")
	if err != nil {
		return bad
	}
	defer func() {
		if os.RemoveAll(dir) != nil {
			result = errors.New("private patch cleanup failed")
		}
	}()
	if _, err = fixGit(ctx, dir, "", "init", "--quiet", "--template="); err != nil {
		return err
	}
	for _, f := range files {
		name := filepath.Join(dir, f.Path)
		if os.MkdirAll(filepath.Dir(name), 0700) != nil {
			return bad
		}
		w, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return bad
		}
		_, e = w.WriteString(f.Original)
		if w.Close() != nil || e != nil {
			return bad
		}
	}
	for _, mode := range []string{"--check", "--apply"} {
		if _, err = fixGit(ctx, dir, diff.String(), "apply", "--unidiff-zero", "--whitespace=nowarn", mode, "-"); err != nil {
			return err
		}
	}
	for _, f := range files {
		b, e := os.ReadFile(filepath.Join(dir, f.Path))
		if e != nil || string(b) != f.Updated {
			return bad
		}
	}
	return nil
}
