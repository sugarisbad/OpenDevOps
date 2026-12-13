package source

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

func TestDiscoverTools(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	for _, k := range []string{"LOCALAPPDATA", "ProgramData"} {
		t.Setenv(k, root)
	}
	write := func(dir string) string {
		t.Helper()
		dir = filepath.Join(root, dir)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "yc")
		if runtime.GOOS == "windows" {
			file += ".exe"
		}
		if err := os.WriteFile(file, []byte("not run"), 0700); err != nil {
			t.Fatal(err)
		}
		return file
	}
	write(".")
	write("relative")
	std, other := write("yandex-cloud/bin"), write("custom SDK")
	t.Setenv("PATH", "."+string(os.PathListSeparator)+"relative")
	if got, origin, err := ResolveTool("yc", nil); err != nil || origin != "standard" || got == "" {
		t.Fatal(got, origin, err)
	}
	t.Setenv("PATH", filepath.Dir(other))
	if got, origin, err := ResolveTool("yc", nil); err != nil || got != other || origin != "PATH" {
		t.Fatal(got, origin, err)
	}
	paths := config.ToolPaths{"yc": std}
	if got, origin, err := ResolveTool("yc", paths); err != nil || origin != "override" || got != std {
		t.Fatal(got, origin, err)
	}
	if err := os.Remove(std); err != nil {
		t.Fatal(err)
	}
	if got, _, err := ResolveTool("yc", paths); err == nil || got != "" {
		t.Fatal("stale override fell back to PATH")
	}
	if runtime.GOOS != "windows" {
		if os.Chmod(other, 0600) != nil || ValidateTool("yc", other) == nil {
			t.Fatal("accepted non-executable")
		}
	}
}

func TestOverrideUsedForScale(t *testing.T) {
	mockScaleKubectl(t)
	original, err := executable("kubectl")
	if err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(t.TempDir(), "custom client"+filepath.Ext(original))
	if err := os.Rename(original, custom); err != nil {
		t.Fatal(err)
	}
	if err := (config.ToolPaths{"kubectl": custom}).Save(); err != nil {
		t.Fatal(err)
	}
	client, err := identifyTool("kubectl")
	if err != nil || client.Path != custom {
		t.Fatal("scale review missed override", err)
	}
	if _, err := run(t.Context(), "kubectl", "get", "pods"); err != nil {
		t.Fatal(err)
	}
	if args := singleScaleCall(t); len(args) != 2 || args[1] != "pods" {
		t.Fatal(args)
	}
	if err := (config.ToolPaths{"kubectl": original}).Save(); err != nil || client.matches("kubectl") {
		t.Fatal("missing replacement did not invalidate the reviewed client")
	}
}
