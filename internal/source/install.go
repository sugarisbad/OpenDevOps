package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

// Keep in sync with docs/install-tools{,.ru}.md. Empty entries are manual:
// in particular, never guess which "helm" an APT repository would provide.
var installPackages = map[string]struct{ winget, brew, apt, dnf string }{
	"git":              {"Git.Git", "git", "git", "git"},
	"docker":           {"Docker.DockerCLI", "docker", "docker-cli", "docker-cli"},
	"kubectl":          {"Kubernetes.kubectl", "kubernetes-cli", "kubectl", "kubectl"},
	"helm":             {"Helm.Helm", "helm", "", "helm"},
	"ssh":              {"", "openssh", "openssh-client", "openssh-clients"},
	"terraform":        {"Hashicorp.Terraform", "", "terraform", "terraform"},
	"ansible-playbook": {"", "ansible", "ansible-core", "ansible-core"},
	"aws":              {"Amazon.AWSCLI", "awscli", "awscli", "awscli2"},
	"gcloud":           {"Google.CloudSDK", "gcloud-cli", "google-cloud-cli", "google-cloud-cli"},
	"az":               {"Microsoft.AzureCLI", "azure-cli", "azure-cli", "azure-cli"},
	"yc":               {},
	"openstack":        {"", "openstackclient", "python3-openstackclient", "python3-openstackclient"},
}

// ToolInstall binds a display-only preview to the original argument list.
// The wizard runs the closure only after explicit confirmation.
type ToolInstall struct {
	Command string
	Run     func(context.Context) error
}

// PlanToolInstall checks files only. Do not search PATH for a program that
// may request elevated privileges, or run the manager even to query packages.
func PlanToolInstall(name string) (ToolInstall, error) {
	return planToolInstall(name, runtime.GOOS, runtime.GOARCH, os.Getenv("LOCALAPPDATA"), os.Geteuid() == 0, func(path string) bool {
		found, err := exec.LookPath(path)
		return err == nil && found == path
	})
}

func planToolInstall(name, platform, arch, local string, root bool, available func(string) bool) (ToolInstall, error) {
	pkg, ok := installPackages[name]
	if !ok {
		return ToolInstall{}, errors.New("unknown tool")
	}
	manual := errors.New("manual installation required on this platform")
	switch platform {
	case "windows":
		if arch != "amd64" || pkg.winget == "" {
			return ToolInstall{}, manual
		}
		winget := filepath.Join(local, "Microsoft", "WindowsApps", "winget.exe")
		if !filepath.IsAbs(local) || strings.HasPrefix(filepath.ToSlash(local), "//") ||
			strings.IndexFunc(local, unicode.IsControl) >= 0 || !available(winget) {
			return ToolInstall{}, errors.New("WinGet unavailable; check App Installer and its winget.exe alias")
		}
		return installCommand(winget, "install", "--id", pkg.winget, "--exact", "--source", "winget", "--interactive", "--no-upgrade"), nil
	case "darwin":
		if pkg.brew == "" {
			return ToolInstall{}, manual
		}
		brew := "/usr/local/bin/brew"
		if arch == "arm64" {
			brew = "/opt/homebrew/bin/brew"
		}
		if !available(brew) {
			return ToolInstall{}, errors.New("Homebrew unavailable at " + brew)
		}
		kind := "--formula"
		if pkg.brew == "gcloud-cli" || pkg.brew == "azure-cli" {
			kind = "--cask"
		}
		return installCommand(brew, "install", kind, pkg.brew), nil
	case "linux":
		var manager string
		var args []string
		switch {
		case available("/usr/bin/apt-get"):
			if pkg.apt == "" {
				return ToolInstall{}, manual
			}
			manager = "/usr/bin/apt-get"
			args = []string{"install", "--no-remove", "--no-upgrade", "--no-install-recommends", pkg.apt}
		case available("/usr/bin/dnf"):
			if pkg.dnf == "" {
				return ToolInstall{}, manual
			}
			manager = "/usr/bin/dnf"
			args = []string{"install", pkg.dnf}
		default:
			return ToolInstall{}, errors.New("neither apt-get nor dnf found in /usr/bin")
		}
		if root {
			return installCommand(manager, args...), nil
		}
		if !available("/usr/bin/sudo") {
			return ToolInstall{}, errors.New("sudo unavailable; ask your administrator to install the client")
		}
		return installCommand("/usr/bin/sudo", append([]string{manager}, args...)...), nil
	default:
		return ToolInstall{}, manual
	}
}

func installCommand(exe string, args ...string) ToolInstall {
	display := exe
	if strings.ContainsRune(display, ' ') {
		display = `"` + display + `"`
	}
	return ToolInstall{
		Command: display + " " + strings.Join(args, " "),
		Run: func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, args...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
			cmd.Env = cloudEnv(config.Settings{})
			cmd.WaitDelay = 2 * time.Second
			err := cmd.Run()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		},
	}
}
