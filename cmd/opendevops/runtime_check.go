package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func runRuntimeCheck(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("runtime-check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	kind := fs.String("kind", "", "compose, service, disk, pressure, memory or certificate")
	live := fs.Bool("run", false, "request one live read after confirmation")
	docker := fs.String("docker-context", "", "explicit trusted Docker context")
	ids := fs.String("ids", "", "comma-separated full container IDs in one project")
	var s source.SSHScope
	fs.StringVar(&s.Host, "host", "", "SSH target")
	fs.IntVar(&s.Port, "port", 22, "SSH port")
	fs.StringVar(&s.User, "user", "", "non-root user")
	fs.StringVar(&s.Identity, "identity", "", "SSH identity file")
	fs.StringVar(&s.KnownHosts, "known-hosts", "", "SSH known_hosts file")
	fs.StringVar(&s.Service, "target", "", "systemd .service name or certificate basename in /etc/ssl/certs")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *kind == "" {
		return 2
	}
	var raw string
	var report any
	var err error
	if !*live {
		if fs.NFlag() != 1 {
			return 2
		}
		data, e := io.ReadAll(io.LimitReader(in, 2097153))
		if e != nil || len(data) > 2097152 {
			return 2
		}
		raw = string(data)
	} else {
		targets := strings.Split(*ids, ",")
		if *kind == "compose" {
			if _, e := source.ComposeArgs(*docker, targets); e != nil || fs.NFlag() != 4 {
				return 2
			}
			fmt.Fprintf(stderr, "Inspect %d containers on context %q: %s\n", len(targets), *docker, *ids)
		} else {
			if *docker != "" || *ids != "" || s.Validate(*kind) != nil || (*kind != "service" && *kind != "certificate" && s.Service != "") {
				return 2
			}
			fmt.Fprintf(stderr, "Read %q %q via SSH %q@%q port %d\n", *kind, s.Service, s.User, s.Host, s.Port)
		}
		fmt.Fprint(stderr, "Type yes to read: ")
		answer, e := bufio.NewReader(io.LimitReader(in, 16)).ReadString('\n')
		if e != nil || strings.TrimSpace(answer) != "yes" {
			return 1
		}
		if *kind == "compose" {
			report, err = source.ReadCompose(ctx, *docker, targets)
		} else {
			raw, err = source.SSH(ctx, *kind, s)
		}
	}
	if err == nil && *kind != "compose" {
		report, err = source.HostEvidence(*kind, raw, time.Now())
	}
	if !*live && *kind == "compose" {
		report, err = source.ComposeEvidence(raw, nil)
	}
	if err != nil {
		fmt.Fprintln(stderr, "Runtime evidence unavailable or invalid. Check scope and tool support.")
		return 1
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return 1
	}
	return 0
}
