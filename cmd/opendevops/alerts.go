package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"github.com/sugarisbad/OpenDevOps/v2/internal/taskapi"
)

func runAlerts(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "loop" {
		fs := flag.NewFlagSet("alerts loop", flag.ContinueOnError)
		fs.SetOutput(stderr)
		root := fs.String("build-root", "", "absolute private project root")
		project := fs.String("project", "", "project name")
		run := fs.Bool("run", false, "run bounded local snapshot checks and persist history")
		if err := fs.Parse(args[1:]); err == flag.ErrHelp {
			return 0
		} else if err != nil || fs.NArg() != 0 || *root == "" || *project == "" {
			return 2
		}
		enc := json.NewEncoder(out)
		if !*run {
			v := taskapi.SREStatus(*root, *project)
			if enc.Encode(v) != nil || v.State == "unavailable" {
				return 1
			}
			return 0
		}
		if e := taskapi.RunSRE(ctx, *root, *project, func(v taskapi.SREEvent) error { return enc.Encode(v) }); e != nil {
			fmt.Fprintln(stderr, "SRE loop stopped. Check policy, history, stop file and writer lock.")
			return 1
		}
		return 0
	}
	fs := flag.NewFlagSet("alerts", flag.ContinueOnError)
	fs.SetOutput(stderr)
	ns := fs.String("namespace", "", "single namespace for live GETs")
	am := fs.String("alertmanager", "", "Alertmanager origin")
	prom := fs.String("prometheus", "", "optional Prometheus origin")
	loki := fs.String("loki", "", "optional Loki origin")
	graf := fs.String("grafana", "", "optional Grafana origin")
	live := fs.Bool("run", false, "request one confirmed batch of GETs")
	watch := fs.String("watch", "", "monitor one local frame file, no network")
	rounds := fs.Int("rounds", 1, "number of local snapshots, 1-60")
	every := fs.Duration("every", time.Minute, "local interval, 10s-1h")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	enc := json.NewEncoder(out)
	fail := func() int {
		fmt.Fprintln(stderr, "Alert collection stopped. Check scope, access, time window and input limits.")
		return 1
	}
	if *watch != "" {
		if *live || *am+*prom+*loki+*graf+*ns != "" || *rounds < 1 || *rounds > 60 || *every < 10*time.Second || *every > time.Hour {
			return 2
		}
		if err := watchAlerts(ctx, *watch, *rounds, *every, enc); err != nil {
			return fail()
		}
		return 0
	}
	if fs.NFlag() == 0 {
		b, e := io.ReadAll(io.LimitReader(in, 2097153))
		if e != nil {
			return fail()
		}
		r, e := analysis.ReplayAlerts(b)
		if e != nil || enc.Encode(r) != nil {
			return fail()
		}
		return 0
	}
	if !*live || !source.ValidNamespace(*ns) || source.ValidateEndpoint(*am) != nil || *rounds != 1 || *every != time.Minute {
		return 2
	}
	end := time.Now().UTC().Truncate(time.Second)
	f := analysis.AlertFrame{At: end, Namespace: *ns}
	type read struct {
		kind, url string
		target    *json.RawMessage
	}
	reads := []read{{"alertmanager", *am, &f.Alerts}, {"prometheus", *prom, &f.Prometheus}, {"loki", *loki, &f.Loki}, {"grafana", *graf, &f.Grafana}}
	for _, v := range reads {
		if v.url == "" {
			continue
		}
		if source.ValidateEndpoint(v.url) != nil {
			return 2
		}
		fmt.Fprintf(stderr, "GET %s %q namespace %q (one request)\n", v.kind, v.url, *ns)
	}
	fmt.Fprint(stderr, "Read this batch? Type yes: ")
	line, e := bufio.NewReader(io.LimitReader(in, 16)).ReadString('\n')
	if e != nil || strings.TrimSpace(line) != "yes" {
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	for _, v := range reads {
		if v.url == "" {
			continue
		}
		raw, e := source.Telemetry(ctx, v.kind, v.url, *ns, end.Add(-5*time.Minute), end, 100)
		if e != nil {
			return fail()
		}
		*v.target = json.RawMessage(raw)
	}
	var window analysis.AlertWindow
	r, e := window.Observe(f)
	if e != nil || enc.Encode(r) != nil {
		return fail()
	}
	return 0
}

func watchAlerts(ctx context.Context, path string, rounds int, every time.Duration, enc *json.Encoder) error {
	var window analysis.AlertWindow
	var prev time.Time
	bad := errors.New("invalid local frame")
	for i := 0; i < rounds; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(every):
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 {
			return bad
		}
		file, e := os.Open(path)
		if e != nil {
			return bad
		}
		info, e := file.Stat()
		if e != nil || !os.SameFile(st, info) {
			file.Close()
			return bad
		}
		b, e := io.ReadAll(io.LimitReader(file, 2097153))
		file.Close()
		if e != nil || len(b) > 2<<20 {
			return bad
		}
		frame, e := analysis.DecodeAlertFrame(b)
		if e != nil {
			return bad
		}
		if frame.At.Equal(prev) {
			continue
		}
		r, e := window.Observe(frame)
		if e != nil || ctx.Err() != nil || enc.Encode(r) != nil {
			return bad
		}
		prev = frame.At
	}
	return nil
}
