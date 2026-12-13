package source

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

// Only direct subprocesses belong here. File readers do not need the tools
// that produced their inputs, and credential plugins belong to their client.
var toolNames = []string{
	"git", "docker", "kubectl", "helm", "ssh", "terraform", "ansible-playbook",
	"aws", "gcloud", "az", "yc", "openstack",
}

func ToolNames() []string { return slices.Clone(toolNames) }

func ValidateTool(name, path string) error {
	if !slices.Contains(toolNames, name) {
		return errors.New("unknown tool; see opendevops setup --tools")
	}
	if !filepath.IsAbs(path) || !utf8.ValidString(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 ||
		strings.HasPrefix(filepath.ToSlash(path), "//") {
		return errors.New("enter an absolute local path to an executable file, without arguments")
	}
	if runtime.GOOS == "windows" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".exe":
		case ".cmd", ".bat":
			if name == "ssh" || strings.ContainsAny(path, `&|<>^%!"`) {
				return errors.New("use a native .exe for this path or tool")
			}
		default:
			return errors.New("expected an executable .exe or CLI launcher .cmd or .bat")
		}
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("executable file missing or not a regular file")
	}
	if _, err := exec.LookPath(path); err != nil {
		return errors.New("file is not executable by this user")
	}
	return nil
}

// ResolveTool inspects files only. A stale explicit choice must never silently
// run a different executable. Ignore implicit and relative PATH directories.
func ResolveTool(name string, paths config.ToolPaths) (path, origin string, err error) {
	if !slices.Contains(toolNames, name) {
		return "", "", errors.New("unknown tool; see opendevops setup --tools")
	}
	if saved, ok := paths[name]; ok {
		if err := ValidateTool(name, saved); err != nil {
			return "", "override", fmt.Errorf("%s override unavailable; use opendevops setup --tool %s --reset or set --path", name, name)
		}
		return saved, "override", nil
	}
	for _, entry := range []struct {
		source string
		dirs   []string
	}{
		{"PATH", filepath.SplitList(os.Getenv("PATH"))},
		{"standard", standardDirs(name)},
	} {
		for _, dir := range entry.dirs {
			if !filepath.IsAbs(dir) || strings.HasPrefix(filepath.ToSlash(dir), "//") {
				continue
			}
			file := filepath.Join(dir, name)
			if runtime.GOOS == "windows" && name == "ssh" {
				file += ".exe"
			}
			if found, err := exec.LookPath(file); err == nil && ValidateTool(name, found) == nil {
				return found, entry.source, nil
			}
		}
	}
	return "", "missing", fmt.Errorf("%s not found; install it or use opendevops setup --tool %s --path ABSOLUTE_PATH", name, name)
}

func executable(name string) (string, error) {
	paths, _, err := config.LoadTools()
	if err != nil {
		return "", err
	}
	path, _, err := ResolveTool(name, paths)
	return path, err
}

// Probe bounded, known locations. Do not traverse a checkout or search disks.
func standardDirs(name string) []string {
	var dirs []string
	add := func(root string, subdirs ...string) {
		if filepath.IsAbs(root) {
			for _, sub := range subdirs {
				dirs = append(dirs, filepath.Join(root, sub))
			}
		}
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		add(os.Getenv("ProgramData"), "chocolatey/bin")
		add(os.Getenv("LOCALAPPDATA"), "Microsoft/WinGet/Links")
		add(home, "scoop/shims", "bin", ".local/bin")
		switch name {
		case "ssh":
			add(os.Getenv("SystemRoot"), "System32/OpenSSH")
		case "git":
			add(os.Getenv("ProgramFiles"), "Git/cmd", "Git/bin")
			add(os.Getenv("LOCALAPPDATA"), "Programs/Git/cmd")
		case "kubectl", "docker":
			add(os.Getenv("ProgramFiles"), "Docker/Docker/resources/bin")
		case "aws":
			add(os.Getenv("ProgramFiles"), "Amazon/AWSCLIV2")
		case "az", "gcloud":
			for _, key := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
				if name == "az" {
					add(os.Getenv(key), "Microsoft SDKs/Azure/CLI2/wbin")
				} else {
					add(os.Getenv(key), "Google/Cloud SDK/google-cloud-sdk/bin")
				}
			}
		}
	} else {
		dirs = []string{"/usr/local/bin", "/usr/bin", "/bin", "/snap/bin", "/opt/homebrew/bin", "/opt/local/bin", "/home/linuxbrew/.linuxbrew/bin"}
		add(home, ".local/bin", "bin", ".asdf/shims")
		switch name {
		case "docker", "kubectl":
			add(home, ".docker/bin")
			if runtime.GOOS == "darwin" {
				add("/Applications", "Docker.app/Contents/Resources/bin")
			}
		case "gcloud":
			add(home, "google-cloud-sdk/bin")
			add("/opt", "google-cloud-sdk/bin")
		}
	}
	if name == "yc" {
		add(home, "yandex-cloud/bin")
	}
	if name == "kubectl" {
		add(home, ".azure-kubectl")
	}
	if name == "openstack" || name == "ansible-playbook" {
		add(os.Getenv("VIRTUAL_ENV"), "bin", "Scripts")
	}
	return dirs
}
