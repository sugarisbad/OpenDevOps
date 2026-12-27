package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"
	"unicode"

	"github.com/sugarisbad/OpenDevOps/v3/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v3/internal/source"
)

const version = "3.1.0"

const usage = `OpenDevOps — review changes and diagnose deployment failures

Usage:
  opendevops agent investigate --help
  opendevops                              Start chat in a terminal
  opendevops "Check the health of my containers"
  opendevops "Scale the deployment to three replicas"
  opendevops chat [--provider offline|local|openai] [--agent] [--save] [--resume ID] [flags] ["REQUEST"]
  opendevops sessions list | show ID | delete ID | prune
  opendevops models [--url http://127.0.0.1:11434/v1]
  opendevops setup [--status | --remove-key | --provider local --model ID [--url URL]]
  opendevops setup --tools | --tool NAME (--path ABSOLUTE_PATH | --reset)
  opendevops setup --install | --connections | --forget NAME
  opendevops plan --saved "Check Prometheus, Loki and Grafana"
  opendevops plan [--run] [--context NAME | --snapshots DIR] [--namespace NS] "REQUEST"
  opendevops team --allow CHECKS [--run] [--budget N] [flags] "REQUEST"
  opendevops incident --context NAME --namespace NS --deployment NAME --from N --to N --allow pods,events [--run] [--remediate] "Check Kubernetes"
  opendevops mcp --serve --allow CHECKS --snapshots DIR [--budget N]
  opendevops plan --prometheus URL --loki URL --grafana URL --namespace NS "Check Prometheus, Loki and Grafana"
  opendevops plan --cloud-snapshots DIR "Check AWS, Google Cloud, Azure, Yandex Cloud, Selectel and VK Cloud"
  opendevops plan --linux-snapshots DIR "Check Linux service, disk and pressure"
  opendevops plan --ssh-host HOST --ssh-user USER --identity FILE --known-hosts FILE --service NAME.service "Check Linux"
  opendevops change scale --context NAME --namespace NS --name DEPLOYMENT --from N --to N [--engine terraform|ansible] [--run]
  opendevops infra --cloud aws|gcp|azure|selectel|vk --account ID --region REGION_OR_GCP_ZONE
      --name NAME --mode managed|k3s --workers N --admin-cidr IPv4/32 --version VERSION
      --node-hourly-cents N [--control-hourly-cents N] --output ABS [--run] [--json]
  opendevops provision [--run] [--destroy] [--json] --mode managed|k3s (--saved | --profile NAME --folder ID)
      --name NAME --zone ru-central1-a --workers 2 [--ha] --admin-cidr IPv4/32 --version VERSION
      [--public-key PATH --identity PATH --known-hosts PATH]
  opendevops platform [--run] [--json] --kubeconfig ABS --context NAME --namespace NS
      --name NAME --image registry/path@sha256:HEX --port 8080 --replicas 1 [flags]
  opendevops delivery --repo DIR --output ABS --base main --remote https://github.com/org/repo.git
      --name NAME --namespace NS --image registry/path@sha256:HEX --port N --replicas N
      --ci github|gitlab --format manifests|helm --gitops argocd|flux [--run] [--json]
  opendevops rollout --kubeconfig ABS --context NAME --namespace NS --name NAME
      --container NAME --from IMAGE_DIGEST --to IMAGE_DIGEST [--run] [--json]
  opendevops observe --kubeconfig ABS --context NAME --namespace NS --name NAME --admin-secret NAME
      [--slack-secret NAME] [--telegram-secret NAME --telegram-chat-id ID] [--run] [--json]
  opendevops ansible-check < recap.json
  opendevops alerts < frames.json | alerts --help
  opendevops tasks serve | runner
  opendevops image-check < image.json
  opendevops selectel-check (--project UUID --cluster UUID | --domain HOST --bucket NAME --url ROOT)
  opendevops yc-check --kind service-account|lockbox|postgresql|metric --folder ID --id ID
  opendevops vkcs-check < plan.json
  opendevops iac-check [--local-tool ABS --sha256 HEX --replicas N]
  opendevops runtime-check --kind compose|service|disk|pressure|memory|certificate [--run ...]
  opendevops chart-check < charts.json
  opendevops service-check < samples.json | service-check --run --kubeconfig ABS --context NAME --namespace NS --service NAME --pod NAME --container NAME [--previous]
  opendevops ops --kubeconfig ABS --context NAME [--node NAME] [--target-version 1.NN]
      [--node-hourly-cents N] [--run] [--json]
  opendevops fix --repo DIR --base BRANCH --file Dockerfile --line N --digest sha256:HEX [--publish OWNER/REPO]
  opendevops terraform --file PLAN.json [--compare TOFU.json]
  opendevops opentofu --file PLAN.json
  opendevops ansible --file CHECK.json
  opendevops gitops --kind argocd|flux|helmrelease --name NAME [--namespace NS] (--file JSON | --context NAME)
  opendevops check-api   Check model metadata without generating tokens
  opendevops review [--staged | --base REF | --file PATCH] [--github]
  opendevops project remember|history|forget|prune --root DIR --env NAME
  opendevops project scan --root DIR [--graph [--names]] [--save NEW_FILE]
  opendevops ru capabilities | inspect | gitverse
  opendevops ci --file JOBS.json [--json] [--fail-on-finding]
  opendevops checklist --version vX.Y.Z [--base REF | --file PATCH] [--json]
  opendevops diagnose --priority --file SNAPSHOT [--as-of RFC3339] [--json]
  opendevops diagnose (--file LOG | --source docker|kubernetes|helm) [--namespace NS]
  opendevops version

Report options:
  --file -          Read from standard input
  --ask "QUESTION"  Send the question and finding counts to the selected model (review, diagnose, ci, plan --run)
  --json            Write a machine-readable report
  --fail-on-finding Exit 1 if any rule matches (errors exit 2)

Plans and changes preview by default. Review defaults to tracked changes against HEAD.
Run a command with --help for details.`

type report struct {
	Priority *analysis.Priority `json:"priority,omitempty"`
	Command  string             `json:"command"`
	Findings []analysis.Finding `json:"findings"`
	Advice   *advisor.Advice    `json:"advice,omitempty"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	status := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}

func run(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "tasks" {
		return runTasks(ctx, args[1:], in, out, stderr)
	}
	explicit := len(args) > 0 && args[0] == "setup"
	if explicit || (automaticSetup(args) && interactive(in, out, stderr)) {
		var options []string
		if explicit {
			options = args[1:]
		}
		if err := setup(ctx, options, !explicit, in, out, stderr); err != nil {
			fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
			return 2
		}
		if explicit {
			return 0
		}
	}
	if len(args) == 0 {
		if os.Getenv("CI") == "" && interactive(in, out, stderr) {
			return runChat(ctx, nil, in, out, stderr)
		}
		fmt.Fprintln(out, usage)
		return 0
	}
	cmd := args[0]
	switch cmd {
	case "agent":
		return runInvestigation(ctx, args[1:], in, out, stderr)
	case "project":
		return projectScan(ctx, args[1:], in, out, stderr)
	case "ru":
		return runRegional(ctx, args[1:], in, out, stderr)
	case "version", "--version":
		fmt.Fprintln(out, "opendevops", version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprintln(out, usage)
		return 0
	case "chat":
		return runChat(ctx, args[1:], in, out, stderr)
	case "sessions":
		if err := sessions(args[1:], out); err != nil {
			fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
			return 2
		}
		return 0
	case "models":
		return listModels(ctx, args[1:], out, stderr)
	case "plan":
		return runPlan(ctx, args[1:], in, out, stderr)
	case "team":
		return runTeam(ctx, args[1:], in, out, stderr)
	case "incident":
		return runIncident(ctx, args[1:], in, out, stderr, source.Scaler{})
	case "mcp":
		return runMCP(ctx, args[1:], in, out, stderr)
	case "change":
		return runChange(ctx, args[1:], in, out, stderr)
	case "infra":
		return runInfra(ctx, args[1:], in, out, stderr)
	case "provision":
		return runProvision(ctx, args[1:], in, out, stderr)
	case "platform":
		return runPlatform(ctx, args[1:], in, out, stderr)
	case "delivery":
		return runDelivery(ctx, args[1:], in, out, stderr)
	case "rollout":
		return runRollout(ctx, args[1:], in, out, stderr)
	case "observe":
		return runObserve(ctx, args[1:], in, out, stderr)
	case "ansible-check":
		return runRecap(args[1:], in, out, stderr)
	case "selectel-check", "image-check", "yc-check", "vkcs-check":
		return runEvidenceCheck(ctx, cmd, args[1:], in, out, stderr)
	case "alerts":
		return runAlerts(ctx, args[1:], in, out, stderr)
	case "iac-check":
		return runIaCCheck(ctx, args[1:], in, out, stderr)
	case "runtime-check":
		return runRuntimeCheck(ctx, args[1:], in, out, stderr)
	case "chart-check":
		return runChartCheck(ctx, args[1:], in, out, stderr)
	case "service-check":
		return runServiceCheck(ctx, args[1:], in, out, stderr)
	case "ops":
		return runOps(ctx, args[1:], in, out, stderr)
	case "fix":
		return runFix(ctx, args[1:], in, out, stderr)
	case "checklist":
		return runChecklist(ctx, args[1:], in, out, stderr)
	case "ci":
		return runCI(ctx, args[1:], in, out, stderr)
	case "terraform", "opentofu", "ansible", "gitops":
		return runInfrastructure(ctx, cmd, args[1:], in, out, stderr)
	case "check-api":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "Usage: opendevops check-api")
			return 2
		}
		if err := checkModel(ctx, out); err != nil {
			fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
			return 2
		}
		return 0
	case "review", "diagnose":
	default:
		if len(args) == 1 && !strings.HasPrefix(cmd, "-") && len(strings.Fields(cmd)) > 1 {
			return runChat(ctx, args, in, out, stderr)
		}
		fmt.Fprintf(stderr, "Unknown command %q. Run opendevops --help.\n", cmd)
		return 2
	}

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("file", "", "read a patch or log from a file (- for stdin)")
	question := fs.String("ask", "", "ask the selected model about the local findings")
	asJSON := fs.Bool("json", false, "output JSON")
	gate := fs.Bool("fail-on-finding", false, "exit 1 for any finding")
	var staged, github, priority bool
	var asOf string
	var base, tool, ns string
	if cmd == "review" {
		fs.BoolVar(&github, "github", false, "emit line-level GitHub Actions warnings only")
		fs.BoolVar(&staged, "staged", false, "review staged changes only")
		fs.StringVar(&base, "base", "", "review committed changes from the merge base with this ref to HEAD")
	} else {
		fs.BoolVar(&priority, "priority", false, "select a scoped check from offline observations")
		fs.StringVar(&asOf, "as-of", "", "explicit RFC3339 replay time for --priority")
		fs.StringVar(&tool, "source", "", "inspect docker, kubernetes or helm")
		fs.StringVar(&ns, "namespace", "", "Kubernetes or Helm namespace (defaults to current)")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
		return 2
	}
	if fs.NArg() != 0 {
		return fail(fmt.Errorf("unexpected argument %q", fs.Arg(0)))
	}
	if github && (*asJSON || *question != "") {
		return fail(errors.New("--github cannot be combined with --json or --ask"))
	}

	if priority && (*path == "" || *question != "") || asOf != "" && !priority {
		return fail(errors.New("--priority requires offline --file without --ask, --as-of requires --priority"))
	}
	var data string
	var err error
	switch {
	case *path != "":
		if tool != "" || ns != "" || staged || base != "" {
			return fail(errors.New("--file cannot be combined with live or Git options"))
		}
		data, err = source.Read(*path, in)
	case cmd == "review":
		if staged && base != "" {
			return fail(errors.New("choose either --staged or --base"))
		}
		data, err = source.Diff(ctx, staged, base)
	default:
		data, err = source.Snapshot(ctx, tool, ns)
	}
	if err != nil {
		return fail(err)
	}
	r := report{Command: cmd}
	if cmd == "review" {
		r.Findings, err = analysis.Review(data)
		if err != nil {
			return fail(err)
		}
	} else {
		if priority {
			now := time.Now().UTC()
			if asOf != "" {
				now, err = time.Parse(time.RFC3339, asOf)
				if err != nil {
					return fail(errors.New("invalid replay time"))
				}
			}
			decision, findings, e := analysis.Prioritize([]byte(data), now)
			if e != nil {
				return fail(e)
			}
			r.Priority = &decision
			r.Findings = findings
		} else {
			r.Findings = analysis.Diagnose(data, tool != "")
		}
	}
	var adviceErr error
	if *question != "" {
		r.Advice, adviceErr = ask(ctx, *question, r.Findings)
	}
	if github {
		if err := writeAnnotations(out, r.Findings); err != nil {
			return fail(err)
		}
	} else if *asJSON {
		if err := json.NewEncoder(out).Encode(r); err != nil {
			return fail(err)
		}
	} else {
		r.print(out)
	}
	if adviceErr != nil {
		return fail(adviceErr)
	}
	if *gate && (len(r.Findings) != 0 || r.Priority != nil && r.Priority.State == "needs_evidence") {
		return 1
	}
	return 0
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

func (r report) print(out io.Writer) {
	if d := r.Priority; d != nil {
		fmt.Fprintf(out, "Priority %s %s (%s)\n", d.State, d.ID, d.Reason)
		if d.Request != "" {
			fmt.Fprintln(out, d.Request)
		}
		if d.State != "check" {
			return
		}
	}
	fmt.Fprintf(out, "OpenDevOps %s | %d findings\n", r.Command, len(r.Findings))
	for _, f := range r.Findings {
		location := ""
		if f.File != "" {
			location = fmt.Sprintf(" (%s:%d)", printable(f.File), f.Line)
		} else if f.Resource != "" {
			location = " (" + printable(f.Resource) + ")"
		} else if f.Line > 0 {
			location = fmt.Sprintf(" (line %d)", f.Line)
		}
		fmt.Fprintf(out, "\n[%s] %s%s\n  %s\n", f.ID, f.Issue, location, f.Action)
	}
	if len(r.Findings) == 0 {
		fmt.Fprintln(out, "No matching rules. This does not establish that the deployment is healthy.")
	}
	if a := r.Advice; a != nil {
		printAdvice(out, a)
	}
}

func printAdvice(out io.Writer, a *advisor.Advice) {
	fmt.Fprintf(out, "\n%s | %d input / %d output tokens\n%s\n", printable(a.Model), a.InputTokens, a.OutputTokens, printable(a.Text))
}
