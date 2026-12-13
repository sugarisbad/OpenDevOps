package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestToolSetup(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	do := func(want int, args ...string) string {
		t.Helper()
		out.Reset()
		if got := run(t.Context(), append([]string{"setup"}, args...), strings.NewReader(""), &out, &out); got != want {
			t.Fatalf("setup %v: got %d: %s", args, got, &out)
		}
		return out.String()
	}
	list := do(0, "--tools")
	for _, name := range source.ToolNames() {
		if !strings.Contains(list, "  "+name+" ") {
			t.Errorf("missing tool %s", name)
		}
	}
	for _, args := range [][]string{
		{"--tool", "shell", "--path", exe}, {"--tool", "ssh", "--path", "./ssh"},
		{"--tool", "kubectl", "--path", filepath.Dir(exe)}, {"--tool", "helm", "--path", exe, "--reset"},
		{"--tool", "docker", "--path", exe + " --version"}, {"--tool", "helm", "--path", exe + "\n"},
	} {
		do(2, args...)
	}
	if _, exists, err := config.LoadTools(); err != nil || exists {
		t.Fatal("listing or invalid commands created tool settings")
	}
	do(0, "--tool", "kubectl", "--path", exe)
	do(0, "--tool", "helm", "--path", exe)
	if !strings.Contains(do(0, "--tools"), exe) {
		t.Fatal("override missing")
	}
	do(0, "--tool", "helm", "--reset")
	paths, _, err := config.LoadTools()
	if err != nil || len(paths) != 1 || paths["kubectl"] != exe {
		t.Fatal("reset changed unrelated paths")
	}
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatal("tool preferences replaced provider setup")
	}
}

func TestToolWizard(t *testing.T) {
	isolatedConfig(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	answers := "bad\nhelm\nrelative\n\"" + exe + "\"\ndocker\n\n\n"
	if err := setupTools(t.Context(), strings.NewReader(answers), &out, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "absolute local path") {
		t.Fatal("missing validation feedback")
	}
	out.Reset()
	if err := setupTools(t.Context(), strings.NewReader(""), &out, true); err != nil || out.Len() != 0 {
		t.Fatal("repeated tool wizard")
	}
	if err := setupTools(t.Context(), strings.NewReader("helm\n-\n"), &out, false); err == nil {
		t.Fatal("incomplete setup succeeded")
	}
	if paths, _, err := config.LoadTools(); err != nil || len(paths) != 1 || paths["helm"] != exe {
		t.Fatal("partial setup overwrote preferences")
	}
}
