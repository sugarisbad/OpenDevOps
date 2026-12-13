package source

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

func TestCloudEnvPrecedence(t *testing.T) {
	s := config.Settings{AWSProfile: "saved", GCPProject: "saved-project"}
	for _, tc := range []struct {
		name                             string
		settings                         config.Settings
		profile, defaultProfile, project string
		wantProfile, wantProject         string
	}{
		{"no settings", config.Settings{}, "", "", "", "", ""},
		{"saved defaults", s, "", "", "", "saved", "saved-project"},
		{"explicit profile", s, "current", "", "", "current", "saved-project"},
		{"default profile", s, "", "fallback", "", "", "saved-project"},
		{"explicit project", s, "", "", "current-project", "saved", "current-project"},
		{"all set", s, "current", "fallback", "current-project", "current", "current-project"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AWS_PROFILE", tc.profile)
			t.Setenv("AWS_DEFAULT_PROFILE", tc.defaultProfile)
			t.Setenv("CLOUDSDK_CORE_PROJECT", tc.project)

			env := cloudEnv(tc.settings)
			check := func(key, parent, child string) {
				t.Helper()
				if got, ok := os.LookupEnv(key); !ok || got != parent {
					t.Errorf("cloudEnv changed the parent %s", key)
				}
				// os/exec uses the last occurrence of a key, including empty overrides.
				var got string
				for _, entry := range env {
					if value, ok := strings.CutPrefix(entry, key+"="); ok {
						got = value
					}
				}
				if got != child {
					t.Errorf("incorrect child value for %s", key)
				}
			}
			check("AWS_PROFILE", tc.profile, tc.wantProfile)
			check("AWS_DEFAULT_PROFILE", tc.defaultProfile, tc.defaultProfile)
			check("CLOUDSDK_CORE_PROJECT", tc.project, tc.wantProject)
		})
	}
}

func TestCloudEnvOmitsAPICredentials(t *testing.T) {
	keys := []string{"GH_TOKEN", "OPENAI_API_KEY", "OPENDEVOPS_PROMETHEUS_TOKEN", "OPENDEVOPS_LOKI_TOKEN", "OPENDEVOPS_GRAFANA_TOKEN"}
	if runtime.GOOS == "windows" {
		keys = append(keys, "OpenAI_Api_Key")
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			// Remove any existing spelling before setting the Windows variable.
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
			t.Setenv(key, "test-placeholder")
			t.Setenv("OPENAI_API_KEY_EXTRA", "keep")
			var kept bool
			for _, entry := range cloudEnv(config.Settings{}) {
				name, _, _ := strings.Cut(entry, "=")
				if name == key || (runtime.GOOS == "windows" && strings.EqualFold(name, key)) {
					t.Error("cloudEnv passed a service credential to the child")
				}
				if entry == "OPENAI_API_KEY_EXTRA=keep" {
					kept = true
				}
			}
			if !kept {
				t.Error("cloudEnv removed an unrelated variable")
			}
			if os.Getenv(key) != "test-placeholder" {
				t.Error("cloudEnv changed a parent credential")
			}
		})
	}
}

func TestLoginRejectsInvalidInput(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		name, provider string
		settings       config.Settings
		want           string
	}{
		{"missing profile", "aws", config.Settings{GCPProject: "test-project"}, "missing AWS profile"},
		{"missing project", "gcloud", config.Settings{AWSProfile: "team"}, "missing Google Cloud project"},
		{"invalid profile", "aws", config.Settings{AWSProfile: "--help"}, "expected an AWS profile name"},
		{"invalid project", "gcloud", config.Settings{GCPProject: "Bad_Project"}, "expected a Google Cloud project ID"},
		{"unknown provider", "other", config.Settings{AWSProfile: "team", GCPProject: "test-project"}, "unknown provider"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Login(t.Context(), tc.provider, tc.settings)
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("expected validation error starting with %q", tc.want)
			}
		})
	}
}

func TestLoginGcloudWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows batch execution")
	}
	for _, tc := range []struct {
		name     string
		exitCode int
	}{
		{"success", 0},
		{"failure", 37},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			dir := filepath.Join(root, "Mock Google Cloud SDK")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			t.Setenv("PATHEXT", ".EXE;.CMD")
			mock := "@echo off\r\n>\"%~dp0args.txt\" echo(%*\r\nexit /b " + strconv.Itoa(tc.exitCode) + "\r\n"
			if err := os.WriteFile(filepath.Join(dir, "gcloud.cmd"), []byte(mock), 0700); err != nil {
				t.Fatal(err)
			}

			err := Login(t.Context(), "gcloud", config.Settings{GCPProject: "test-project"})
			if tc.exitCode == 0 {
				if err != nil {
					t.Fatalf("mock gcloud login failed: %v", err)
				}
			} else {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) || exitErr.ExitCode() != tc.exitCode {
					t.Fatalf("expected gcloud exit code %d, got %v", tc.exitCode, err)
				}
			}
			got, err := os.ReadFile(filepath.Join(dir, "args.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "auth login --project=test-project\r\n" {
				t.Error("unexpected gcloud.cmd login arguments")
			}
		})
	}
}

func TestLoginArguments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mock CLIs require /bin/sh")
	}
	s := config.Settings{AWSProfile: "team.dev", GCPProject: "test-project"}
	for _, tc := range []struct {
		provider string
		args     []string
	}{
		{"aws", []string{"configure", "sso", "--profile", "team.dev"}},
		{"gcloud", []string{"auth", "login", "--project=test-project"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			cli := filepath.Join(dir, tc.provider)
			const mock = `#!/bin/sh
printf '%s\000' "$@" >> "$0.args"
`
			if err := os.WriteFile(cli, []byte(mock), 0700); err != nil {
				t.Fatal(err)
			}
			if err := Login(t.Context(), tc.provider, s); err != nil {
				t.Fatal("mock login failed")
			}
			got, err := os.ReadFile(cli + ".args")
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != strings.Join(tc.args, "\x00")+"\x00" {
				t.Errorf("unexpected login arguments for %s", tc.provider)
			}
		})
	}
}
