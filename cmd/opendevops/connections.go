package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const connectionMenu = `
OpenDevOps setup | Optional connections
  Models       offline, local, openai
  Workspace    github (draft PR token), docker (engine context)
  Cluster      kubernetes (kubectl, Helm, Argo CD and Flux)
  Telemetry    prometheus, loki, grafana (origin and optional bearer token)
  Cloud VMs    aws, gcp, azure, yandex, selectel, vk
  Linux        ssh (host, user, trusted hosts and identity files)
  Other        status, help
Enter names only in visible fields. Use hidden prompts for tokens.
Enter keeps a field; - clears an optional field. Each connection saves separately.`

var errSetupCancelled = errors.New("setup cancelled")
var credentialText = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:sk-|AKIA|ASIA[a-z0-9]|gh[pousr]_|github_pat_|glpat-|hf_|AIza|glsa_|xox[baprs]-|ya29\.|y0_|t1\.|aqvn|vk1\.|eyJ[a-z0-9_-]+\.|bearer |-----BEGIN |password=|token=)`)

func affirmative(s string) bool { return strings.EqualFold(s, "y") || strings.EqualFold(s, "yes") }

func (w wizard) configure(ctx context.Context, cfg config.Settings, path string) error {
	fmt.Fprintln(w.out, connectionMenu)
	for {
		line, err := w.prompt("Connection names, comma-separated (Enter to finish): ")
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if line == "" || line == "done" {
			cfg.SetupComplete = true
			if err := cfg.Save(path); err != nil {
				return err
			}
			fmt.Fprintln(w.out, "Setup complete. Bare interactive chat uses saved targets. For other invocations add --saved to chat, plan, team or incident.")
			return nil
		}
		for item := range strings.SplitSeq(strings.ToLower(line), ",") {
			name := strings.TrimSpace(item)
			switch name {
			case "help":
				fmt.Fprintln(w.out, connectionMenu)
				continue
			case "status":
				connectionStatus(w.out, cfg)
				continue
			}
			next := cfg
			err := w.connection(ctx, name, &next)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, errSetupCancelled) {
				return err
			}
			if err != nil {
				fmt.Fprintln(w.out, "Not saved:", err)
				// Don't reinterpret a queued answer as a different credential.
				break
			}
			if err := next.Save(path); err != nil {
				return fmt.Errorf("cannot save connection preferences; check any newly stored keyring entry: %w", err)
			}
			if old := cfg.Connections.Endpoint(name); old != nil && strings.TrimSuffix(old.Origin, "/") != next.Connections.Endpoint(name).Origin {
				if err := old.Remove(name); err != nil {
					return fmt.Errorf("new origin saved, old keyring entry could not be removed: %w", err)
				}
			}
			cfg = next
			fmt.Fprintln(w.out, "Saved:", name)
			if err := w.authorize(ctx, name, cfg); err != nil {
				if errors.Is(err, errSetupCancelled) || ctx.Err() != nil {
					return err
				}
				fmt.Fprintln(w.out, "Access not verified:", printable(err.Error()), "Retry with setup --connections.")
			}
		}
	}
}

func (w wizard) connection(ctx context.Context, name string, cfg *config.Settings) error {
	c := &cfg.Connections
	switch name {
	case "offline":
		cfg.Provider = "offline"
	case "openai":
		return w.openAI(ctx, cfg)
	case "local":
		cfg.Provider = "local"
		cfg.LocalURL = cmp.Or(cfg.LocalURL, config.DefaultLocalURL)
		if err := w.fields(entry{"Local OpenAI-compatible API root", &cfg.LocalURL}, entry{"Local model ID (see opendevops models)", &cfg.LocalModel}); err != nil {
			return err
		}
	case "github", "prometheus", "loki", "grafana":
		return w.endpoint(ctx, name, c.Endpoint(name))
	case "docker":
		if err := w.fields(entry{"Docker context (see docker context ls)", &c.Docker}); err != nil {
			return err
		}
		return source.ValidateDockerContext(c.Docker)
	case "kubernetes":
		fmt.Fprintln(w.out, "Use an existing kubeconfig. KUBECONFIG takes precedence; a saved file applies to all kubectl and Helm calls.")
		c.Namespace = cmp.Or(c.Namespace, "default")
		if err := w.fields(entry{"Absolute kubeconfig path (optional)", &c.Kubeconfig}, entry{"Kubernetes context", &c.Context}, entry{"Namespace", &c.Namespace}); err != nil {
			return err
		}
		if c.Kubeconfig != "" {
			if strings.ContainsRune(c.Kubeconfig, os.PathListSeparator) {
				return errors.New("use a single kubeconfig file")
			}
			if err := regularFile(c.Kubeconfig); err != nil {
				return err
			}
		}
		return source.ValidateScaleTarget(source.ScaleTarget{Context: c.Context, Namespace: c.Namespace, Name: "validation"})
	case "ssh":
		s := &c.SSH
		port := strconv.Itoa(cmp.Or(s.Port, 22))
		if err := w.fields(entry{"SSH host", &s.Host}, entry{"Non-root SSH user", &s.User}, entry{"Port", &port}, entry{"Absolute path to trusted known_hosts", &s.KnownHosts}, entry{"Absolute path to identity file (never paste a key)", &s.Identity}, entry{"Systemd unit NAME.service (optional)", &s.Service}); err != nil {
			return err
		}
		s.Port, _ = strconv.Atoi(port)
		if err := source.SSHScope(*s).Validate("disk"); err != nil {
			return err
		}
		if s.Service != "" {
			if err := source.ValidateService(s.Service); err != nil {
				return err
			}
		}
		if err := regularFile(s.Identity); err != nil {
			return err
		}
		return regularFile(s.KnownHosts)
	case "aws", "gcp", "azure", "yandex", "selectel", "vk":
		return w.cloud(name, cfg)
	default:
		return errors.New("choose one of the listed connection names or type help")
	}
	return cfg.Validate()
}

type entry struct {
	label string
	dst   *string
}

func (w wizard) fields(fields ...entry) error {
	for _, f := range fields {
		value, err := w.field(f.label, *f.dst)
		if err != nil {
			return err
		}
		*f.dst = value
	}
	return nil
}

func regularFile(path string) error {
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") {
		return errors.New("provide an absolute local file path")
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return errors.New("file missing or not a regular file")
	}
	return nil
}

func (w wizard) endpoint(ctx context.Context, name string, e *config.Endpoint) error {
	origin := "https://api.github.com"
	if name != "github" {
		value, err := w.field(name+" origin (e.g. https://monitor.example.org)", e.Origin)
		if err != nil {
			return err
		}
		if err := source.ValidateEndpoint(value); err != nil {
			return err
		}
		origin = strings.TrimSuffix(value, "/")
	}
	if origin != strings.TrimSuffix(e.Origin, "/") {
		*e = config.Endpoint{Origin: origin}
	}
	e.Origin = origin
	env := config.TokenEnv(name)
	if os.Getenv(env) != "" {
		fmt.Fprintln(w.out, env, "takes precedence. Unset it to store a replacement.")
		return nil
	}
	if _, err := fmt.Fprintf(w.out, "%s bearer token for %s (hidden, OS credential store; Enter to skip/keep): ", name, origin); err != nil {
		return errSetupCancelled
	}
	secret, err := w.secret()
	defer clear(secret)
	fmt.Fprintln(w.out)
	if err != nil {
		return errSetupCancelled
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(secret) == 0 {
		return nil
	}
	return e.Store(name, string(secret))
}

func cloudScope(c *config.Connections, name string) (*config.Scope, string, string) {
	switch name {
	case "aws":
		return &c.AWS, "AWS profile name", "AWS region"
	case "gcp":
		return &c.GCP, "Google Cloud project ID", "Google Cloud zone"
	case "azure":
		return &c.Azure, "Azure subscription UUID", "Azure resource group"
	case "yandex":
		return &c.Yandex, "Yandex Cloud profile", "Yandex folder ID"
	case "selectel":
		return &c.Selectel, "Selectel clouds.yaml profile", "Selectel region"
	case "vk":
		return &c.VK, "VK Cloud clouds.yaml profile", "VK Cloud region"
	}
	return nil, "", ""
}

func (w wizard) cloud(name string, cfg *config.Settings) error {
	c := &cfg.Connections
	scope, account, location := cloudScope(c, name)
	if name == "selectel" || name == "vk" {
		fmt.Fprintln(w.out, "Use a named OpenStack project in your user clouds.yaml with credentials in secure.yaml. Do not enter a password here.")
	}
	if name == "aws" || name == "gcp" {
		scope.Account = cmp.Or(scope.Account, map[string]string{"aws": cfg.AWSProfile, "gcp": cfg.GCPProject}[name])
		location += " (optional for cluster authentication only)"
	}
	if err := w.fields(entry{account, &scope.Account}, entry{location, &scope.Location}); err != nil {
		return err
	}
	if scope.Account == "" {
		return errors.New("provide a profile, project or subscription")
	}
	if name == "aws" {
		cfg.AWSProfile = scope.Account
	}
	if name == "gcp" {
		cfg.GCPProject = scope.Account
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if (name == "aws" || name == "gcp") && scope.Location == "" {
		*scope = config.Scope{}
		return nil
	}
	if c.Selectel.Account != "" && c.Selectel.Account == c.VK.Account {
		return errors.New("use different OpenStack profiles for Selectel and VK Cloud")
	}
	return source.CloudScope(*scope).Validate(name)
}

// Save the reviewed settings before handing login to an external CLI. A
// failed sign-in is recoverable and does not erase the selected scope.
func (w wizard) authorize(ctx context.Context, name string, cfg config.Settings) error {
	var scope source.CloudScope
	var description string
	c := cfg.Connections
	switch name {
	case "openai", "local":
		description = "Check " + name + " model metadata now (no generation)?"
	case "offline":
		return nil
	case "github":
		if !c.GitHub.Stored && os.Getenv("GH_TOKEN") == "" {
			return nil
		}
		description = "Check token at https://api.github.com (viewer ID only, no repository access)?"
	case "prometheus", "grafana", "loki":
		scope = source.CloudScope{Account: c.Endpoint(name).Origin, Location: cmp.Or(c.Namespace, "default")}
		description = fmt.Sprintf("Check %s at %s (read last minute, namespace %s, limit 1)?", name, scope.Account, scope.Location)
	case "kubernetes":
		scope = source.CloudScope{Account: c.Context, Location: c.Namespace}
	case "docker":
		scope.Account = c.Docker
	case "ssh":
		description = fmt.Sprintf("Check SSH access by reading root disk usage on %s@%s port %d?", c.SSH.User, c.SSH.Host, c.SSH.Port)
	case "gcp":
		description = "Run gcloud auth login for " + cfg.GCPProject + "?"
	case "aws":
		answer, err := w.prompt("AWS " + cfg.AWSProfile + ": configure SSO profile (configure), sign in (login), or Enter to skip: ")
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch answer {
		case "configure":
			return w.login(ctx, "aws", cfg)
		case "login":
			return w.access(ctx, "aws", source.CloudScope{Account: cfg.AWSProfile, Location: c.AWS.Location})
		default:
			return nil
		}
	default:
		s, _, _ := cloudScope(&c, name)
		if s == nil {
			return nil
		}
		scope = source.CloudScope(*s)
	}
	if description == "" {
		description = fmt.Sprintf("%s (%s %s)?", source.AccessDescription(name), scope.Account, scope.Location)
	}
	reply, err := w.prompt(description + " [y/N]: ")
	if err != nil || !affirmative(reply) {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch name {
	case "local", "openai":
		provider, err := cfg.ChatModel(name)
		if err != nil {
			return err
		}
		return checkProvider(ctx, provider, w.out)
	case "gcp":
		err = w.login(ctx, "gcloud", cfg)
	case "github":
		err = source.FixGitHub{}.CheckAccess(ctx)
	case "prometheus", "grafana", "loki":
		end := time.Now().UTC().Truncate(time.Second)
		start := end.Add(-time.Minute)
		var data string
		data, err = source.Telemetry(ctx, name, scope.Account, scope.Location, start, end, 1)
		if err == nil {
			_, err = analysis.ParseTelemetry(name, data, scope.Location, start, end, 1)
			if err != nil {
				return errors.New("unexpected telemetry response; check endpoint and API format")
			}
		}
	case "ssh":
		_, err = source.SSH(ctx, "disk", source.SSHScope(c.SSH))
	default:
		err = w.access(ctx, name, scope)
	}
	if err == nil {
		fmt.Fprintln(w.out, "Completed:", name)
	}
	return err
}

var clouds = []string{"aws", "gcp", "azure", "yandex", "selectel", "vk"}

func connectionStatus(out io.Writer, cfg config.Settings) {
	c := cfg.Connections
	fmt.Fprintln(out, "Connections (saved settings, not verified):")
	if cfg.OpenAIModel != "" {
		fmt.Fprintln(out, "  OpenAI model:", cfg.OpenAIModel)
	}
	if cfg.LocalModel != "" {
		fmt.Fprintln(out, "  Local:", cfg.LocalURL, cfg.LocalModel)
	}
	if c.Context != "" {
		fmt.Fprintf(out, "  Kubernetes / Helm: %q, namespace %q, kubeconfig %q\n", c.Context, c.Namespace, cmp.Or(os.Getenv("KUBECONFIG"), c.Kubeconfig, "client default"))
	}
	if c.Docker != "" {
		fmt.Fprintf(out, "  Docker context: %q\n", c.Docker)
	}
	if c.SSH.Host != "" {
		fmt.Fprintf(out, "  SSH: %q@%q port %d, service %q\n", c.SSH.User, c.SSH.Host, c.SSH.Port, c.SSH.Service)
	}
	for _, name := range clouds {
		scope, _, _ := cloudScope(&c, name)
		if scope.Account != "" {
			fmt.Fprintf(out, "  %s: %q / %q\n", name, scope.Account, scope.Location)
		}
	}
	for _, name := range []string{"github", "prometheus", "loki", "grafana"} {
		e := c.Endpoint(name)
		auth := "no saved token"
		if env := config.TokenEnv(name); os.Getenv(env) != "" {
			auth = env
		} else if e.Stored {
			auth = "OS credential store"
		}
		if e.Origin != "" || auth != "no saved token" {
			fmt.Fprintf(out, "  %s: %q (%s)\n", name, e.Origin, auth)
		}
	}
}

func forgetConnection(cfg config.Settings, path, name string, out io.Writer) error {
	c := &cfg.Connections
	switch {
	case c.Endpoint(name) != nil:
		e := c.Endpoint(name)
		if err := e.Remove(name); err != nil {
			return err
		}
		*e = config.Endpoint{}
	case slices.Contains(clouds, name):
		s, _, _ := cloudScope(c, name)
		*s = config.Scope{}
		if name == "aws" {
			cfg.AWSProfile = ""
		}
		if name == "gcp" {
			cfg.GCPProject = ""
		}
	case name == "docker":
		c.Docker = ""
	case name == "kubernetes":
		c.Context, c.Namespace, c.Kubeconfig = "", "", ""
	case name == "ssh":
		c.SSH = config.SSH{}
	case name == "openai":
		if err := cfg.RemoveKey(); err != nil {
			return err
		}
		cfg.OpenAIModel = ""
	case name == "local":
		cfg.LocalURL, cfg.LocalModel = "", ""
	default:
		return errors.New("choose a connection name from setup --connections")
	}
	if cfg.Provider == name {
		cfg.Provider = "offline"
	}
	if err := cfg.Save(path); err != nil {
		return err
	}
	fmt.Fprintln(out, "Removed saved settings for", name+". Environment variables and external CLI logins are unchanged.")
	return nil
}

func validateVisibleField(value string) error {
	if strings.IndexFunc(value, unicode.IsControl) >= 0 || credentialText.MatchString(value) {
		return errors.New("expected a non-secret setting without control characters")
	}
	return nil
}
