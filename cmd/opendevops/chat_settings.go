package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
)

const terminalSetup = "For credentials or cloud sign-in, run opendevops setup --connections in a separate terminal. Never enter secrets in chat."

func (c *chat) settingsAction(ctx context.Context, action string) error {
	switch action {
	case "settings":
		if err := c.confirm(ctx, "Read local settings and show provider and account status?"); err != nil {
			return err
		}
		if err := setup(ctx, []string{"--status"}, false, nil, c.out, c.prompts); err != nil {
			return err
		}
		fmt.Fprintln(c.out, "Current chat provider:", c.provider)
		fmt.Fprintln(c.out, terminalSetup)
	case "provider":
		return c.saveChatProvider(ctx)
	case "models":
		if err := c.confirm(ctx, "Read local settings and list models on the local server?"); err != nil {
			return err
		}
		return chatStatus(listModels(ctx, nil, c.out, c.prompts))
	case "check-api":
		return c.checkChatAPI(ctx)
	case "sessions":
		if err := c.confirm(ctx, "List locally saved sessions?"); err != nil {
			return err
		}
		return sessions([]string{"list"}, c.out)
	case "show-session", "delete-session", "resume":
		if action == "resume" && c.dirty {
			return errors.New("use /save or /clear before replacing your current history")
		}
		id, err := c.field(ctx, "Session ID")
		if err != nil {
			return err
		}
		if !session.ValidID(id) {
			return errors.New("invalid session ID")
		}
		switch action {
		case "resume":
			if err := c.confirm(ctx, "Replace in-memory history with saved session "+id+"?"); err != nil {
				return err
			}
			return c.resume(id)
		case "delete-session":
			if err := c.confirm(ctx, "Permanently delete saved session "+id+"?"); err != nil {
				return err
			}
			return sessions([]string{"delete", id}, c.out)
		default:
			if err := c.confirm(ctx, "Show the history of saved session "+id+"?"); err != nil {
				return err
			}
			return sessions([]string{"show", id}, c.out)
		}
	case "prune-sessions":
		if err := c.confirm(ctx, "Permanently delete expired local sessions?"); err != nil {
			return err
		}
		return sessions([]string{"prune"}, c.out)
	case "save":
		if err := c.confirm(ctx, "Save investigation checks and rule counts in a new local session?"); err != nil {
			return err
		}
		return c.save()
	case "rerun":
		return c.rerun(ctx) // collect previews the current targets and asks for confirmation.
	case "history":
		if err := c.confirm(ctx, "Show this chat's investigation history?"); err != nil {
			return err
		}
		printHistory(c.out, c.history)
	case "clear":
		if err := c.confirm(ctx, "Clear in-memory history, including unsaved investigations?"); err != nil {
			return err
		}
		return c.turn(ctx, "/clear")
	case "version":
		fmt.Fprintln(c.out, "opendevops", version)
	case "help":
		fmt.Fprintln(c.out, chatHelp)
	case "mcp":
		fmt.Fprintln(c.out, `Configure your MCP client to launch the CLI as a separate stdio process.
Example: opendevops mcp --serve --allow pods,events --snapshots /path/to/examples/rollout --namespace staging
Use an absolute snapshot directory. --serve authorizes the listed snapshot reads for five minutes without further prompts.
Call inspect_rollout with {"checks":["pods","events"]}.`)
	default:
		return errors.New("unknown chat settings action")
	}
	return nil
}

func (c *chat) saveChatProvider(ctx context.Context) error {
	fmt.Fprintln(c.prompts, terminalSetup)
	provider, err := c.field(ctx, "Provider (offline, local or openai)")
	if err != nil {
		return err
	}
	provider = strings.ToLower(provider)
	args := []string{"--provider", provider}
	description := provider
	switch provider {
	case "local":
		url, err := c.field(ctx, "Local API URL (e.g. "+config.DefaultLocalURL+")")
		if err != nil {
			return err
		}
		if err := config.ValidateLocalURL(url); err != nil {
			return err
		}
		model, err := c.field(ctx, "Local model ID")
		if err != nil {
			return err
		}
		if err := (config.Settings{Provider: provider, LocalModel: model}).Validate(); err != nil {
			return err
		}
		args = append(args, "--url", url, "--model", model)
		description = "local model " + model + " at " + url
	case "openai":
		description = "openai (sends messages and finding counts to OpenAI)"
	case "offline":
	default:
		return errors.New("expected provider offline, local or openai")
	}
	if err := c.confirm(ctx, "Save "+description+" for future chats, --ask and check-api? This chat keeps its current provider."); err != nil {
		return err
	}
	return setup(ctx, args, false, nil, c.out, c.prompts)
}

// The standalone check-api command uses report defaults, which can select
// OpenAI just because a key exists. Only check the provider selected for chat.
func (c *chat) checkChatAPI(ctx context.Context) error {
	if c.provider != "local" && c.provider != "openai" {
		return noModel
	}
	if err := c.confirm(ctx, "Read settings and contact "+c.provider+" for model metadata only (no generation)?"); err != nil {
		return err
	}
	cfg, err := settings()
	if err != nil {
		return err
	}
	cfg, err = cfg.ChatModel(c.provider)
	if err != nil {
		return err
	}
	return checkProvider(ctx, cfg, c.out)
}
