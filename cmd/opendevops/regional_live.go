package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type releaseOptions struct {
	projectRoot, projectEnv, projectEvent string
	snapshot, live                        string
	pause, resume                         string
	prior                                 *releaseCheckpoint
	calls, outputTokens                   int
	spend, perCall                        int64
	recheck                               bool
}

func (o *releaseOptions) flags(fs *flag.FlagSet) {
	fs.StringVar(&o.projectRoot, "regional-project", "", "Git root for local historical comparison")
	fs.StringVar(&o.projectEnv, "regional-env", "", "project environment for historical comparison")
	fs.StringVar(&o.projectEvent, "regional-event", "", "explicit event ID to compare locally")
	fs.StringVar(&o.pause, "regional-pause", "", "pause after collection and create a new private checkpoint")
	fs.StringVar(&o.resume, "regional-resume", "", "revalidate a paused task with fresh evidence and approvals")
	fs.IntVar(&o.calls, "regional-calls", 4, "maximum model requests (1-4)")
	fs.IntVar(&o.outputTokens, "regional-output-tokens", 3600, "generated-token budget, reserved in units of 900")
	fs.Int64Var(&o.spend, "regional-max-micros", -1, "optional model budget in micro-USD, zero prohibits model calls")
	fs.Int64Var(&o.perCall, "regional-call-micros", 0, "operator upper bound per model call, in micro-USD")
	fs.StringVar(&o.snapshot, "regional-snapshot", "", "investigate one local release snapshot")
	fs.StringVar(&o.live, "regional-live", "", "explicit live scope JSON file, read-only and confirmed per service")
	fs.BoolVar(&o.recheck, "regional-recheck", false, "ask for one more confirmed live observation")
}
func (o releaseOptions) valid(fs *flag.FlagSet) bool {
	if o.projectRoot+o.projectEnv+o.projectEvent != "" && (o.projectRoot == "" || o.projectEnv == "" || o.projectEvent == "") {
		return false
	}
	count := 0
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "regional-live" || f.Name == "regional-snapshot" {
			count++
		}
	})
	if o.calls < 1 || o.calls > 4 || o.outputTokens < 0 || o.outputTokens > 3600 || o.spend < -1 || o.perCall < 0 || o.spend > 0 && o.perCall == 0 || o.spend < 0 && o.perCall != 0 {
		return false
	}
	if o.pause != "" && o.resume != "" || o.pause == "-" || o.resume == "-" {
		return false
	}
	return count == 1 && (o.snapshot != "") != (o.live != "") && o.live != "-" && o.snapshot != "-" && (!o.recheck || o.live != "")
}

// Only flat strings in a scope file. Reject duplicate fields (including
// case variants), embedded evidence and unknown keys before any live read.
func readLiveScope(path string) (source.RegionalScope, error) {
	var s source.RegionalScope
	invalid := errors.New("invalid live scope file")
	raw, e := source.ReadSnapshot(filepath.Dir(path), filepath.Base(path))
	if e != nil || len(raw) > 8192 {
		return s, invalid
	}
	d := json.NewDecoder(strings.NewReader(raw))
	if t, e := d.Token(); e != nil || t != json.Delim('{') {
		return s, invalid
	}
	fields := map[string]*string{"provider": &s.Provider, "cluster": &s.Cluster, "project": &s.Project, "sha": &s.SHA, "context": &s.Context, "namespace": &s.Namespace, "deployment": &s.Deployment, "container": &s.Container, "digest": &s.Digest}
	for d.More() {
		key, e := d.Token()
		k, ok := key.(string)
		k = strings.ToLower(k)
		dst := fields[k]
		if !ok || e != nil || dst == nil || d.Decode(dst) != nil || *dst == "" {
			return s, invalid
		}
		delete(fields, k)
	}
	if _, e = d.Token(); e != nil {
		return s, invalid
	}
	if _, e = d.Token(); e != io.EOF || !s.Valid() {
		return s, invalid
	}
	return s, nil
}

type releaseReader func(context.Context, source.RegionalScope, func(string) bool) (analysis.RegionalEvidence, error)

func (c *chat) releaseLive(ctx context.Context, o releaseOptions, read releaseReader) (source.RegionalScope, analysis.RegionalEvidence, error) {
	s, e := readLiveScope(o.live)
	var r analysis.RegionalEvidence
	if e != nil {
		return s, r, e
	}
	if o.prior != nil && !o.prior.validFor(scopeHash(s, true), time.Now()) {
		return s, r, errors.New("checkpoint expired or scope changed")
	}
	confirm := func(name string) bool {
		var target string
		switch name {
		case "cloud":
			target = fmt.Sprintf("%s cluster %s and groups", s.Provider, s.Cluster)
		case "kubectl":
			target = fmt.Sprintf("kubectl context %s namespace %s deployment %s container %s", s.Context, s.Namespace, s.Deployment, s.Container)
		case "gitflic":
			target = fmt.Sprintf("GitFlic project %s commit %s", s.Project, s.SHA)
		default:
			return false
		}
		v, err := c.read(ctx, "Read "+target+"? Type yes: ")
		return err == nil && v == "yes" && ctx.Err() == nil
	}
	r, e = read(ctx, s, confirm)
	if e != nil || ctx.Err() != nil {
		return s, r, errors.New("live read cancelled or blocked")
	}
	if !o.recheck {
		return s, r, nil
	}
	before := regionalChecks(s, r)
	fmt.Fprintln(c.out, "First observation")
	for _, v := range before {
		fmt.Fprintf(c.out, "%s: %s\n", v.Source, v.State)
		switch v.State {
		case "scope_mismatch", "invalid_response", "unauthorized", "forbidden", "rate_limited", "configuration":
			return s, r, errors.New("resolve identity, response or access before retry")
		}
	}
	if s.Context != "" && (r.Deployment.Metadata.UID == "" || r.Server == "") {
		return s, r, errors.New("cannot verify workload identity")
	}
	fresh, e := readLiveScope(o.live)
	if e != nil || fresh != s {
		return s, r, errors.New("scope changed before recheck")
	}
	fmt.Fprintln(c.prompts, "Recheck 1/1 | previous approvals expired")
	next, e := read(ctx, s, confirm)
	if e != nil || ctx.Err() != nil {
		return s, r, errors.New("recheck cancelled or blocked")
	}
	if r.Server != next.Server || r.Deployment.Metadata.UID != next.Deployment.Metadata.UID || !strings.EqualFold(r.Cluster.ID, next.Cluster.ID) {
		return s, r, errors.New("identity changed or unavailable during recheck")
	}
	if slices.Equal(before, regionalChecks(s, next)) {
		fmt.Fprintln(c.out, "Recheck unchanged | stop")
	} else {
		fmt.Fprintln(c.out, "Observations changed | service recovery unconfirmed")
	}
	return s, next, nil
}
