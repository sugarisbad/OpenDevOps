package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sugarisbad/OpenDevOps/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/internal/config"
	"github.com/sugarisbad/OpenDevOps/internal/source"
	"golang.org/x/term"
)

const setupUsage = `Usage: opendevops setup [--status | --remove-key]

Run setup in a terminal to change your OpenAI key, AWS profile or Google Cloud project.
--status      Show settings without revealing credentials or contacting providers.
--remove-key  Delete the OpenAI key from the OS credential store.`

func automaticSetup(args []string) bool {
	if os.Getenv("CI") != "" {
		return false
	}
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "review", "diagnose", "ci", "terraform", "opentofu", "ansible", "gitops", "check-api":
	default:
		return false
	}
	for _, arg := range args[1:] {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch name {
		case "json", "github", "h", "help", "fail-on-finding":
			return false
		}
	}
	return true
}

func interactive(in io.Reader, out, stderr io.Writer) bool {
	for _, stream := range []any{in, out, stderr} {
		f, ok := stream.(*os.File)
		if !ok || !term.IsTerminal(int(f.Fd())) {
			return false
		}
	}
	return true
}

func setup(ctx context.Context, args []string, auto bool, in io.Reader, out, stderr io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, setupUsage)
		return nil
	}
	path, err := config.Path()
	if err != nil {
		return err
	}
	cfg, exists, err := config.Load(path)
	if len(args) == 1 && args[0] == "--remove-key" {
		if removeErr := cfg.RemoveKey(); removeErr != nil {
			return removeErr
		}
		if err != nil {
			return fmt.Errorf("key removed, but cannot update configuration: %w", err)
		}
		if exists {
			if err := cfg.Save(path); err != nil {
				return fmt.Errorf("key removed, but cannot update configuration: %w", err)
			}
		}
		fmt.Fprintln(out, "Saved OpenAI key removed. Environment variables are unaffected.")
		return nil
	}
	if err != nil {
		return err
	}
	if auto && exists {
		return nil
	}
	if len(args) > 0 {
		if len(args) != 1 {
			return errors.New(setupUsage)
		}
		switch args[0] {
		case "--status":
			fmt.Fprintln(out, "Config:", path)
			if !exists {
				fmt.Fprintln(out, "Setup has not been completed.")
			}
			keySource := "not configured"
			if os.Getenv("OPENAI_API_KEY") != "" {
				keySource = "OPENAI_API_KEY environment variable"
			} else if cfg.KeyStored {
				keySource = "OS credential store (not verified)"
			}
			fmt.Fprintln(out, "OpenAI:", keySource)
			fmt.Fprintln(out, "Saved AWS profile:", displayDefault(cfg.AWSProfile))
			fmt.Fprintln(out, "Saved Google Cloud project:", displayDefault(cfg.GCPProject))
			return nil
		default:
			return errors.New(setupUsage)
		}
	}
	if !interactive(in, out, stderr) {
		return errors.New("setup requires an interactive terminal; use environment variables in CI")
	}
	fd := int(in.(*os.File).Fd())
	w := wizard{
		in: bufio.NewReader(in), out: stderr,
		secret: func() ([]byte, error) { return term.ReadPassword(fd) },
		login:  source.Login,
	}
	return w.configure(ctx, cfg, path)
}

type wizard struct {
	in     *bufio.Reader
	out    io.Writer
	secret func() ([]byte, error)
	login  func(context.Context, string, config.Settings) error
}

func displayDefault(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

func (w wizard) prompt(label string) (string, error) {
	fmt.Fprint(w.out, label)
	line, err := w.in.ReadString('\n')
	if err != nil {
		return "", errors.New("setup cancelled")
	}
	return strings.TrimSpace(line), nil
}

func (w wizard) field(label, current string) (string, error) {
	value, err := w.prompt(fmt.Sprintf("%s [%s]: ", label, displayDefault(current)))
	if err != nil {
		return "", err
	}
	switch value {
	case "":
		return current, nil
	case "-":
		return "", nil
	default:
		return value, nil
	}
}

func (w wizard) configure(ctx context.Context, cfg config.Settings, path string) error {
	fmt.Fprintln(w.out, "\nOpenDevOps setup")
	fmt.Fprintln(w.out, "All providers are optional. Press Enter to skip or keep a setting.")
	if os.Getenv("OPENAI_API_KEY") != "" {
		fmt.Fprintln(w.out, "OpenAI: using OPENAI_API_KEY. Unset it to configure a stored key.")
	} else {
		label := "OpenAI API key"
		if cfg.KeyStored {
			label = "Replacement OpenAI API key"
		}
		fmt.Fprintf(w.out, "%s (hidden, saved in the OS credential store): ", label)
		password, err := w.secret()
		fmt.Fprintln(w.out)
		if err != nil {
			return errors.New("could not read hidden input; setup cancelled")
		}
		defer clear(password)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(password) > 0 {
			if err := cfg.StoreKey(strings.TrimSpace(string(password))); err != nil {
				return err
			}
			clear(password)
			if err := cfg.Save(path); err != nil {
				return fmt.Errorf("key stored, but preferences could not be saved: %w; use opendevops setup --remove-key to delete it", err)
			}
			fmt.Fprintln(w.out, "OpenAI key saved. Run opendevops check-api to verify access.")
		}
	}
	fmt.Fprintln(w.out, "\nCloud defaults for Kubernetes and Helm. Enter names only, never secrets. Use - to clear.")
	for _, provider := range []string{"aws", "gcloud"} {
		label, field, action := "AWS profile name", &cfg.AWSProfile, "Configure this profile with AWS CLI SSO now?"
		if provider == "gcloud" {
			label, field, action = "Google Cloud project ID", &cfg.GCPProject, "Sign in with the Google Cloud CLI now?"
		}
		for {
			value, err := w.field(label, *field)
			if err != nil {
				return err
			}
			previous := *field
			*field = value
			if err := cfg.Validate(); err != nil {
				*field = previous
				fmt.Fprintln(w.out, err)
				continue
			}
			break
		}
		if *field == "" {
			continue
		}
		if provider == "aws" && (os.Getenv("AWS_PROFILE") != "" || os.Getenv("AWS_DEFAULT_PROFILE") != "") {
			fmt.Fprintln(w.out, "AWS profile environment variables take priority in live checks.")
		}
		if provider == "gcloud" && os.Getenv("CLOUDSDK_CORE_PROJECT") != "" {
			fmt.Fprintln(w.out, "CLOUDSDK_CORE_PROJECT takes priority in live checks.")
		}
		reply, err := w.prompt(action + " [y/N]: ")
		if err != nil {
			return err
		}
		if strings.EqualFold(reply, "yes") || strings.EqualFold(reply, "y") {
			if err := w.login(ctx, provider, cfg); err != nil {
				return fmt.Errorf("%s sign-in failed: %w; run opendevops setup to retry or select an existing profile", provider, err)
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := cfg.Save(path); err != nil {
		return err
	}
	fmt.Fprintln(w.out, "Setup complete. Change settings with opendevops setup.")
	return nil
}

func openAIKey() (string, error) {
	if key := os.Getenv("OPENAI_API_KEY"); key != "" {
		return key, nil
	}
	path, err := config.Path()
	if err != nil {
		return "", errors.New("set OPENAI_API_KEY or run opendevops setup")
	}
	cfg, _, err := config.Load(path)
	if err != nil {
		return "", err
	}
	return cfg.OpenAIKey()
}

func ask(ctx context.Context, question string, findings []analysis.Finding) (*advisor.Advice, error) {
	key, err := openAIKey()
	if err != nil {
		return nil, err
	}
	return advisor.Ask(ctx, key, os.Getenv("OPENDEVOPS_MODEL"), question, findings)
}
