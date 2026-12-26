package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// FixSnapshot is the exact committed input to a fix, independent of HEAD and the index.
type FixSnapshot struct {
	Commit  string
	Content string
}

var (
	fixName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	fixOID  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	fixHunk = regexp.MustCompile(`^@@ -([1-9][0-9]*)(?:,1)? \+([1-9][0-9]*)(?:,1)? @@$`)
)

// ValidateFixBase accepts short local branch names, not revision expressions.
func ValidateFixBase(base string) error {
	invalid := errors.New("fix base must be an explicit local branch name")
	if len(base) > 255 || base == "HEAD" || strings.HasPrefix(base, "refs/") ||
		strings.HasPrefix(base, "-") || strings.Contains(base, "..") {
		return invalid
	}
	for part := range strings.SplitSeq(base, "/") {
		if !fixName.MatchString(part) || strings.HasPrefix(part, ".") ||
			strings.HasSuffix(part, ".") || strings.HasSuffix(part, ".lock") {
			return invalid
		}
	}
	return nil
}

func validFixPath(path string) bool {
	if len(path) > 1024 || !filepath.IsLocal(path) || strings.Contains(path, "..") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if !fixName.MatchString(part) || strings.HasPrefix(part, "-") ||
			strings.HasSuffix(part, ".") || strings.EqualFold(part, ".git") {
			return false
		}
	}
	return true
}

// Use only built-in plumbing and apply. In particular, do not inherit Git
// directory, config, replacement, credential, tracing or transport overrides.
func fixGit(ctx context.Context, dir, input string, args ...string) (string, error) {
	options := []string{
		"--no-pager", "--no-replace-objects", "--literal-pathspecs",
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false",
		"-c", "core.autocrlf=false", "-c", "core.attributesFile=/dev/null",
	}
	path, err := executable("git")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, append(options, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ATTR_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir), "GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0",
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = strings.NewReader(input)
	var out buffer
	cmd.Stdout = &out
	// Discard stderr: Git diagnostics may contain paths, source lines or credentials.
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if out.overflow {
		return "", tooLarge
	}
	if err != nil {
		return "", errors.New("local Git command failed")
	}
	return out.data.String(), nil
}

// ReadFixSnapshot pins the branch once, then follows only object IDs. Neither
// ls-tree nor cat-file blob performs checkout, text conversion or filtering.
func ReadFixSnapshot(ctx context.Context, repo, base, path string) (FixSnapshot, error) {
	if err := ValidateFixBase(base); err != nil {
		return FixSnapshot{}, err
	}
	if !validFixPath(path) {
		return FixSnapshot{}, errors.New("invalid fix path")
	}
	badRoot := errors.New("fix repository must be the root of a local SHA-1 Git worktree")
	if strings.TrimSpace(repo) == "" || strings.HasPrefix(filepath.ToSlash(repo), "//") {
		return FixSnapshot{}, badRoot
	}
	dir, err := filepath.Abs(repo)
	if err != nil {
		return FixSnapshot{}, badRoot
	}
	dotGit, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil || (!dotGit.IsDir() && !dotGit.Mode().IsRegular()) {
		return FixSnapshot{}, badRoot
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	info, err := fixGit(ctx, dir, "", "rev-parse", "--show-toplevel", "--show-object-format", "--is-bare-repository", "--is-inside-work-tree")
	if err != nil {
		return FixSnapshot{}, err
	}
	top, flags, _ := strings.Cut(info, "\n")
	root, err := os.Stat(dir)
	if err != nil || flags != "sha1\nfalse\ntrue\n" {
		return FixSnapshot{}, badRoot
	}
	actual, err := os.Stat(top)
	if err != nil || !os.SameFile(root, actual) {
		return FixSnapshot{}, badRoot
	}

	ref := "refs/heads/" + base
	line, err := fixGit(ctx, dir, "", "for-each-ref", "--count=1", "--format=%(refname) %(objecttype) %(objectname) %(symref)", ref)
	if err != nil {
		return FixSnapshot{}, err
	}
	// A pattern can match descendants. Require an exact, non-symbolic ref.
	fields := strings.Fields(line)
	if len(fields) != 3 || fields[0] != ref || fields[1] != "commit" || !fixOID.MatchString(fields[2]) {
		return FixSnapshot{}, errors.New("fix base must identify an existing local branch commit")
	}
	commit := fields[2]
	entry, err := fixGit(ctx, dir, "", "ls-tree", "-z", "--full-tree", commit, "--", path)
	if err != nil {
		return FixSnapshot{}, err
	}
	oid, name, _ := strings.Cut(entry, "\t")
	oid, regular := strings.CutPrefix(oid, "100644 blob ")
	if !regular || !fixOID.MatchString(oid) || name != path+"\x00" {
		return FixSnapshot{}, errors.New("fix target must be a committed, non-executable regular file")
	}
	size, err := fixGit(ctx, dir, "", "cat-file", "-s", oid)
	if err != nil {
		return FixSnapshot{}, err
	}
	n, err := strconv.ParseUint(strings.TrimSuffix(size, "\n"), 10, 64)
	if err != nil || n > limit {
		return FixSnapshot{}, tooLarge
	}
	content, err := fixGit(ctx, dir, "", "cat-file", "blob", oid)
	if err != nil {
		return FixSnapshot{}, err
	}
	if uint64(len(content)) != n {
		return FixSnapshot{}, errors.New("committed fix target size mismatch")
	}
	return FixSnapshot{Commit: commit, Content: content}, nil
}

// The generator replaces one line. Git may ignore trailing text, so check the
// entire envelope before letting it interpret any paths or file operations.
func validFixDiff(path, diff string) bool {
	header := "diff --git a/" + path + " b/" + path + "\n--- a/" + path + "\n+++ b/" + path + "\n"
	body, ok := strings.CutPrefix(diff, header)
	if !ok || strings.ContainsRune(body, 0) {
		return false
	}
	hunk, body, _ := strings.Cut(body, "\n")
	numbers := fixHunk.FindStringSubmatch(hunk)
	if numbers == nil || numbers[1] != numbers[2] {
		return false
	}
	for _, sign := range []string{"-", "+"} {
		line, rest, ok := strings.Cut(body, "\n")
		if !ok || !strings.HasPrefix(line, sign) || strings.HasPrefix(line, sign+sign+sign) {
			return false
		}
		body = strings.TrimPrefix(rest, "\\ No newline at end of file\n")
	}
	return body == ""
}

// TestFixPatch applies the proposed bytes in a private directory, never in the
// user's checkout, and verifies the entire resulting file including line endings.
func TestFixPatch(ctx context.Context, path, original, updated, diff string) error {
	if len(original) > limit || len(updated) > limit || len(diff) > limit {
		return tooLarge
	}
	if !validFixPath(path) || !validFixDiff(path, diff) || original == updated {
		return errors.New("invalid single-file fix patch")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	stagingError := errors.New("could not prepare an isolated fix test")
	dir, err := os.MkdirTemp("", "opendevops-fix-")
	if err != nil {
		return stagingError
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, filepath.FromSlash(path))
	if os.MkdirAll(filepath.Dir(file), 0700) != nil || os.WriteFile(file, []byte(original), 0600) != nil {
		return stagingError
	}
	if _, err := fixGit(ctx, dir, diff, "apply", "--no-index", "--unidiff-zero", "--whitespace=nowarn", "--include="+path, "-"); err != nil {
		return err
	}
	mismatch := errors.New("fix patch did not produce the expected file")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(updated)) {
		return mismatch
	}
	content, err := os.ReadFile(file)
	if err != nil || string(content) != updated {
		return mismatch
	}
	return nil
}

// ReviewHead reads only the local repository's current commit.
func ReviewHead(ctx context.Context, dir string) (string, error) {
	st, e := os.Lstat(filepath.Join(dir, ".git"))
	if e != nil || strings.HasPrefix(filepath.ToSlash(dir), "//") || !st.IsDir() && !st.Mode().IsRegular() {
		return "", invalidBuild
	}
	out, e := fixGit(ctx, dir, "", "rev-parse", "--verify", "HEAD")
	sha := strings.TrimSpace(out)
	if e != nil || !buildSHA.MatchString(sha) {
		return "", invalidBuild
	}
	return sha, nil
}
