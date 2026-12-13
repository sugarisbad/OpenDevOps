package source

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateGitOps(t *testing.T) {
	label := strings.Repeat("a", 63)
	longest := strings.Repeat(label+".", 3) + strings.Repeat("b", 61)
	for _, name := range []string{"a", "1.api-v2", longest} {
		if err := ValidateGitOps("flux", "team-1", name); err != nil {
			t.Errorf("valid name %q rejected: %v", name, err)
		}
	}
	for _, name := range []string{
		"", "--help", "app/other", "app -A", "A", "a_b", ".app", "app.", "a..b",
		"a.-b", "a-.b", label + "a", longest + "b",
	} {
		if err := ValidateGitOps("flux", "team-1", name); err == nil {
			t.Errorf("accepted invalid name %q", name)
		}
	}
}

func TestGitOpsRejectsInvalidTarget(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		kind, kubeContext, namespace, name, field string
	}{
		{"pods", "dev", "team", "app", "kind"},
		{"--help", "dev", "team", "app", "kind"},
		{"argocd", "dev", "", "app", "namespace"},
		{"argocd", "dev", "team.dev", "app", "namespace"},
		{"argocd", "dev", "-A", "app", "namespace"},
		{"argocd", "dev", "team", "--all", "name"},
		{"flux", "", "team", "app", "context"},
		{"flux", "  ", "team", "app", "context"},
		{"flux", "dev\nprod", "team", "app", "context"},
		{"flux", "dev\x00", "team", "app", "context"},
		{"flux", "dev\u0085", "team", "app", "context"},
	} {
		got, err := GitOps(t.Context(), tc.kind, tc.kubeContext, tc.namespace, tc.name)
		if got != "" || err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Errorf("%+v: expected validation error, got %q, %v", tc, got, err)
		}
	}
}

func TestGitOpsKubectl(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, key := range []string{"PATH", "HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(key, dir)
	}
	cli := "kubectl"
	mock := `#!/bin/sh
printf '%s\n' "$@" > args.txt
echo '{"kind":"Mock"}'
if [ "$3" = missing ]; then
    echo 'not found' >&2
    exit 1
fi
`
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".CMD")
		cli = "kubectl.cmd"
		mock = `@echo off
>args.txt echo(%*
echo {"kind":"Mock"}
if "%~3"=="missing" (
    echo not found 1>&2
    exit /b 1
)
exit /b 0
`
	}
	if err := os.WriteFile(filepath.Join(dir, cli), []byte(mock), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ kind, resource string }{
		{"argocd", "applications.argoproj.io"},
		{"flux", "kustomizations.kustomize.toolkit.fluxcd.io"},
		{"helmrelease", "helmreleases.helm.toolkit.fluxcd.io"},
	} {
		got, err := GitOps(t.Context(), tc.kind, "dev --all-namespaces", "team", "web.v2")
		if err != nil || strings.TrimSpace(got) != `{"kind":"Mock"}` {
			t.Fatalf("%s: got %q, %v", tc.kind, got, err)
		}
		args, err := os.ReadFile("args.txt")
		if err != nil {
			t.Fatal(err)
		}
		want := "get\n" + tc.resource + "\nweb.v2\n--context=dev --all-namespaces\n--namespace=team\n-o\njson\n"
		if runtime.GOOS == "windows" {
			// Batch files split unquoted '=' in positional parameters; compare the original command line.
			want = "get " + tc.resource + " web.v2 \"--context=dev --all-namespaces\" --namespace=team -o json\r\n"
		}
		if string(args) != want {
			t.Errorf("%s: unexpected kubectl arguments %q", tc.kind, args)
		}
	}
	got, err := GitOps(t.Context(), "flux", "dev", "team", "missing")
	if got != "" || err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected kubectl failure without partial output, got %q, %v", got, err)
	}
}
