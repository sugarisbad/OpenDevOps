package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
)

const sessionUsage = `Usage: opendevops sessions list | show ID | delete ID | prune
Save with chat --save [--ttl 168h] or /save. Resume with chat --resume ID.
Only check types and rule counts are recorded. Prune removes expired snapshots.`

func sessionStore() (session.Store, error) {
	path, err := config.Path()
	if err != nil {
		return session.Store{}, err
	}
	return session.Store{Dir: filepath.Join(filepath.Dir(path), "sessions")}, nil
}

func sessions(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, sessionUsage)
		return nil
	}
	store, err := sessionStore()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0 || (len(args) == 1 && args[0] == "list"):
		items, err := store.List()
		if err != nil {
			return err
		}
		if len(items) == 0 {
			fmt.Fprintln(out, "No active saved sessions.")
		}
		for _, s := range items {
			printSnapshot(out, s)
		}
	case len(args) == 2 && args[0] == "show":
		s, err := store.Load(args[1])
		if err != nil {
			return err
		}
		printSnapshot(out, s)
		printHistory(out, s.History)
	case len(args) == 2 && args[0] == "delete":
		if err := store.Delete(args[1]); err != nil {
			return err
		}
		fmt.Fprintln(out, "Deleted session", args[1])
	case len(args) == 1 && args[0] == "prune":
		n, err := store.Prune()
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Expired sessions removed:", n)
	default:
		return errors.New(sessionUsage)
	}
	return nil
}

func printSnapshot(w io.Writer, s session.Snapshot) {
	fmt.Fprintf(w, "%s | %s | investigations: %d | latest: %v | expires %s\n",
		s.ID, s.Created.UTC().Format(time.RFC3339), len(s.History), s.History[len(s.History)-1].Checks,
		s.Expires.UTC().Format(time.RFC3339))
}

func printHistory(w io.Writer, history []session.Entry) {
	if len(history) == 0 {
		fmt.Fprintln(w, "No completed investigations.")
		return
	}
	fmt.Fprintln(w, "Investigation history | recorded observations, not current state")
	for i, entry := range history {
		fmt.Fprintf(w, "%d. %s %v\n", i+1, entry.At.UTC().Format(time.RFC3339), entry.Checks)
		if len(entry.Counts) == 0 {
			fmt.Fprintln(w, "   No matching rules.")
		}
		for _, id := range slices.Sorted(maps.Keys(entry.Counts)) {
			fmt.Fprintf(w, "   %s x%d  %s\n", id, entry.Counts[id], analysis.RuleTitle(id))
		}
	}
}

type memory struct {
	history           []session.Entry
	ttl               time.Duration
	dirty, historical bool
}

func (c *chat) remember(steps []planner.Step, findings []analysis.Finding) {
	kinds := make([]planner.Kind, len(steps))
	for i, step := range steps {
		kinds[i] = step.Kind
	}
	c.history = append(c.history, session.Record(kinds, findings))
	if len(c.history) > session.MaxHistory {
		c.history = c.history[1:]
	}
	c.dirty, c.historical = true, false
	c.summary = advisor.Summary(findings)
}

func (c *chat) save() error {
	if !c.dirty {
		return errors.New("no new completed investigations to save")
	}
	store, err := sessionStore()
	if err != nil {
		return err
	}
	s, err := store.Save(c.history, c.ttl)
	if err != nil {
		return err
	}
	c.dirty = false
	fmt.Fprint(c.out, "Saved session ")
	printSnapshot(c.out, s)
	return nil
}

func (c *chat) resume(id string) error {
	store, err := sessionStore()
	if err != nil {
		return err
	}
	s, err := store.Load(id)
	if err != nil {
		return err
	}
	c.history = s.History
	c.dirty, c.historical = false, true
	c.summary = advisor.HistoricalSummary(s.History[len(s.History)-1].Counts)
	fmt.Fprint(c.out, "Resumed session ")
	printSnapshot(c.out, s)
	fmt.Fprintln(c.out, "Historical results only. Use /history, /ask QUESTION or /rerun with fresh targets and confirmation.")
	return nil
}

func (c *chat) rerun(ctx context.Context) error {
	if len(c.history) == 0 {
		return errors.New("nothing to rerun; complete an investigation or resume a session")
	}
	last := c.history[len(c.history)-1]
	fmt.Fprintln(c.prompts, "Rechecking with current targets. Original targets were not saved.")
	result, err := c.collect(ctx, last.Checks)
	if err != nil {
		return err
	}
	c.remember(result.Steps, result.Findings)
	current := c.history[len(c.history)-1].Counts
	ids := maps.Clone(last.Counts)
	maps.Copy(ids, current)
	fmt.Fprintln(c.out, "Rule counts | previous -> current (targets may differ)")
	if len(ids) == 0 {
		fmt.Fprintln(c.out, "No matching rules in either report.")
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		fmt.Fprintf(c.out, "  %s: %d -> %d\n", id, last.Counts[id], current[id])
	}
	return nil
}
