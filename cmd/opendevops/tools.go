package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func showTools(paths config.ToolPaths, out io.Writer) {
	fmt.Fprintln(out, "Optional CLI tools | File checks only. Missing tools are OK for saved reports.")
	for _, name := range source.ToolNames() {
		path, origin, err := source.ResolveTool(name, paths)
		if err != nil && origin == "override" {
			origin = "unavailable"
			path = paths[name]
		}
		fmt.Fprintf(out, "  %-17s %-12s %s\n", name, origin, printable(path))
	}
	fmt.Fprintln(out, "Set a path: opendevops setup --tool NAME --path ABSOLUTE_PATH")
	fmt.Fprintln(out, "Auto-detect again: opendevops setup --tool NAME --reset")
}

func toolOptions(args []string, out io.Writer) error {
	paths, _, err := config.LoadTools()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "--tools":
		showTools(paths, out)
		return nil
	case len(args) == 4 && args[0] == "--tool" && args[2] == "--path":
		if err := source.ValidateTool(args[1], args[3]); err != nil {
			return err
		}
		paths[args[1]] = args[3]
	case len(args) == 3 && args[0] == "--tool" && args[2] == "--reset" && slices.Contains(source.ToolNames(), args[1]):
		delete(paths, args[1])
	default:
		return errors.New(setupUsage)
	}
	if err := paths.Save(); err != nil {
		return err
	}
	fmt.Fprintln(out, "Updated", args[1]+". Check with opendevops setup --tools.")
	return nil
}

func setupTools(ctx context.Context, in io.Reader, out io.Writer, auto bool) error {
	paths, exists, err := config.LoadTools()
	if err != nil || (auto && exists) {
		return err
	}
	showTools(paths, out)
	w := wizard{in: bufio.NewReader(in), out: out}
	for {
		name, err := w.prompt("Tool name to configure (Enter to continue): ")
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if name == "" {
			return paths.Save()
		}
		if !slices.Contains(source.ToolNames(), name) {
			fmt.Fprintln(out, "Choose a tool from the list above.")
			continue
		}
		for {
			path, err := w.prompt("Absolute path to " + name + " (without quotes, - to reset, Enter to skip): ")
			if err != nil {
				return err
			}
			if path == "" {
				break
			}
			if path == "-" {
				delete(paths, name)
			} else {
				if len(path) >= 2 && path[0] == '"' && path[len(path)-1] == '"' {
					path = path[1 : len(path)-1]
				}
				if err := source.ValidateTool(name, path); err != nil {
					fmt.Fprintln(out, err)
					continue
				}
				paths[name] = path
			}
			fmt.Fprintln(out, "Updated", name+". Press Enter at the tool list to save.")
			break
		}
	}
}
