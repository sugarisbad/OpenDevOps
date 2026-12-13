package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

type taskReport struct {
	Command string `json:"command"`
	planner.Result
	Advice *advisor.Advice `json:"advice,omitempty"`
}

func targetFlags(fs *flag.FlagSet, opts *planner.Options) {
	fs.StringVar(&opts.DockerContext, "docker-context", "", "named Docker client context")
	fs.StringVar(&opts.Namespace, "namespace", "default", "Kubernetes, Helm and telemetry namespace")
	fs.StringVar(&opts.Context, "context", "", "explicit kubeconfig context for live cluster checks")
	fs.StringVar(&opts.Snapshots, "snapshots", "", "directory of Kubernetes, Helm, GitOps or telemetry JSON snapshots")
	fs.StringVar(&opts.CloudSnapshots, "cloud-snapshots", "", "directory of per-provider VM inventory JSON files")
	fs.StringVar(&opts.LinuxSnapshots, "linux-snapshots", "", "directory of service, disk and pressure text snapshots")
	fs.StringVar(&opts.SSH.Host, "ssh-host", "", "explicit Linux hostname or IP address")
	fs.StringVar(&opts.SSH.User, "ssh-user", "", "non-root SSH account")
	fs.IntVar(&opts.SSH.Port, "ssh-port", 22, "SSH port")
	fs.StringVar(&opts.SSH.KnownHosts, "known-hosts", "", "trusted OpenSSH known_hosts file")
	fs.StringVar(&opts.SSH.Identity, "identity", "", "OpenSSH client identity file")
	fs.StringVar(&opts.SSH.Service, "service", "", "specific systemd NAME.service to check")
	fs.StringVar(&opts.AWS.Account, "aws-profile", "", "AWS CLI profile for EC2 status checks")
	fs.StringVar(&opts.AWS.Location, "aws-region", "", "AWS region")
	fs.StringVar(&opts.GCP.Account, "gcp-project", "", "Google Cloud project ID")
	fs.StringVar(&opts.GCP.Location, "gcp-zone", "", "Google Compute Engine zone")
	fs.StringVar(&opts.Azure.Account, "azure-subscription", "", "Azure subscription UUID")
	fs.StringVar(&opts.Azure.Location, "azure-group", "", "Azure resource group")
	fs.StringVar(&opts.Yandex.Account, "yandex-profile", "", "Yandex Cloud CLI profile")
	fs.StringVar(&opts.Yandex.Location, "yandex-folder", "", "Yandex Cloud folder ID")
	fs.StringVar(&opts.Selectel.Account, "selectel-cloud", "", "Selectel OpenStack project profile")
	fs.StringVar(&opts.Selectel.Location, "selectel-region", "", "Selectel OpenStack region")
	fs.StringVar(&opts.VK.Account, "vk-cloud", "", "VK Cloud OpenStack project profile")
	fs.StringVar(&opts.VK.Location, "vk-region", "", "VK Cloud OpenStack region")
	fs.StringVar(&opts.PrometheusURL, "prometheus", "", "Prometheus origin for up samples")
	fs.StringVar(&opts.LokiURL, "loki", "", "Loki origin for error-pattern logs")
	fs.StringVar(&opts.GrafanaURL, "grafana", "", "Grafana origin for namespace annotations")
	fs.DurationVar(&opts.Window, "window", 15*time.Minute, "telemetry window in whole minutes (1m to 60m)")
	fs.StringVar(&opts.Until, "until", "", "RFC3339 telemetry window end (required for telemetry snapshots)")
	fs.IntVar(&opts.Limit, "limit", 50, "maximum series, log lines or annotations per source (1 to 100)")
	fs.StringVar(&opts.TerraformFile, "terraform", "", "Terraform show JSON file")
	fs.StringVar(&opts.OpenTofuFile, "opentofu", "", "OpenTofu show JSON file (compare if Terraform is also selected)")
	fs.StringVar(&opts.AnsibleFile, "ansible", "", "Ansible check-mode JSON file")
	fs.StringVar(&opts.Name, "name", "", "selected GitOps workload")
}

func runPlan(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "write a JSON report")
	var opts planner.Options
	var execute bool
	var question string
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: opendevops plan [flags] "Why did my deployment fail?"`)
		fs.PrintDefaults()
	}
	fs.BoolVar(&execute, "run", false, "preview and prompt for confirmation before collecting")
	targetFlags(fs, &opts)
	saved := savedFlag(fs, false)
	fs.StringVar(&question, "ask", "", "send this question and completed finding counts to the selected model")
	gate := fs.Bool("fail-on-finding", false, "exit 1 for any finding")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	r := newTaskReport("plan")
	var runErr error
	if fs.NArg() != 1 {
		return fail(errors.New(`put flags first and quote one request, e.g. plan --namespace staging "Check the rollout"`))
	}
	if err := savedTargets(fs, &opts, *saved); err != nil {
		return fail(err)
	}
	p, err := planner.Build(fs.Arg(0), opts)
	if err != nil {
		return fail(err)
	}
	r.Steps = p.Steps
	if (question != "" || *gate) && !execute {
		return fail(errors.New("--ask and --fail-on-finding require --run"))
	}
	if execute {
		if err := p.ValidateRun(); err != nil {
			return fail(err)
		}
		printSteps(stderr, p.Steps)
		if question != "" {
			fmt.Fprintln(stderr, "After successful checks, send the --ask question and finding counts to the selected model.")
		}
		fmt.Fprint(stderr, "Run these checks? Type yes to continue: ")
		approved := confirmed(ctx, in)
		fmt.Fprintln(stderr)
		if !approved {
			return fail(errors.New("cancelled before collection"))
		}
		r.Result, runErr = p.Run(ctx)
		if runErr == nil && question != "" {
			r.Advice, runErr = ask(ctx, question, r.Findings)
		}
	}
	if *asJSON {
		if err := json.NewEncoder(out).Encode(r); err != nil {
			return fail(err)
		}
	} else {
		printSteps(out, r.Steps)
		if !execute {
			fmt.Fprintln(out, "Preview only. Add --run before the request to confirm and collect.")
			return 0
		}
		r.printResults(out)
	}
	if runErr != nil {
		return fail(runErr)
	}
	if *gate && len(r.Findings) > 0 {
		return 1
	}
	return 0
}

func (r taskReport) printResults(out io.Writer) {
	printInfrastructure(out, r.Infrastructure)
	for _, s := range r.Linux {
		switch s.Kind {
		case "service":
			fmt.Fprintf(out, "systemd | load: %s | active: %s\n", s.LoadState, s.ActiveState)
		case "disk":
			fmt.Fprintf(out, "disk | / used: %d%%\n", *s.UsedPercent)
		case "pressure":
			fmt.Fprintf(out, "pressure | PSI some avg60 | CPU: %.2f%% | memory: %.2f%% | I/O: %.2f%%\n", *s.CPU, *s.Memory, *s.IO)
		}
	}
	for _, s := range r.Inventory {
		fmt.Fprintf(out, "%s | VMs: %d | running: %d | stopped: %d | transitional: %d | failed: %d | unknown: %d",
			s.Provider, s.Total, s.Running, s.Stopped, s.Transitional, s.Failed, s.Unknown)
		if s.Total == 0 {
			fmt.Fprint(out, " | no instances returned")
		}
		fmt.Fprintln(out)
	}
	for _, s := range r.Telemetry {
		unit := map[string]string{"prometheus": "series", "loki": "error-pattern lines", "grafana": "annotations"}[s.Kind]
		fmt.Fprintf(out, "%s | %s: %d | pods with signals: %d", s.Kind, unit, s.Count, s.AffectedPods)
		if s.Count == 0 {
			fmt.Fprint(out, " | no matching data")
		}
		if s.AtLimit {
			fmt.Fprint(out, " | result limit reached; narrow the window")
		}
		fmt.Fprintln(out)
	}
	for _, row := range r.Evidence {
		fmt.Fprintf(out, "\nPod %s\n", printable(row.Pod))
		for _, detail := range row.Containers {
			fmt.Fprintln(out, "  "+printable(detail))
		}
		if len(row.Warnings) > 0 {
			fmt.Fprintln(out, "  Warnings:", printable(strings.Join(row.Warnings, ", ")))
		}
		if row.Release != "" {
			fmt.Fprintf(out, "  Helm: %s revision %s (%s)\n", printable(row.Release), row.Revision, printable(row.Status))
		}
		if row.DownTargets > 0 {
			fmt.Fprintln(out, "  Prometheus targets down:", row.DownTargets)
		}
		if row.ErrorLines > 0 {
			fmt.Fprintln(out, "  Loki error-pattern lines:", row.ErrorLines)
		}
		if row.Annotations > 0 {
			fmt.Fprintln(out, "  Grafana annotations:", row.Annotations)
		}
	}
	if len(r.Findings) > 0 || r.Advice != nil || (r.Terraform == nil && r.OpenTofu == nil && r.Ansible == nil && len(r.GitOps) == 0) {
		report{Command: r.Command, Findings: r.Findings, Advice: r.Advice}.print(out)
	}
}

func printSteps(w io.Writer, steps []planner.Step) {
	fmt.Fprintln(w, "OpenDevOps | read-only plan")
	for i, s := range steps {
		fmt.Fprintf(w, "  %d. [%s] %s: %s\n", i+1, s.Status, s.Kind, s.Target)
		if s.Error != "" {
			fmt.Fprintln(w, "     "+printable(s.Error))
		}
	}
}

func confirmed(ctx context.Context, in io.Reader) bool {
	return strings.TrimSpace(confirmationLine(ctx, in, 64)) == "yes" && ctx.Err() == nil
}

// Nested dialogs share chat's bounded reader. Never discard the next prompt's
// input by adding a second buffering layer, even on a piped conversation.
func confirmationLine(ctx context.Context, in io.Reader, limit int64) string {
	if input, ok := in.(chatInput); ok {
		line, err := input.chat.rawLine(ctx)
		if err != nil || int64(len(line)) > limit {
			return ""
		}
		return line
	}
	answer := make(chan string, 1)
	go func() {
		line, err := bufio.NewReader(io.LimitReader(in, limit)).ReadString('\n')
		if err != nil {
			line = ""
		}
		answer <- line
	}()
	select {
	case <-ctx.Done():
		return ""
	case line := <-answer:
		return line
	}
}
