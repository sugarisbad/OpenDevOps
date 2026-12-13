package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

func (c *chat) reportAction(ctx context.Context, action string) error {
	args := []string{action}
	var description string
	switch action {
	case "ci", "diagnose":
		label, operation := "GitHub Actions jobs JSON file", "Analyze GitHub Actions jobs in"
		if action == "diagnose" {
			label, operation = "Saved log file", "Diagnose the saved log"
		}
		path, err := c.reportFile(ctx, label)
		if err != nil {
			return err
		}
		args = append(args, "--file="+path)
		description = fmt.Sprintf("%s %q?", operation, path)
	case "review", "checklist":
		description = "Review "
		choices := "file/staged/base/head"
		if action == "checklist" {
			version, err := c.field(ctx, "Release version (vX.Y.Z)")
			if err != nil {
				return err
			}
			args = append(args, "--version="+version)
			description = fmt.Sprintf("Build the release checklist for %q from ", version)
			choices = "file/base/head"
		}
		mode, err := c.field(ctx, "Diff source ("+choices+")")
		if err != nil {
			return err
		}
		if c.replay() && !strings.EqualFold(mode, "file") {
			return errors.New("choose file in snapshot chat; live Git is disabled")
		}
		switch strings.ToLower(mode) {
		case "file":
			path, err := c.reportFile(ctx, "Patch file")
			if err != nil {
				return err
			}
			args = append(args, "--file="+path)
			description += fmt.Sprintf("patch file %q?", path)
		case "staged":
			if action != "review" {
				return errors.New("staged changes are only supported by review")
			}
			args = append(args, "--staged=true")
			description += "staged Git changes?"
		case "base":
			base, err := c.field(ctx, "Git base ref")
			if err != nil {
				return err
			}
			args = append(args, "--base="+base)
			description += fmt.Sprintf("committed changes since HEAD diverged from %q?", base)
		case "head":
			description += "tracked Git changes against HEAD?"
		default:
			return fmt.Errorf("choose a diff source: %s", choices)
		}
	case "fix":
		return c.fixAction(ctx)
	default:
		return errors.New("unknown report action")
	}
	if err := c.confirm(ctx, description); err != nil {
		return err
	}
	return chatStatus(run(ctx, args, strings.NewReader(""), c.out, c.prompts))
}

func (c *chat) reportFile(ctx context.Context, label string) (string, error) {
	path, err := c.field(ctx, label)
	if err != nil {
		return "", err
	}
	if path == "-" {
		return "", errors.New("enter a file path; stdin is reserved for chat")
	}
	return path, nil
}

func (c *chat) fixAction(ctx context.Context) error {
	repo, err := c.field(ctx, "Local Git repository root")
	if err != nil {
		return err
	}
	base, err := c.field(ctx, "Local base branch")
	if err != nil {
		return err
	}
	file, err := c.reportFile(ctx, "Repository-relative Dockerfile path")
	if err != nil {
		return err
	}
	line, err := c.field(ctx, "FROM line number (1-based)")
	if err != nil {
		return err
	}
	digest, err := c.field(ctx, "Independently verified image digest (sha256:HEX)")
	if err != nil {
		return err
	}
	destination, err := c.optional(ctx, "GitHub destination (OWNER/REPO, blank for local test only)")
	if err != nil {
		return err
	}
	args := []string{"--repo=" + repo, "--base=" + base, "--file=" + file, "--line=" + line, "--digest=" + digest}
	description := fmt.Sprintf("Test an image pin to %q in %q on branch %q, file %q, line %q?", digest, repo, base, file, line)
	if destination != "" {
		args = append(args, "--publish="+destination)
		description += fmt.Sprintf(" This will inspect GitHub repository %q. Publishing a draft PR requires separate exact approval.", destination)
	}
	if err := c.confirm(ctx, description); err != nil {
		return err
	}
	return chatStatus(runFix(ctx, args, c.input(ctx), c.out, c.prompts))
}
