package main

import (
	"errors"
	"flag"
	"slices"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func savedFlag(fs *flag.FlagSet, enabled bool) *bool {
	return fs.Bool("saved", enabled, "attach live connections from setup --connections (incompatible with snapshots)")
}

func savedTargets(fs *flag.FlagSet, opts *planner.Options, enabled bool) error {
	if !enabled {
		return nil
	}
	if opts.Snapshots != "" || opts.CloudSnapshots != "" || opts.LinuxSnapshots != "" {
		return errors.New("choose --saved or snapshot replay")
	}
	cfg, err := settings()
	if err != nil {
		return err
	}
	c := cfg.Connections
	var given []string
	fs.Visit(func(f *flag.Flag) { given = append(given, f.Name) })
	has := func(name string) bool { return slices.Contains(given, name) }
	if !has("context") && !has("namespace") && c.Namespace != "" {
		opts.Namespace = c.Namespace
	}
	if !has("context") {
		opts.Context = c.Context
	}
	if !has("grafana") {
		opts.GrafanaURL = c.Grafana.Origin
	}
	if !has("prometheus") {
		opts.PrometheusURL = c.Prometheus.Origin
	}
	if !has("loki") {
		opts.LokiURL = c.Loki.Origin
	}
	if fs.Name() == "incident" {
		return nil
	}
	if !has("docker-context") {
		opts.DockerContext = c.Docker
	}
	// Explicit targets replace a whole credential/scope group. Never pair a
	// new host with saved key files or a different provider's project.
	if !has("ssh-host") && !has("ssh-user") && !has("ssh-port") && !has("identity") && !has("known-hosts") && c.SSH.Host != "" {
		s := c.SSH
		if has("service") {
			s.Service = opts.SSH.Service
		}
		opts.SSH = source.SSHScope(s)
	}
	for _, entry := range []struct {
		name string
		dst  *source.CloudScope
		src  config.Scope
	}{
		{"aws", &opts.AWS, c.AWS}, {"gcp", &opts.GCP, c.GCP}, {"azure", &opts.Azure, c.Azure},
		{"yandex", &opts.Yandex, c.Yandex}, {"selectel", &opts.Selectel, c.Selectel}, {"vk", &opts.VK, c.VK},
	} {
		if !slices.ContainsFunc(given, func(f string) bool { return strings.HasPrefix(f, entry.name+"-") }) {
			*entry.dst = source.CloudScope(entry.src)
		}
	}
	return nil
}
