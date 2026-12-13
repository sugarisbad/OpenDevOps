package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestInstallSkipsFoundAndUnavailableOverrides(t *testing.T) {
	isolatedConfig(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	paths := config.ToolPaths{}
	for _, name := range source.ToolNames() {
		paths[name] = exe
	}
	paths["helm"] = filepath.Join(t.TempDir(), "missing.exe")
	if err := paths.Save(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := wizard{out: &out, in: bufio.NewReader(strings.NewReader(""))}
	if err := w.offerInstall(t.Context(), paths); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "Install missing tools") || !strings.Contains(out.String(), "--tool helm --reset") {
		t.Fatal(out.String())
	}
	if saved, _, err := config.LoadTools(); err != nil || saved["helm"] != paths["helm"] {
		t.Fatal("stale override changed")
	}
}

func installTestResolve(name string) (string, string, error) {
	switch name {
	case "git", "helm", "yc":
		return "", "missing", errors.New("missing")
	}
	return "/existing/" + name, "PATH", nil
}

func TestInstallRequiresCompleteSelectionAndConfirmation(t *testing.T) {
	isolatedConfig(t)
	for _, tc := range []struct {
		input   string
		wantErr bool
	}{
		{"\n", false}, {"skip\n", false}, {"git\n\n", false}, {"1\ny\n", false},
		{"git\nYES\n", false}, {"git\nyes --force\n", false}, {"git\nyes", true}, {"", true},
		{"git, docker\n0\n4\n--help\n1, \nhelm;sudo\n\n", false},
	} {
		var out bytes.Buffer
		w := wizard{in: bufio.NewReader(strings.NewReader(tc.input)), out: &out}
		err := w.installMissing(t.Context(), installTestResolve, func(name string) (source.ToolInstall, error) {
			if name != "git" || strings.Contains(tc.input, "docker") {
				t.Fatal("partial or invalid selection reached planner", tc.input)
			}
			return source.ToolInstall{Command: "mock install git", Run: func(context.Context) error {
				t.Fatal("ran unconfirmed install", tc.input)
				return nil
			}}, nil
		})
		if (err != nil) != tc.wantErr || !strings.Contains(out.String(), "Install missing tools") {
			t.Errorf("%q: %v, %s", tc.input, err, &out)
		}
	}
}

func TestInstallSelectivePreviewAndRediscovery(t *testing.T) {
	isolatedConfig(t)
	var out bytes.Buffer
	w := wizard{in: bufio.NewReader(strings.NewReader("2, git, helm, 3\nyes\n")), out: &out}
	var ran []string
	resolve := func(name string) (string, string, error) {
		if name == "helm" && slices.Contains(ran, name) {
			return "/new dir/helm", "standard", nil
		}
		return installTestResolve(name)
	}
	err := w.installMissing(t.Context(), resolve, func(name string) (source.ToolInstall, error) {
		if name == "yc" {
			return source.ToolInstall{}, errors.New("manual only")
		}
		return source.ToolInstall{Command: "mock install " + name, Run: func(context.Context) error {
			for _, text := range []string{"mock install helm", "mock install git", "Type yes to install"} {
				if !strings.Contains(out.String(), text) {
					t.Fatal("missing preview before execution", text)
				}
			}
			ran = append(ran, name)
			return nil
		}}, nil
	})
	if err != nil || !slices.Equal(ran, []string{"helm", "git"}) {
		t.Fatal(ran, err)
	}
	for _, text := range []string{"yandex.cloud", "found (standard) /new dir/helm", "--tool git --path"} {
		if !strings.Contains(out.String(), text) {
			t.Errorf("missing %q:\n%s", text, &out)
		}
	}
	if _, exists, err := config.LoadTools(); err != nil || exists {
		t.Fatal("installation changed tool settings")
	}
}

func TestInstallRechecksBeforeRunAndStopsOnFailure(t *testing.T) {
	isolatedConfig(t)
	for _, interrupt := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		var out bytes.Buffer
		w := wizard{in: bufio.NewReader(strings.NewReader("git,helm,yc\nyes\n")), out: &out}
		appeared := false
		resolve := func(name string) (string, string, error) {
			if name == "git" && appeared {
				return "/found/git", "PATH", nil
			}
			return installTestResolve(name)
		}
		failed := errors.New("manager failed")
		err := w.installMissing(ctx, resolve, func(name string) (source.ToolInstall, error) {
			appeared = true
			return source.ToolInstall{Command: "mock install " + name, Run: func(context.Context) error {
				if name != "helm" {
					t.Fatal("unexpected install:", name)
				}
				if interrupt {
					cancel()
				}
				return failed
			}}, nil
		})
		cancel()
		if interrupt && !errors.Is(err, context.Canceled) || !interrupt && (!errors.Is(err, failed) || !strings.Contains(err.Error(), "helm.sh")) {
			t.Fatal("missing cancellation or failure details", err)
		}
	}
}
