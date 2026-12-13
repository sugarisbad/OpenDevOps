package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	testSubscription = "01234567-89ab-cdef-0123-456789ABCDEF"
	testFolder       = "b1g0123456789abcdef0"
)

// Use the same PATH lookup as real CLIs, including Windows SDK .cmd launchers.
func mockInventoryCLI(t *testing.T, tool, unix, windows string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Mock Cloud SDK")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, script := filepath.Join(dir, tool), "#!/bin/sh\n"+unix+"\n"
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".EXE;.CMD")
		path += ".cmd"
		script = "@echo off\r\n" + strings.ReplaceAll(windows, "\n", "\r\n") + "\r\n"
	}
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInventoryCommands(t *testing.T) {
	for _, tc := range []struct {
		provider, tool string
		scope          CloudScope
		args           []string
	}{
		{"aws", "aws", CloudScope{"team.dev", "us-gov-west-1"},
			[]string{"ec2", "describe-instance-status", "--include-all-instances", "--profile", "team.dev", "--region", "us-gov-west-1", "--max-items", "101", "--output", "json", "--no-cli-pager", "--no-cli-auto-prompt"}},
		{"gcp", "gcloud", CloudScope{"dev-project", "asia-southeast1-a"},
			[]string{"compute", "instances", "list", "--project=dev-project", "--zones=asia-southeast1-a", "--limit=101", "--format=json(status)", "--quiet"}},
		{"azure", "az", CloudScope{testSubscription, "Dev_Group.2"},
			[]string{"vm", "list", "--subscription", testSubscription, "--resource-group", "Dev_Group.2", "--show-details", "--only-show-errors", "--output", "json", "--query", "[].{powerState:powerState,provisioningState:provisioningState}"}},
		{"yandex", "yc", CloudScope{"yc-test", testFolder},
			[]string{"compute", "instance", "list", "--profile", "yc-test", "--folder-id", testFolder, "--format", "json", "--limit", "101", "--no-pager", "--no-browser", "--no-cli-auto-prompt", "--retry", "0"}},
		{"selectel", "openstack", CloudScope{"selectel-test", "ru-3"},
			[]string{"--os-cloud", "selectel-test", "--os-region-name", "ru-3", "server", "list", "--limit", "101", "--max-items", "101", "--no-name-lookup", "-f", "json", "-c", "Status"}},
		{"vk", "openstack", CloudScope{"vk-test", "RegionOne"},
			[]string{"--os-cloud", "vk-test", "--os-region-name", "RegionOne", "server", "list", "--limit", "101", "--max-items", "101", "--no-name-lookup", "-f", "json", "-c", "Status"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			if err := tc.scope.Validate(tc.provider); err != nil {
				t.Fatal(err)
			}
			for _, invalid := range []string{"", "--help", "../a", "a,b", "a b", "a\nb", "a&whoami", "a%USERNAME%", "a|b", "a;b", "a$b", "a=b", "a`b",
				"sk-private", "sk_live_private", "AKIAEXAMPLE", "ASIAEXAMPLE", "team.ghp_private", "y0_private", "ya29.private", "vk1.private"} {
				for _, bad := range []CloudScope{{invalid, tc.scope.Location}, {tc.scope.Account, invalid}} {
					if err := bad.Validate(tc.provider); err == nil || (invalid != "" && strings.Contains(err.Error(), invalid)) {
						t.Errorf("accepted or echoed invalid scope for %s", tc.provider)
					}
				}
			}
			payload := "[]"
			if tc.provider == "aws" {
				payload = `{"InstanceStatuses":[],"NextToken":"next"}`
			}
			cli := mockInventoryCLI(t, tc.tool,
				`printf '%s\000' "$@" >> "$0.args"
echo '`+payload+`'`,
				`>>"%~f0.args" echo(%*
echo `+payload)
			raw, err := Inventory(t.Context(), tc.provider, tc.scope)
			if err != nil || strings.TrimSpace(raw) != payload {
				t.Fatalf("unexpected inventory output or error: %v", err)
			}
			got, err := os.ReadFile(cli + ".args")
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Join(tc.args, "\x00") + "\x00"
			if runtime.GOOS == "windows" {
				want = strings.Join(tc.args, " ") + "\r\n"
			}
			if string(got) != want {
				t.Errorf("unexpected %s arguments: %q", tc.tool, got)
			}
		})
	}
}

func TestInventoryRejectsInvalidScopes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct{ provider, account, location string }{
		{"AWS", "dev", "us-east-1"},
		{"gcloud", "dev-project", "us-east1-a"},
		{"openstack", "dev", "RegionOne"},
		{"aws", "dev", "us-east-1a"},
		{"aws", strings.Repeat("x", 129), "us-east-1"},
		{"gcp", "Bad_Project", "us-central1-a"},
		{"gcp", "dev-project", "us-central1"},
		{"azure", "subscription", "dev"},
		{"azure", testSubscription, "dev."},
		{"azure", testSubscription, strings.Repeat("a", 91)},
		{"yandex", "default", strings.ToUpper(testFolder)},
		{"yandex", "default", testFolder[:19]},
		{"yandex", "default", testFolder + "x"},
		{"selectel", "envvars", "ru-1"},
		{"vk", "vk-test", strings.Repeat("a", 65)},
	} {
		scope := CloudScope{tc.account, tc.location}
		want := scope.Validate(tc.provider)
		raw, err := Inventory(t.Context(), tc.provider, scope)
		if want == nil || err == nil || err.Error() != want.Error() || raw != "" {
			t.Errorf("%s: expected scope rejection before execution", tc.provider)
		}
	}
}

func TestInventoryEnv(t *testing.T) {
	blocked := []string{
		"OPENAI_API_KEY", "OPENDEVOPS_GRAFANA_TOKEN", "AWS_SECRET_ACCESS_KEY", "AWS_PROFILE",
		"GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_AUTH_ACCESS_TOKEN", "AZURE_CLIENT_SECRET", "YC_TOKEN",
		"OS_CLOUD", "OS_CLOUD_NAME", "OS_AUTH_URL", "OS_REGION_NAME", "OS_PROJECT_ID", "OS_PASSWORD",
		"OS_CLIENT_CONFIG_FILE", "Os_Compute_Endpoint_Override", "OS_APPLICATION_CREDENTIAL_SECRET",
		"SELECTEL_TOKEN", "VK_TOKEN",
	}
	configPaths := map[string]string{"AWS_CONFIG_FILE": "aws", "CLOUDSDK_CONFIG": "gcp", "AZURE_CONFIG_DIR": "azure"}
	for _, key := range blocked {
		t.Setenv(key, "private")
	}
	for key := range configPaths {
		t.Setenv(key, "config-path")
	}
	for _, provider := range []string{"aws", "gcp", "azure", "yandex", "selectel", "vk"} {
		env := inventoryEnv(provider)
		for _, key := range blocked {
			if slices.Contains(env, key+"=private") || os.Getenv(key) != "private" {
				t.Errorf("%s: leaked or mutated %s", provider, key)
			}
		}
		for key, owner := range configPaths {
			if slices.Contains(env, key+"=config-path") != (owner == provider) {
				t.Errorf("%s: incorrect config path isolation for %s", provider, key)
			}
		}
	}
}

func TestInventoryOpenStackProfileIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("clouds.yaml", []byte("checkout"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OS_CLOUD", "other")
	t.Setenv("OS_CLIENT_CONFIG_FILE", "other.yaml")
	mockInventoryCLI(t, "openstack", `
test . -ef "$HOME" && test ! -f clouds.yaml && test -z "$OS_CLOUD$OS_CLIENT_CONFIG_FILE" || exit 1
echo '[]'`, `
if /i not "%CD%"=="%USERPROFILE%" exit /b 1
if exist clouds.yaml exit /b 1
if defined OS_CLOUD exit /b 1
if defined OS_CLIENT_CONFIG_FILE exit /b 1
echo []`)
	raw, err := Inventory(t.Context(), "selectel", CloudScope{"selectel-demo", "ru-1"})
	if err != nil || strings.TrimSpace(raw) != "[]" {
		t.Fatalf("OpenStack did not isolate the named profile: %v", err)
	}
}

func TestInventoryRedactsFailure(t *testing.T) {
	mockInventoryCLI(t, "aws", `echo private-stdout
echo private-stderr "$@" >&2
exit 1`, `echo private-stdout
echo private-stderr %* 1>&2
exit /b 1`)
	raw, err := Inventory(t.Context(), "aws", CloudScope{"private-profile", "us-east-1"})
	if err == nil || raw != "" || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "--profile") {
		t.Fatal("failed inventory exposed provider diagnostics or arguments")
	}
}

func TestInventoryOutputLimit(t *testing.T) {
	for _, stream := range []string{"stdout", "stderr"} {
		t.Run(stream, func(t *testing.T) {
			redirect := ""
			if stream == "stderr" {
				redirect = " 1>&2"
			}
			cli := mockInventoryCLI(t, "aws", `/bin/cat "$0.data"`+redirect, `type "%~f0.data"`+redirect)
			if err := os.WriteFile(cli+".data", []byte(strings.Repeat("x", limit+1)), 0600); err != nil {
				t.Fatal(err)
			}
			raw, err := Inventory(t.Context(), "aws", CloudScope{"dev", "us-east-1"})
			if raw != "" || err == nil || !strings.Contains(err.Error(), "2 MiB") {
				t.Fatal("oversized provider output was not rejected")
			}
		})
	}
}

func TestInventoryCancellation(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithTimeout(t.Context(), -time.Second)
	defer stop()
	for _, ctx := range []context.Context{cancelled, expired} {
		raw, err := Inventory(ctx, "aws", CloudScope{"dev", "us-east-1"})
		if raw != "" || !errors.Is(err, ctx.Err()) {
			t.Fatal("inventory did not preserve context cancellation")
		}
	}
}
