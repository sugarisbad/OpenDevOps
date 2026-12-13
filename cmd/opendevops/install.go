package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

// For display only. Downloads and any elevation belong to the package manager.
var installHelp = map[string]string{
	"git":              "https://git-scm.com/downloads",
	"docker":           "https://docs.docker.com/get-started/get-docker/",
	"kubectl":          "https://kubernetes.io/docs/tasks/tools/",
	"helm":             "https://helm.sh/docs/intro/install/",
	"ssh":              "OpenSSH Client (Windows Optional Features) or https://www.openssh.com/portable.html",
	"terraform":        "https://developer.hashicorp.com/terraform/install",
	"ansible-playbook": "ansible-core 2.20+ on Unix (WSL on Windows): https://docs.ansible.com/projects/ansible/latest/installation_guide/intro_installation.html",
	"aws":              "https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html",
	"gcloud":           "https://cloud.google.com/sdk/docs/install",
	"az":               "https://learn.microsoft.com/cli/azure/install-azure-cli",
	"yc":               "https://yandex.cloud/en/docs/cli/quickstart",
	"openstack":        "OpenStackClient 10.1+: https://docs.openstack.org/python-openstackclient/latest/",
}

func (w wizard) offerInstall(ctx context.Context, paths config.ToolPaths) error {
	return w.installMissing(ctx, func(name string) (string, string, error) {
		return source.ResolveTool(name, paths)
	}, source.PlanToolInstall)
}

func (w wizard) installMissing(ctx context.Context, resolve func(string) (string, string, error), plan func(string) (source.ToolInstall, error)) error {
	var missing []string
	for _, name := range source.ToolNames() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, origin, err := resolve(name)
		if origin == "missing" {
			missing = append(missing, name)
		} else if err != nil {
			// A stale override is a deliberate choice, not a missing package.
			fmt.Fprintln(w.out, err)
		}
	}
	if len(missing) == 0 {
		fmt.Fprintln(w.out, "No missing tools to install.")
		return nil
	}
	fmt.Fprintln(w.out, "Optional clients (select a tool for installation or manual instructions):")
	for i, name := range missing {
		fmt.Fprintf(w.out, "  %d. %s\n", i+1, name)
	}
	var selected []string
	for len(selected) == 0 {
		line, err := w.installPrompt(ctx, "Install missing tools (names or numbers, comma-separated; Enter to skip): ")
		if err != nil || line == "" || line == "skip" {
			return err
		}
		selected = installSelection(line, missing)
		if len(selected) == 0 {
			fmt.Fprintln(w.out, "Choose only names or numbers from this list, separated by commas.")
		}
	}
	type step struct {
		name string
		source.ToolInstall
	}
	var steps []step
	var preview strings.Builder
	for _, name := range selected {
		install, err := plan(name)
		if err != nil {
			fmt.Fprintf(w.out, "%s: %v. Manual: %s\n", name, err, installHelp[name])
			continue
		}
		steps = append(steps, step{name, install})
		fmt.Fprintf(&preview, "  %s: %s\n", name, install.Command)
	}
	if len(steps) == 0 {
		return nil
	}
	fmt.Fprintln(&preview, "These commands may download dependencies, change system files and request administrator access.")
	fmt.Fprintln(&preview, "Review the package manager's prompts. Only configured package sources will be used.")
	answer, err := w.installPrompt(ctx, preview.String()+"Run the listed commands? Type yes to install (Enter to skip): ")
	if err != nil || answer != "yes" {
		return err
	}
	for _, s := range steps {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, origin, _ := resolve(s.name); origin != "missing" {
			fmt.Fprintln(w.out, "Skipping", s.name+": no longer missing.")
			continue
		}
		fmt.Fprintln(w.out, "Installing", s.name+"...")
		runErr := s.Run(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		path, origin, err := resolve(s.name)
		if err == nil {
			fmt.Fprintf(w.out, "%s: found (%s) %s\n", s.name, origin, printable(path))
		}
		if runErr != nil {
			return fmt.Errorf("%s installation stopped: %w; check configured package sources and permissions. Manual: %s", s.name, runErr, installHelp[s.name])
		}
		if err != nil {
			fmt.Fprintf(w.out, "%s: manager finished but client not detected. Open a new terminal and run opendevops setup --tools, or set opendevops setup --tool %s --path ABSOLUTE_PATH\n", s.name, s.name)
		}
	}
	return nil
}

func installSelection(line string, missing []string) []string {
	var names []string
	for part := range strings.SplitSeq(line, ",") {
		item := strings.TrimSpace(part)
		idx := slices.Index(missing, item)
		if idx < 0 {
			n, err := strconv.Atoi(item)
			if err != nil || n < 1 || n > len(missing) || strconv.Itoa(n) != item {
				return nil
			}
			idx = n - 1
		}
		if !slices.Contains(names, missing[idx]) {
			names = append(names, missing[idx])
		}
	}
	return names
}

// Fail closed if the preview cannot be displayed or a complete answer cannot
// be read. An interrupt ends the wizard even while the terminal is blocked.
func (w wizard) installPrompt(ctx context.Context, prompt string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if _, err := fmt.Fprint(w.out, prompt); err != nil {
		return "", err
	}
	answer := make(chan string, 1)
	go func() {
		line, err := w.in.ReadSlice('\n')
		if err != nil {
			answer <- ""
			return
		}
		answer <- string(line)
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case line := <-answer:
		if line == "" {
			return "", errSetupCancelled
		}
		return strings.TrimSpace(line), ctx.Err()
	}
}
