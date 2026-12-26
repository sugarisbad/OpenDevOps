package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func projectMemory(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fail := func(msg string) int { fmt.Fprintln(stderr, "opendevops project:", msg); return 2 }
	const usage = "project remember|history|forget|prune --root DIR --env NAME [--id ID]"
	fs := flag.NewFlagSet("project memory", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", "", "Git workspace")
	env := fs.String("env", "", "explicit project environment")
	var id, descriptor, incident string
	var graph bool
	ttl := session.DefaultTTL
	action := args[0]
	switch action {
	case "remember":
		fs.BoolVar(&graph, "graph", false, "read supported manifests")
		fs.StringVar(&descriptor, "import", "", "migrate a reviewed v1 inventory")
		fs.StringVar(&incident, "incident", "", "local regional snapshot for status-only history")
		fs.DurationVar(&ttl, "ttl", ttl, "retention 1h to 720h")
	case "history", "forget":
		fs.StringVar(&id, "id", "", "event ID")
	case "prune":
	default:
		return fail(usage)
	}
	if e := fs.Parse(args[1:]); e == flag.ErrHelp {
		fs.SetOutput(out)
		fmt.Fprintln(out, usage)
		fs.PrintDefaults()
		return 0
	} else if e != nil || fs.NArg() != 0 || *root == "" || *env == "" || graph && descriptor != "" || session.ValidateTTL(ttl) != nil {
		return fail(usage)
	}
	cfg, e := config.Path()
	if e != nil {
		return fail("configuration unavailable")
	}
	store, e := session.NewProjectStore(filepath.Dir(cfg), *root, *env)
	if e != nil {
		return fail("invalid project or environment")
	}
	confirm := func(prompt string) bool {
		c := chat{reader: bufio.NewReaderSize(in, 1024), prompts: stderr}
		a, err := c.read(ctx, prompt+" Type yes: ")
		return err == nil && a == "yes" && ctx.Err() == nil
	}
	if action == "forget" {
		if !session.ValidID(id) || !confirm("Delete the selected local event?") || store.Forget(id) != nil {
			return fail("event not deleted")
		}
		fmt.Fprintln(out, "Event deleted")
		return 0
	}
	if action == "history" || action == "prune" {
		if action == "prune" && !confirm("Remove validated expired events in this scope?") {
			return fail("prune cancelled")
		}
		history, err := store.History(id, action == "prune")
		if err != nil {
			return fail("event missing, expired, corrupt or history too large")
		}
		if json.NewEncoder(out).Encode(history) != nil {
			return 2
		}
		return 0
	}
	var v source.ProjectInventory
	switch {
	case descriptor != "":
		raw, err := source.ReadSnapshot(filepath.Dir(descriptor), filepath.Base(descriptor))
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		if err != nil || dec.Decode(&v) != nil || dec.Decode(new(any)) != io.EOF {
			return fail("invalid descriptor")
		}
	case graph:
		v, e = source.ScanProjectGraph(ctx, *root, false)
	default:
		v, e = source.ScanProject(ctx, *root)
	}
	if e != nil || !session.ProjectSafe(v) {
		return fail("incomplete or unsupported inventory")
	}
	states := map[string]string{}
	if incident != "" {
		s, r, err := decodeRegional(source.ReadSnapshot(filepath.Dir(incident), filepath.Base(incident)))
		if err != nil {
			return fail("invalid incident snapshot")
		}
		for _, check := range regionalChecks(s, r) {
			states[check.Source] = check.State
		}
	}
	if json.NewEncoder(stderr).Encode(map[string]any{"inventory": v, "incident": states, "environment": *env, "retention": ttl.String()}) != nil {
		return fail("preview failed")
	}
	if !confirm("Save this local project event?") {
		return fail("save cancelled")
	}
	event, err := store.Save(v, states, ttl)
	if err != nil {
		return fail("cannot save project event")
	}
	if json.NewEncoder(out).Encode(event) != nil {
		return 2
	}
	return 0
}

// Project history is advisory. It cannot supply a scope, tool parameters,
// credentials or authorization. Only the current reads enter model input.
func (o releaseOptions) compareHistory(w io.Writer, checks []analysis.RegionalCheck) error {
	cfg, e := config.Path()
	if e != nil {
		return e
	}
	store, e := session.NewProjectStore(filepath.Dir(cfg), o.projectRoot, o.projectEnv)
	if e != nil {
		return e
	}
	h, e := store.History(o.projectEvent, false)
	if e != nil {
		return e
	}
	ev := h.Events[0]
	nodes, edges := 0, 0
	if g := ev.Inventory.Graph; g != nil {
		nodes = len(g.Nodes)
		edges = len(g.Edges)
	}
	fmt.Fprintf(w, "Operator-selected history %s | %d signals, %d nodes, %d edges. Target identity not established by history.\n", ev.Created.UTC().Format(time.RFC3339), len(ev.Inventory.Signals), nodes, edges)
	for _, v := range checks {
		if prior, ok := ev.Incident[v.Source]; ok {
			fmt.Fprintf(w, "Historical %s=%s | selected observation=%s\n", v.Source, prior, v.State)
		}
	}
	return nil
}
