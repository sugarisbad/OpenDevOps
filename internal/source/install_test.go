package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInstallManagerPlans(t *testing.T) {
	local := filepath.Join(t.TempDir(), "Local AppData")
	winget := filepath.Join(local, "Microsoft", "WindowsApps", "winget.exe")
	for _, tc := range []struct {
		name, platform, arch, path, want string
		root                             bool
	}{
		{"docker", "windows", "amd64", winget, `"` + winget + `" install --id Docker.DockerCLI --exact --source winget --interactive --no-upgrade`, false},
		{"kubectl", "windows", "amd64", winget, `"` + winget + `" install --id Kubernetes.kubectl --exact --source winget --interactive --no-upgrade`, false},
		{"kubectl", "darwin", "arm64", "/opt/homebrew/bin/brew", "/opt/homebrew/bin/brew install --formula kubernetes-cli", false},
		{"gcloud", "darwin", "amd64", "/usr/local/bin/brew", "/usr/local/bin/brew install --cask gcloud-cli", false},
		{"ssh", "linux", "amd64", "/usr/bin/apt-get", "/usr/bin/sudo /usr/bin/apt-get install --no-remove --no-upgrade --no-install-recommends openssh-client", false},
		{"aws", "linux", "arm64", "/usr/bin/dnf", "/usr/bin/dnf install awscli2", true},
		{"ansible-playbook", "linux", "amd64", "/usr/bin/dnf", "/usr/bin/sudo /usr/bin/dnf install ansible-core", false},
	} {
		available := func(path string) bool { return path == tc.path || (!tc.root && path == "/usr/bin/sudo") }
		got, err := planToolInstall(tc.name, tc.platform, tc.arch, local, tc.root, available)
		if err != nil || got.Command != tc.want || got.Run == nil {
			t.Errorf("%s on %s: %q, %v", tc.name, tc.platform, got.Command, err)
		}
	}
}

func TestInstallRejectsUnsupportedAndUntrustedInputs(t *testing.T) {
	for _, name := range ToolNames() {
		if _, ok := installPackages[name]; !ok {
			t.Errorf("missing install policy for %s", name)
		}
	}
	for _, tc := range []struct{ name, platform, arch, local, absent string }{
		{"git --help", "linux", "amd64", "", ""},
		{"--allow-unauthenticated", "linux", "amd64", "", ""},
		{"helm", "linux", "amd64", "", ""}, // APT wins even if dnf is also present.
		{"terraform", "darwin", "arm64", "", ""},
		{"yc", "darwin", "amd64", "", ""},
		{"ssh", "windows", "amd64", t.TempDir(), ""},
		{"git", "windows", "arm64", t.TempDir(), ""},
		{"git", "windows", "amd64", "relative", ""},
		{"git", "windows", "amd64", "//server/share", ""},
		{"git", "linux", "arm64", "", "/usr/bin/sudo"},
		{"git", "darwin", "amd64", "", "/usr/local/bin/brew"},
		{"git", "freebsd", "amd64", "", ""},
	} {
		got, err := planToolInstall(tc.name, tc.platform, tc.arch, tc.local, false, func(path string) bool { return path != tc.absent })
		if err == nil || got.Command != "" || got.Run != nil {
			t.Errorf("%s on %s: unexpected plan %q", tc.name, tc.platform, got.Command)
		}
	}
}

func TestInstallSubprocess(t *testing.T) {
	// Execute only this test binary. Verify the argument boundary and that
	// provider credentials are not inherited by installers.
	if os.Getenv("OPENDEVOPS_TEST_INSTALL_CHILD") == "1" {
		if !slices.Equal(os.Args[3:], []string{"two words", "a&b"}) || os.Getenv("OPENAI_API_KEY") != "" {
			t.Fatal("unexpected install arguments or inherited secret")
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENDEVOPS_TEST_INSTALL_CHILD", "1")
	t.Setenv("OPENAI_API_KEY", "test-only")
	cmd := installCommand(exe, "-test.run=^TestInstallSubprocess$", "--", "two words", "a&b")
	if err := cmd.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(cmd.Run(ctx), context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	missing := filepath.Join(t.TempDir(), "nonexistent-manager")
	if err := installCommand(missing, "install", "git").Run(t.Context()); err == nil || !strings.Contains(err.Error(), "nonexistent-manager") {
		t.Fatal("missing manager did not report a launch error", err)
	}
}
