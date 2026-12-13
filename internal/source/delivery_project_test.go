package source

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func deliveryProjectSpec(t *testing.T) DeliverySpec {
	t.Helper()
	return DeliverySpec{
		Repo: t.TempDir(), Output: filepath.Join(t.TempDir(), "bundle"),
		Base: "release/v1", Remote: "https://github.com/example/api.git",
		Name: "api", Namespace: "demo", Port: 8081, Replicas: 2,
		Image: "registry.example.com/api@sha256:" + strings.Repeat("a", 64),
		CI:    "github", Format: "manifests", GitOps: "argocd",
	}
}

func TestInspectDeliveryPinnedTree(t *testing.T) {
	requireFixGit(t)
	s := deliveryProjectSpec(t)
	git := func(args ...string) string { return fixRepoGit(t, s.Repo, "", args...) }
	git("init", "-q", "--initial-branch=main", "--object-format=sha1")
	// No blobs are available: attempting to read even a manifest would fail.
	tree := fixRepoGit(t, s.Repo, "100644 blob "+strings.Repeat("a", 40)+"\tpackage.json\n"+
		"100644 blob "+strings.Repeat("b", 40)+"\tpackage-lock.json\n", "mktree", "--missing")
	base := git("commit-tree", tree, "-m", "release")
	git("update-ref", "refs/heads/"+s.Base, base)
	git("update-ref", "refs/tags/tag-only", base)
	git("symbolic-ref", "refs/heads/alias", "refs/heads/"+s.Base)

	// HEAD, the index, replacements and the working tree must not participate.
	head := git("commit-tree", git("write-tree"), "-m", "empty")
	git("update-ref", "refs/heads/main", head)
	git("replace", base, head)
	if err := os.WriteFile(filepath.Join(s.Repo, "go.mod"), []byte("private checkout"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", t.TempDir())
	got, err := InspectDelivery(t.Context(), s)
	if err != nil || got != (DeliveryProject{Commit: base, Runtime: "node", Entry: "npm start"}) {
		t.Fatalf("unexpected project: %+v, %v", got, err)
	}
	for _, branch := range []string{"release", "tag-only", "alias", "main", "HEAD", "release/v1~1", base} {
		bad := s
		bad.Base = branch
		if got, err := InspectDelivery(t.Context(), bad); err == nil || got != (DeliveryProject{}) {
			t.Errorf("accepted base %q: %+v", branch, got)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := InspectDelivery(ctx, s); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled inspection: %v", err)
	}
	s.Repo = t.TempDir()
	if _, err := InspectDelivery(t.Context(), s); err == nil {
		t.Error("accepted a non-worktree")
	}
}

func TestDeliveryTreeLayouts(t *testing.T) {
	oid := strings.Repeat("a", 40)
	tree := func(paths ...string) string {
		var listing strings.Builder
		for _, path := range paths {
			listing.WriteString("100644 blob " + oid + "\t" + path + "\x00")
		}
		return listing.String()
	}
	for _, tc := range []struct{ name, listing, runtime, entry string }{
		{"api", tree("go.mod", "main.go"), "go", "."},
		{"api", tree("go.mod", "cmd/api/main.go"), "go", "./cmd/api"},
		{"opendevops", tree("go.mod", "go.sum", "cmd/opendevops/main.go", "internal/source/scale-playbook.yml",
			"evaluations/triage/requirements.txt", "Dockerfile", ".dockerignore"), "go", "./cmd/opendevops"},
		{"api", tree("package.json", "package-lock.json", "src/index.js"), "node", "npm start"},
		{"api", tree("requirements.txt") + "100755 blob " + oid + "\tmain.py\x00", "python", "main.py"},
	} {
		got, err := deliveryTree(tc.name, oid, tc.listing)
		if err != nil || got != (DeliveryProject{Commit: oid, Runtime: tc.runtime, Entry: tc.entry}) {
			t.Errorf("%s: %+v, %v", tc.entry, got, err)
		}
	}
	goTree := tree("go.mod", "main.go")
	for _, listing := range []string{
		"", tree("go.mod"), tree("main.go"), tree("go.mod", "cmd/other/main.go"),
		tree("go.mod", "cmd/api/main.go", "cmd/api/go.mod"), goTree + tree("cmd/api/main.go"),
		tree("go.mod", "cmd/api/main.go", "cmd/other/main.go"), tree("package.json"), tree("requirements.txt"),
		goTree + tree("package.json", "package-lock.json"), tree("package.json", "package-lock.json", "main.py", "requirements.txt"),
		goTree + tree("Dockerfile.dockerignore"), goTree + tree("private-value\nmain.go"),
		goTree + "120000 blob " + oid + "\tassets/private-value\x00",
		goTree + "160000 commit " + oid + "\tlib/private-value\x00",
	} {
		got, err := deliveryTree("api", oid, listing)
		if err == nil || got != (DeliveryProject{}) || strings.Contains(err.Error(), "private-value") {
			t.Errorf("expected sanitized rejection for %q, got %+v, %v", listing, got, err)
		}
	}
}

func TestDeliveryBuildTemplates(t *testing.T) {
	s := deliveryProjectSpec(t)
	pinned := regexp.MustCompile(`^FROM (golang|node|python):[a-z0-9.-]+@sha256:[0-9a-f]{64}( AS build)?$`)
	for _, tc := range []struct{ runtime, entry, build, command, source string }{
		{"go", ".", "-o /app .\n", `ENTRYPOINT ["/app"]`, "!go.mod"},
		{"go", "./cmd/api", "-o /app ./cmd/api\n", `ENTRYPOINT ["/app"]`, "!**/*.go"},
		{"node", "npm start", "npm ci --omit=dev --ignore-scripts", `CMD ["npm", "start"]`, "!package-lock.json"},
		{"python", "main.py", "--only-binary=:all: -r requirements.txt", `CMD ["python", "main.py"]`, "!requirements.txt"},
	} {
		p := DeliveryProject{Commit: strings.Repeat("a", 40), Runtime: tc.runtime, Entry: tc.entry}
		files, err := DeliveryBuild(s, p)
		if err != nil || len(files) != 2 {
			t.Fatalf("%s: %v, %v", tc.runtime, files, err)
		}
		again, err := DeliveryBuild(s, p)
		if err != nil || !maps.Equal(files, again) {
			t.Fatal("build templates are not deterministic")
		}
		docker, ignore := files["Dockerfile"], files[".dockerignore"]
		first, _, _ := strings.Cut(docker, "\n")
		if !pinned.MatchString(first) || !strings.Contains(docker, tc.build) || !strings.HasSuffix(docker, tc.command+"\n") ||
			!strings.Contains(docker, "USER 10001:10001\nENV PORT=8081\nEXPOSE 8081\n") {
			t.Errorf("unexpected Dockerfile:\n%s", docker)
		}
		if !strings.HasPrefix(ignore, "**\n") || !strings.Contains(ignore, tc.source+"\n") {
			t.Errorf("expected source allowlist: %s", ignore)
		}
		for _, pattern := range []string{"**/.git", "**/.env*", "**/.npmrc", "**/*.key", "**/*.pem", "**/*credential*"} {
			if !strings.Contains(ignore, pattern+"\n") {
				t.Errorf("missing exclusion %s", pattern)
			}
		}
	}
	s.Name = "opendevops"
	files, err := DeliveryBuild(s, DeliveryProject{strings.Repeat("a", 40), "go", "./cmd/opendevops"})
	if err != nil || !strings.Contains(files[".dockerignore"], "!internal/source/scale-playbook.yml\n") ||
		!strings.Contains(files[".dockerignore"], "!evaluations/cases.json\n") {
		t.Errorf("missing OpenDevOps build or test inputs: %v, %v", files, err)
	}
}

func TestDeliveryBuildRejectsUntrustedProject(t *testing.T) {
	s := deliveryProjectSpec(t)
	oid := strings.Repeat("a", 40)
	for _, p := range []DeliveryProject{
		{oid[:39], "go", "."}, {strings.ToUpper(oid), "go", "."}, {strings.Repeat("0", 40), "go", "."},
		{oid + "\nRUN false", "go", "."}, {oid, "go", "./cmd/other"}, {oid, "go", "./cmd/api\nRUN false"},
		{oid, "go", "./cmd/../api"}, {oid, "node", "npm run dev"}, {oid, "python", "other.py"}, {oid, "ruby", "."},
	} {
		if files, err := DeliveryBuild(s, p); err == nil || files != nil {
			t.Errorf("accepted untrusted project: %+v", p)
		}
	}
	s.Name = "api;false"
	if files, err := DeliveryBuild(s, DeliveryProject{oid, "go", "./cmd/" + s.Name}); err == nil || files != nil {
		t.Error("accepted invalid delivery target")
	}
}
