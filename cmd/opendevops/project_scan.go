package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func projectScan(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fail := func(msg string) int { fmt.Fprintln(stderr, "opendevops project:", msg); return 2 }
	const help = "Usage: opendevops project scan --root DIR [--graph [--names]] [--save NEW_FILE]"
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, help+"\n       opendevops project remember|history|forget|prune --root DIR --env NAME")
		return 0
	}
	fs := flag.NewFlagSet("project scan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("root", "", "Git workspace")
	graph := fs.Bool("graph", false, "read supported manifests locally")
	names := fs.Bool("names", false, "show service identifiers locally, cannot save")
	save := fs.String("save", "", "optional new descriptor")
	if args[0] != "scan" {
		return projectMemory(ctx, args, in, out, stderr)
	}
	if e := fs.Parse(args[1:]); e == flag.ErrHelp {
		fmt.Fprintln(out, help)
		return 0
	} else if e != nil || fs.NArg() != 0 || *dir == "" {
		return fail(help)
	}
	if *names && (!*graph || *save != "") {
		return fail("--names requires --graph without --save")
	}
	var report source.ProjectInventory
	var e error
	if *graph {
		report, e = source.ScanProjectGraph(ctx, *dir, *names)
	} else {
		report, e = source.ScanProject(ctx, *dir)
	}
	if e != nil {
		return fail("scan cancelled or invalid Git root")
	}
	b, e := json.MarshalIndent(report, "", "  ")
	if e != nil {
		return fail("cannot render inventory")
	}
	b = append(b, '\n')
	if _, e = out.Write(b); e != nil {
		return 2
	}
	if report.Incomplete {
		return fail("partial scan, narrow the project before saving")
	}
	if *save == "" {
		return 0
	}
	c := chat{reader: bufio.NewReaderSize(in, 1024), prompts: stderr}
	answer, e := c.read(ctx, "Save this project inventory to the new file? Type yes: ")
	if e != nil || strings.TrimSpace(answer) != "yes" || ctx.Err() != nil {
		return fail("save cancelled")
	}
	f, e := os.OpenFile(*save, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return fail("use a new file in a private directory")
	}
	_, e = f.Write(b)
	if closeErr := f.Close(); e != nil || closeErr != nil {
		return fail("inventory write failed")
	}
	return 0
}
