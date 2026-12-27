package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v3/internal/config"
	"github.com/sugarisbad/OpenDevOps/v3/internal/session"
	"github.com/sugarisbad/OpenDevOps/v3/internal/taskapi"
	"io"
	"os"
	"strings"
)

func runInvestigation(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fail := func() int {
		fmt.Fprintln(stderr, "Expected agent investigate [--remember] [--budget 1..5] [--local URL --model NAME --allow-local] < incident.log (optional separator line ---followup---)")
		return 2
	}
	if len(args) == 0 || args[0] == "--help" {
		fmt.Fprintln(out, "agent review --help | agent investigate --help | agent memory --help | agent lab-adapter < evidence.json | agent lab-plan repair|rollback INCIDENT_ID < deployment.json")
		return 0
	}
	open := func() (session.IncidentMemory, error) {
		return session.OpenIncidents(os.Getenv("OPENDEVOPS_MEMORY_PROJECT"), os.Getenv("OPENDEVOPS_MEMORY_ACTOR"))
	}
	memoryFail := func() int {
		fmt.Fprintln(stderr, "Memory unavailable or conflicting. Check scope, integrity and retention in docs/agent-3.md.")
		return 1
	}
	if args[0] == "review" {
		fs := flag.NewFlagSet("agent review", flag.ContinueOnError)
		fs.SetOutput(out)
		provider := fs.String("provider", "", "local or ollama, default deterministic")
		local := fs.String("local", "", "loopback OpenAI-compatible /v1 endpoint")
		model := fs.String("model", "", "exact advertised model ID")
		allow := fs.Bool("allow-local", false, "allow sending catalog IDs only")
		calls := fs.Int("max-calls", 1, "0 disables inference, maximum 2")
		if e := fs.Parse(args[1:]); e == flag.ErrHelp {
			return 0
		} else if e != nil || fs.NArg() != 0 || *calls < 0 || *calls > 2 {
			return 2
		}
		if *provider != "" {
			if (*provider != "local" && *provider != "ollama") || !*allow || config.ValidateLocalURL(*local) != nil || *model == "" {
				return 2
			}
		} else if *allow || *local != "" || *model != "" {
			return 2
		}
		raw, e := io.ReadAll(io.LimitReader(in, 65537))
		if e != nil || len(raw) > 65536 {
			return 2
		}
		parts := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n---followup---\n")
		if len(parts) != 2 {
			return 2
		}
		result := advisor.ReviewSignals(ctx, parts[0], parts[1], *provider, *local, *model, *calls)
		if json.NewEncoder(out).Encode(result) != nil {
			return 1
		}
		return 0
	}
	if args[0] == "lab-adapter" && len(args) == 1 {
		b, e := io.ReadAll(io.LimitReader(in, 1025))
		v := taskapi.LabAdapter(b)
		if e != nil || v == nil {
			fmt.Fprintln(stderr, "invalid lab adapter evidence")
			return 2
		}
		if json.NewEncoder(out).Encode(v) != nil {
			return 1
		}
		return 0
	}
	if args[0] == "lab-plan" {
		if len(args) != 3 {
			return fail()
		}
		b, e := io.ReadAll(io.LimitReader(in, (256<<10)+1))
		v := taskapi.LabPlan(b, args[1], args[2])
		if e != nil || v == nil {
			fmt.Fprintln(stderr, "unsupported disposable lab snapshot")
			return 2
		}
		if json.NewEncoder(out).Encode(v) != nil {
			return 1
		}
		return 0
	}
	if args[0] == "memory" {
		if len(args) == 2 && args[1] == "--help" {
			fmt.Fprintln(out, "agent memory history | export | forget ID | confirm ID resolved|unresolved")
			return 0
		}
		m, e := open()
		if e != nil {
			return memoryFail()
		}
		var h session.IncidentHistory
		switch {
		case len(args) == 2 && (args[1] == "history" || args[1] == "export"):
			h, e = m.History()
		case len(args) == 3 && args[1] == "forget":
			h, e = m.Update(args[2], "forget")
		case len(args) == 4 && args[1] == "confirm" && (args[3] == "resolved" || args[3] == "unresolved"):
			h, e = m.Update(args[2], args[3])
		default:
			return fail()
		}
		if e != nil || json.NewEncoder(out).Encode(h) != nil {
			return memoryFail()
		}
		return 0
	}
	if args[0] != "investigate" {
		return fail()
	}
	fs := flag.NewFlagSet("agent investigate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	save := fs.Bool("remember", false, "")
	budget := fs.Int("budget", 5, "")
	local := fs.String("local", "", "")
	model := fs.String("model", "", "")
	allow := fs.Bool("allow-local", false, "")
	if err := fs.Parse(args[1:]); err == flag.ErrHelp {
		fmt.Fprintln(out, "agent investigate [--remember] [--budget 1..5] [--local http://127.0.0.1:PORT/v1 --model NAME --allow-local] < incident.log\nSeparate snapshots with a line containing ---followup---. JSON journal only. No writes.")
		return 0
	} else if err != nil || fs.NArg() != 0 {
		return fail()
	}
	var rank analysis.RankIncident
	if *allow || *local != "" || *model != "" {
		if config.ValidateLocalURL(*local) != nil || !*allow || *local == "" || *model == "" {
			return fail()
		}
		rank = func(c context.Context, ids []string) (string, error) {
			v, e := advisor.RankRules(c, "local", "", *local, *model, ids, func(string) bool { return *allow })
			if e != nil || v.State == "rejected" {
				return "", nil
			}
			if v.State != "advisory" {
				return "", errors.New("unavailable")
			}
			return v.Priority, nil
		}
	}
	b, e := io.ReadAll(io.LimitReader(in, 65537))
	if e != nil || len(b) > 65536 {
		return fail()
	}
	parts := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n---followup---\n")
	if len(parts) > 2 {
		return fail()
	}
	follow := ""
	if len(parts) == 2 {
		follow = parts[1]
	}
	r := analysis.Investigate(ctx, parts[0], follow, analysis.IncidentPolicy{Budget: *budget, AllowLocal: *allow}, rank)
	if *save && r.State != "stopped" {
		m, e := open()
		if e != nil {
			return memoryFail()
		}
		h, e := m.SaveIncident(r)
		if e != nil {
			return memoryFail()
		}
		last := h.Records[len(h.Records)-1]
		previous := 0
		for _, v := range h.Records[:len(h.Records)-1] {
			if !v.Stale && r.Priority != "" && v.Recommendation == r.Priority {
				previous++
			}
		}
		if json.NewEncoder(out).Encode(struct {
			analysis.Investigation
			ID    string `json:"memory_id"`
			Prior int    `json:"prior_matches_advisory"`
		}{r, last.ID, previous}) != nil {
			return 1
		}
		return 0
	}
	if json.NewEncoder(out).Encode(r) != nil || r.State == "stopped" {
		return 1
	}
	return 0
}
