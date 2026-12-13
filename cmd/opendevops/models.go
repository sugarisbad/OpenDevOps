package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

func saveProvider(args []string, cfg config.Settings, path string, out io.Writer) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	provider := fs.String("provider", "", "")
	model := fs.String("model", "", "")
	url := fs.String("url", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *provider == "" {
		return errors.New(setupUsage)
	}
	if *provider == "local" {
		cfg.LocalURL = cmp.Or(*url, cfg.LocalURL, config.DefaultLocalURL)
		cfg.LocalModel = cmp.Or(*model, cfg.LocalModel)
	} else if *model != "" || *url != "" {
		return errors.New("--model and --url require --provider local")
	}
	cfg.Provider = *provider
	if err := cfg.Save(path); err != nil {
		return err
	}
	fmt.Fprintln(out, "Saved provider:", cfg.Provider, "(chat, --ask and check-api). Run opendevops setup --status to check overrides.")
	return nil
}

func settings() (config.Settings, error) {
	path, err := config.Path()
	if err != nil {
		return config.Settings{}, err
	}
	cfg, _, err := config.Load(path)
	return cfg, err
}

func listModels(ctx context.Context, args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("models", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", "", "local API root (default: saved URL or "+config.DefaultLocalURL+")")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "Usage: opendevops models [--url URL]")
		return 2
	}
	cfg, err := settings()
	if err == nil {
		var ids []string
		ids, err = advisor.LocalModels(ctx, cmp.Or(*url, os.Getenv("OPENDEVOPS_LOCAL_URL"), cfg.LocalURL, config.DefaultLocalURL))
		if err == nil {
			for _, id := range ids {
				fmt.Fprintln(out, id)
			}
			if len(ids) == 0 {
				fmt.Fprintln(out, "No local models found. Load a model on your server first.")
			}
			return 0
		}
	}
	fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
	return 2
}

var noModel = errors.New("no model enabled; select a local model with setup --provider local --model ID or configure OpenAI with OPENAI_API_KEY and --provider openai")

func checkModel(ctx context.Context, out io.Writer) error {
	cfg, err := settings()
	if err != nil {
		return err
	}
	cfg, err = cfg.EffectiveModel()
	if err != nil {
		return err
	}
	return checkProvider(ctx, cfg, out)
}

func checkProvider(ctx context.Context, cfg config.Settings, out io.Writer) error {
	switch cfg.Provider {
	case "local":
		ids, err := advisor.LocalModels(ctx, cfg.LocalURL)
		if err != nil {
			return err
		}
		if !slices.Contains(ids, cfg.LocalModel) {
			return errors.New("configured model not listed; run opendevops models to find its exact ID")
		}
		fmt.Fprintln(out, "Local model listed:", cfg.LocalModel, "No generation requested.")
	case "openai":
		key, err := cfg.OpenAIKey()
		if err != nil {
			return err
		}
		model, err := advisor.CheckModel(ctx, key, cmp.Or(os.Getenv("OPENDEVOPS_MODEL"), cfg.OpenAIModel))
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "OpenAI model metadata accessible: %s. No generation requested; quota and billing not verified.\n", printable(model))
	default:
		return noModel
	}
	return nil
}

func clients(cfg config.Settings) (advisor.Complete, advisor.Decide, error) {
	switch cfg.Provider {
	case "local":
		return func(ctx context.Context, instructions, input string) (*advisor.Advice, error) {
			return advisor.LocalComplete(ctx, cfg.LocalURL, cfg.LocalModel, instructions, input)
		}, advisor.LocalTools(cfg.LocalURL, cfg.LocalModel), nil
	case "openai":
		key, err := cfg.OpenAIKey()
		if err != nil {
			return nil, nil, err
		}
		model := cmp.Or(os.Getenv("OPENDEVOPS_MODEL"), cfg.OpenAIModel)
		return advisor.OpenAI(key, model), advisor.OpenAITools(key, model), nil
	default:
		return nil, nil, noModel
	}
}

func ask(ctx context.Context, question string, findings []analysis.Finding) (*advisor.Advice, error) {
	cfg, err := settings()
	if err != nil {
		return nil, err
	}
	cfg, err = cfg.EffectiveModel()
	if err != nil {
		return nil, err
	}
	complete, _, err := clients(cfg)
	if err != nil {
		return nil, err
	}
	return complete.Explain(ctx, question, advisor.Summary(findings))
}
