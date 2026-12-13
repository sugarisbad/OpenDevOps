package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"golang.org/x/term"
)

const setupUsage = `Usage: opendevops setup [--status | --remove-key]
       opendevops setup --tools
       opendevops setup --install
       opendevops setup --connections
       opendevops setup --forget NAME
       opendevops setup --tool NAME --path ABSOLUTE_PATH
       opendevops setup --tool NAME --reset
       opendevops setup --provider local --model ID [--url http://127.0.0.1:11434/v1]
       opendevops setup --provider offline|openai

Run setup in a terminal to configure optional tools and service access.
--install     Select missing packages and review installation before confirming.
--connections Configure models, GitHub, telemetry, SSH, Kubernetes, Docker and clouds.
--forget      Remove one connection and its saved token, not vendor CLI sessions.
--tools       List local executable paths without running them.
--tool        Save an absolute executable path or reset to automatic discovery.
--status      Show settings without revealing credentials or contacting providers.
--remove-key  Delete the OpenAI key from the OS credential store.`

func automaticSetup(args []string) bool {
	if os.Getenv("CI") != "" {
		return false
	}
	if len(args) == 0 || (len(args) == 1 && args[0] == "chat") {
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
	if len(args) > 0 && (args[0] == "--tools" || args[0] == "--tool") {
		return toolOptions(args, out)
	}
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
	if len(args) == 2 && args[0] == "--forget" {
		return forgetConnection(cfg, path, args[1], out)
	}
	install := len(args) == 1 && args[0] == "--install"
	connections := len(args) == 1 && args[0] == "--connections"
	if len(args) > 0 && !install && !connections {
		if args[0] != "--status" {
			return saveProvider(args, cfg, path, out)
		}
		if len(args) != 1 {
			return errors.New(setupUsage)
		}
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
		model, err := cfg.EffectiveModel()
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Report provider:", model.Provider)
		chat, err := cfg.ChatModel("")
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Chat provider:", chat.Provider)
		if model.Provider == "local" {
			fmt.Fprintln(out, "Local model:", model.LocalModel, "at", model.LocalURL)
		}
		fmt.Fprintln(out, "Saved AWS profile:", displayDefault(cfg.AWSProfile))
		fmt.Fprintln(out, "Saved Google Cloud project:", displayDefault(cfg.GCPProject))
		connectionStatus(out, cfg)
		return nil
	}
	if !interactive(in, out, stderr) {
		if auto {
			return nil
		}
		return errors.New("setup requires an interactive terminal; use environment variables in CI")
	}
	fd := int(in.(*os.File).Fd())
	w := wizard{
		in: bufio.NewReader(in), out: stderr,
		secret: func() ([]byte, error) { return term.ReadPassword(fd) },
		login:  source.Login,
		access: source.Connect,
	}
	if !connections {
		paths, found, err := config.LoadTools()
		if err != nil {
			return err
		}
		if auto && found && cfg.SetupComplete {
			return nil
		}
		if !install {
			if err := setupTools(ctx, in, stderr, false); err != nil {
				return err
			}
			paths, _, err = config.LoadTools()
			if err != nil {
				return err
			}
		}
		if err := w.offerInstall(ctx, paths); err != nil {
			return err
		}
		if install || (auto && cfg.SetupComplete) {
			return nil
		}
	}
	return w.configure(ctx, cfg, path)
}

type wizard struct {
	in     *bufio.Reader
	out    io.Writer
	secret func() ([]byte, error)
	login  func(context.Context, string, config.Settings) error
	access func(context.Context, string, source.CloudScope) error
}

func displayDefault(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

func (w wizard) prompt(label string) (string, error) {
	if _, err := fmt.Fprint(w.out, label); err != nil {
		return "", errSetupCancelled
	}
	line, err := w.in.ReadSlice('\n')
	if err != nil {
		return "", errSetupCancelled
	}
	return strings.TrimSpace(string(line)), nil
}

func (w wizard) field(label, current string) (string, error) {
	value, err := w.prompt(fmt.Sprintf("%s [%s]: ", label, printable(displayDefault(current))))
	if err != nil {
		return "", err
	}
	switch value {
	case "":
		return current, validateVisibleField(current)
	case "-":
		return "", nil
	default:
		return value, validateVisibleField(value)
	}
}

func (w wizard) openAI(ctx context.Context, cfg *config.Settings) error {
	model, err := w.field("OpenAI model ID (optional)", cfg.OpenAIModel)
	if err != nil {
		return err
	}
	cfg.OpenAIModel = model
	if err := cfg.Validate(); err != nil {
		return err
	}
	yes, err := w.prompt("Use OpenAI by default for chat and advice? Messages go to OpenAI (y to enable, n for offline, Enter to keep): ")
	if err != nil {
		return err
	}
	if affirmative(yes) {
		cfg.Provider = "openai"
	} else if strings.EqualFold(yes, "n") || strings.EqualFold(yes, "no") {
		cfg.Provider = "offline"
	} else if yes != "" {
		return errors.New("expected y, n or Enter")
	}
	if os.Getenv("OPENAI_API_KEY") != "" {
		fmt.Fprintln(w.out, "OpenAI: using OPENAI_API_KEY. Unset it to configure a stored key.")
	} else {
		label := "OpenAI API key"
		if cfg.KeyStored {
			label = "Replacement OpenAI API key"
		}
		if _, err := fmt.Fprintf(w.out, "%s (hidden, saved in the OS credential store): ", label); err != nil {
			return errSetupCancelled
		}
		password, err := w.secret()
		fmt.Fprintln(w.out)
		if err != nil {
			return errSetupCancelled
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
			fmt.Fprintln(w.out, "OpenAI key saved.")
		}
	}
	if cfg.Provider == "openai" && !cfg.KeyStored && os.Getenv("OPENAI_API_KEY") == "" {
		return errors.New("provide a key before selecting OpenAI or choose offline")
	}
	return nil
}
