package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

func requireFixGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git unavailable")
	}
}

func fixRepoGit(t *testing.T, dir, input string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = []string{
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestValidateFixBase(t *testing.T) {
	for _, name := range []string{"main", "release/1.8.0", "team/feature_v2-rc"} {
		if err := ValidateFixBase(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{
		"", "HEAD", "refs/heads/main", "--help", "@", "main^", "main~1", "main@{1}", "a..b", "v:1",
		"/a", "a/", "a//b", "a/.b", "x.lock/y", "x.", "a b", "a\nb", "*", `a\b`, "a;echo",
	} {
		if ValidateFixBase(name) == nil {
			t.Errorf("accepted base %q", name)
		}
	}
}

func TestReadFixSnapshotCommittedBranch(t *testing.T) {
	requireFixGit(t)
	dir := t.TempDir()
	git := func(args ...string) string { return fixRepoGit(t, dir, "", args...) }
	git("init", "-q", "--initial-branch=main", "--object-format=sha1")
	const path = "service/Dockerfile"
	const original = "FROM alpine:latest\r\nRUN echo committed"
	blob := fixRepoGit(t, dir, original, "hash-object", "-w", "--stdin")
	git("update-index", "--add", "--cacheinfo", "100644,"+blob+","+path)
	base := git("commit-tree", git("write-tree"), "-m", "base")
	git("update-ref", "refs/heads/release/v1", base)
	git("update-ref", "refs/tags/tag-only", base)
	git("update-ref", "refs/remotes/origin/remote-only", base)
	git("symbolic-ref", "refs/heads/alias", "refs/remotes/origin/remote-only")

	// HEAD, the index, a replacement object and the checkout all disagree with base.
	other := fixRepoGit(t, dir, "FROM other:latest\n", "hash-object", "-w", "--stdin")
	git("update-index", "--cacheinfo", "100644,"+other+","+path)
	head := git("commit-tree", git("write-tree"), "-m", "head")
	git("update-ref", "refs/heads/main", head)
	git("replace", base, head)
	git("config", "core.autocrlf", "true")
	git("config", "filter.forbidden.required", "true")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* filter=forbidden\n"), 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, path)
	if err := os.Mkdir(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("dirty checkout"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", t.TempDir())
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.bare")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	got, err := ReadFixSnapshot(t.Context(), dir, "release/v1", path)
	if err != nil || got != (FixSnapshot{Commit: base, Content: original}) {
		t.Fatalf("unexpected snapshot: %+v, %v", got, err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "dirty checkout" {
		t.Fatal("snapshot changed the checkout")
	}
	for _, tc := range []struct{ root, base string }{
		{"", "main"}, {filepath.Dir(file), "main"}, {filepath.Join(dir, ".git"), "main"},
		{dir, "tag-only"}, {dir, "origin/remote-only"}, {dir, "alias"}, {dir, "release"}, {dir, base},
	} {
		if got, err := ReadFixSnapshot(t.Context(), tc.root, tc.base, path); err == nil || got != (FixSnapshot{}) {
			t.Errorf("accepted repo %q, base %q", tc.root, tc.base)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadFixSnapshot(ctx, dir, "main", path); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled snapshot: %v", err)
	}
	git("config", "core.bare", "true")
	if _, err := ReadFixSnapshot(t.Context(), dir, "main", path); err == nil {
		t.Fatal("accepted a bare repository with a .git directory")
	}
}

func TestReadFixSnapshotModesAndLimits(t *testing.T) {
	requireFixGit(t)
	dir := t.TempDir()
	git := func(args ...string) string { return fixRepoGit(t, dir, "", args...) }
	git("init", "-q", "--initial-branch=main", "--object-format=sha1")
	empty := git("commit-tree", git("write-tree"), "-m", "empty")
	blob := fixRepoGit(t, dir, "secret-target", "hash-object", "-w", "--stdin")
	big := fixRepoGit(t, dir, strings.Repeat("x", limit+1), "hash-object", "-w", "--stdin")
	for _, entry := range []string{
		"100755," + blob + ",Dockerfile.exec", "120000," + blob + ",Dockerfile.link",
		"160000," + empty + ",Dockerfile.submodule", "100644," + big + ",Dockerfile.big",
		"100644," + blob + ",Dockerfile.dir/child",
	} {
		git("update-index", "--add", "--cacheinfo", entry)
	}
	git("update-ref", "refs/heads/main", git("commit-tree", git("write-tree"), "-m", "modes"))
	for _, suffix := range []string{"exec", "link", "submodule", "dir", "missing", "big"} {
		got, err := ReadFixSnapshot(t.Context(), dir, "main", "Dockerfile."+suffix)
		if err == nil || got != (FixSnapshot{}) || strings.Contains(err.Error(), "secret-target") {
			t.Errorf("%s: unexpected result: %+v, %v", suffix, got, err)
		}
		if suffix == "big" && !errors.Is(err, tooLarge) {
			t.Errorf("oversized blob: %v", err)
		}
	}
}

func TestFixPatchGeneratedBytes(t *testing.T) {
	requireFixGit(t)
	const path = ".build/api.Dockerfile"
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	t.Chdir(t.TempDir())
	t.Setenv("GIT_DIR", t.TempDir())
	t.Setenv("GIT_WORK_TREE", t.TempDir())
	t.Setenv("GIT_CONFIG_PARAMETERS", "invalid override")
	for _, ending := range []string{"\n", "\r\n", ""} {
		original := "FROM alpine:latest\r\nFROM alpine:latest" + ending
		updated, diff, err := analysis.PinImage(path, 2, digest, original)
		if err != nil {
			t.Fatal(err)
		}
		if err := TestFixPatch(t.Context(), path, original, updated, diff); err != nil {
			t.Errorf("ending %q: %v", ending, err)
		}
		if err := TestFixPatch(t.Context(), path, original, strings.Replace(updated, "\r\n", "\n", 1), diff); err == nil {
			t.Error("accepted a different line ending")
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatal("fix test wrote to the current directory")
	}
}

func TestFixPatchRejectsUnexpectedInput(t *testing.T) {
	requireFixGit(t)
	const old = "FROM secret-target:latest\n"
	const updated = "FROM other\n"
	const diff = "diff --git a/Dockerfile b/Dockerfile\n--- a/Dockerfile\n+++ b/Dockerfile\n@@ -1 +1 @@\n-" + old + "+" + updated
	for _, patch := range []string{
		strings.Replace(diff, "secret-target", "wrong", 1),
		strings.Replace(diff, "a/Dockerfile", "a/../Dockerfile", 1),
		strings.Replace(diff, "+++ b/Dockerfile", "+++ b/other", 1),
		strings.Replace(diff, "--- ", "old mode 100644\nnew mode 100755\n--- ", 1),
		"unexpected\n" + diff, diff + "+ignored\n", diff + diff, diff + "--- a/other\n+++ b/other\n@@ -1 +1 @@\n-a\n+b\n",
		diff + "diff --git a/other b/other\nnew file mode 100644\n--- /dev/null\n+++ b/other\n@@ -0,0 +1 @@\n+x\n",
	} {
		if err := TestFixPatch(t.Context(), "Dockerfile", old, updated, patch); err == nil || strings.Contains(err.Error(), "secret-target") {
			t.Errorf("expected a sanitized rejection, got %v", err)
		}
	}
	for _, path := range []string{"", "../Dockerfile", "a/../Dockerfile", "/Dockerfile", ".Git/config", "a//b", `a\b`, "a:b", "*", "a\nb"} {
		if TestFixPatch(t.Context(), path, old, updated, strings.ReplaceAll(diff, "Dockerfile", path)) == nil {
			t.Errorf("accepted path %q", path)
		}
	}
}
