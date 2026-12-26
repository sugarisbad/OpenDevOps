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

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"github.com/sugarisbad/OpenDevOps/v2/internal/taskapi"
)

const gitVerseWorkflow = `name: OpenDevOps
on: [push]
jobs:
  review:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 2
          persist-credentials: false
      - name: Review HEAD against its first parent
        run: |
` + reviewScript

const craftWorkflow = `on:
  push:
    - workflows: [review]
workflows:
  review:
    tasks:
      - name: check
        checkout:
          enabled: true
          fetch_depth: 2
        cubes:
          - name: review
            script:
              - |
`

const reviewScript = `          set -eu
          command -v opendevops
          patch=$(mktemp)
          trap 'rm -f "$patch"' EXIT
          if git rev-parse --verify HEAD^ >/dev/null 2>&1; then
            git diff --no-ext-diff --no-textconv HEAD^ HEAD > "$patch"
          else
            test "$(git rev-parse --is-shallow-repository)" = false
            git show --format= --no-ext-diff --no-textconv HEAD > "$patch"
          fi
          opendevops review --file "$patch" --fail-on-finding
`

type regionalCapability struct {
	Name   string `json:"name"`
	Mode   string `json:"mode"`
	Access string `json:"access"`
}

var regionalCapabilities = []regionalCapability{
	{"ru inspect --snapshot", "offline", "local JSON"},
	{"ru fleet mws", "read", "contract only, project clusters"}, {"ru fleet timeweb", "read", "contract only, account list filtered locally"}, {"ru cloudru-plan", "offline", "fixture only, Evolution VM plan scope"}, {"ru sign-build", "offline", "Ed25519 signing from stdin"}, {"ru verify-build", "offline", "one-use local replay marker"}, {"ru release init", "offline", "new local templates only"}, {"ru release", "offline", "cluster, node conditions, CI run and image consistency"}, {"ru fleet vk", "offline", "OpenStack Nova server detail export"}, {"yandex", "read", "MKS cluster and node groups"},
	{"selectel", "read", "project-scoped MKS v2"},
	{"kubectl", "read", "deployment, replica sets and pods"},
	{"gitflic", "read", "Enterprise API v4 pipelines"},
	{"ru triage", "advisory", "explicit provider, catalog IDs only, no tools"},
	{"ru sourcecraft", "export", "SourceCraft CI YAML to stdout"},
	{"ru sourcecraft-status", "read", "SourceCraft GetRun by slug, no commit attribution"},
	{"ru gitverse", "export", "workflow YAML to stdout"},
	{"infra", "export", "local Terraform project"},
	{"delivery", "export", "local CI and GitOps files"},
	{"provision", "write", "Yandex Cloud after separate approval"},
	{"change scale", "write", "Kubernetes after separate approval"},
}

func runRegional(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "Usage: opendevops ru capabilities [--json] | sign-build TARGET ARTIFACT | verify-build POLICY PUBLIC RECORD STORE | release init --help | release trace --project NAME --build-root DIR | release report --project NAME --build-root DIR [--json] | release collect --help | release [--verify POLICY PUBLIC RECORD STORE] | cloudru-plan PROJECT | fleet mws|timeweb PROJECT [--run] | fleet vk PROJECT | gitverse | triage --help | sourcecraft | sourcecraft-status | inspect --help")
		return 0
	}
	fail := func(msg string) int { fmt.Fprintln(stderr, "opendevops ru:", msg); return 2 }
	switch args[0] {
	case "sign-build":
		if len(args) != 3 || source.SignBuild(args[1], args[2], in, out) != nil {
			return fail("expected sign-build TARGET ARTIFACT with Ed25519 PKCS8 on stdin")
		}
		return 0
	case "verify-build":
		if len(args) != 5 {
			return fail("expected verify-build POLICY PUBLIC RECORD STORE")
		}
		c := source.VerifyBuild(args[1], args[2], args[3], args[4], nil)
		if json.NewEncoder(out).Encode(c) != nil {
			return 2
		}
		if c.State != "ok" {
			return 1
		}
		return 0
	case "release":
		if len(args) > 1 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Fprintln(out, "Usage: opendevops ru release init|collect|report|trace --help or release [--verify POLICY PUBLIC RECORD STORE] < export.json")
			return 0
		}
		if len(args) > 1 && args[1] == "init" {
			fs := flag.NewFlagSet("release init", flag.ContinueOnError)
			fs.SetOutput(stderr)
			root := fs.String("build-root", "", "absolute existing trusted directory")
			project := fs.String("project", "", "new project slug")
			profile := fs.String("profile", "none", "none, ingress-nginx or istio")
			if err := fs.Parse(args[2:]); err == flag.ErrHelp {
				return 0
			} else if err != nil || fs.NArg() != 0 {
				return fail("see release init --help")
			}
			if err := taskapi.InitRelease(*root, *project, *profile); err != nil {
				return fail(err.Error())
			}
			fmt.Fprintln(out, "Created inactive .example files. Set independent expected build, workload and post policy. Supply trusted.pem, signed.json, artifact and plan.json. See ru release collect --help and docs/regional.md.")
			return 0
		}
		if len(args) > 1 && (args[1] == "report" || args[1] == "trace") {
			fs := flag.NewFlagSet("release "+args[1], flag.ContinueOnError)
			fs.SetOutput(stderr)
			project := fs.String("project", "", "broker project")
			root := fs.String("build-root", "", "absolute trusted root")
			asJSON := fs.Bool("json", false, "structured observation")
			if e := fs.Parse(args[2:]); e == flag.ErrHelp {
				return 0
			} else if e != nil || fs.NArg() != 0 || *project == "" || *root == "" {
				return fail("release requires --project and --build-root")
			}
			if args[1] == "trace" {
				trace := taskapi.ReleaseTrace(*root, *project)
				if *asJSON {
					if json.NewEncoder(out).Encode(trace) != nil {
						return 2
					}
				} else {
					fmt.Fprintln(out, "Preview / Экспорт", trace.State, trace.At.Format("2006-01-02T15:04:05Z"))
					for _, v := range trace.Checks {
						fmt.Fprintln(out, v.Source, v.State)
					}
				}
				if trace.State != "consistent" {
					return 1
				}
				return 0
			}
			r := taskapi.PostReport(ctx, *root, *project)
			if *asJSON {
				if json.NewEncoder(out).Encode(r) != nil {
					return 2
				}
			} else {
				fmt.Fprintln(out, r.String())
			}
			if r.State != "ok" {
				return 1
			}
			return 0
		}
		if len(args) > 1 && args[1] == "collect" {
			return runTasks(ctx, args[1:], in, out, stderr)
		}
		if len(args) != 1 && (len(args) != 6 || args[1] != "--verify") {
			return fail("expected release [--verify POLICY PUBLIC RECORD STORE] < export.json")
		}
		b, e := io.ReadAll(io.LimitReader(in, (2<<20)+1))
		if e != nil {
			return fail("release read failed")
		}
		checks, e := source.ReviewRelease(b)
		if e != nil {
			return fail("invalid release export")
		}
		if len(args) == 6 {
			checks = append(checks, source.VerifyBuild(args[2], args[3], args[4], args[5], b))
		}
		if json.NewEncoder(out).Encode(checks) != nil {
			return 2
		}
		for _, c := range checks {
			if c.State != "ok" {
				return 1
			}
		}
		return 0
	case "cloudru-plan":
		if len(args) != 2 {
			return fail("expected cloudru-plan PROJECT with terraform show -json on stdin")
		}
		b, e := io.ReadAll(io.LimitReader(in, (2<<20)+1))
		if e != nil {
			return fail("plan read failed")
		}
		report, e := analysis.ReviewEvolutionVMs(args[1], b)
		if e != nil {
			return fail("invalid or out-of-scope Evolution plan")
		}
		if json.NewEncoder(out).Encode(report) != nil {
			return 2
		}
		if report.PlanBlocked {
			return 1
		}
		return 0
	case "fleet":
		if len(args) != 3 && (len(args) != 4 || args[3] != "--run") {
			return fail("expected fleet mws|timeweb PROJECT [--run] or fleet vk PROJECT, default reads a single JSON page from stdin")
		}
		var r source.Fleet
		var err error
		if len(args) == 4 {
			r, err = source.ReadFleet(ctx, args[1], args[2])
		} else {
			b, e := io.ReadAll(io.LimitReader(in, (2<<20)+1))
			if e != nil {
				return fail("inventory read failed")
			}
			r, err = source.FleetSnapshot(args[1], args[2], b)
		}
		if err != nil {
			return fail(err.Error())
		}
		if json.NewEncoder(out).Encode(r) != nil {
			return 2
		}
		return 0
	case "capabilities":
		if len(args) == 2 && args[1] == "--json" {
			if json.NewEncoder(out).Encode(regionalCapabilities) != nil {
				return 2
			}
			return 0
		}
		if len(args) != 1 {
			return fail("expected capabilities [--json]")
		}
		for _, v := range regionalCapabilities {
			fmt.Fprintf(out, "%-22s %-8s %s\n", v.Name, v.Mode, v.Access)
		}
		return 0
	case "triage":
		fs := flag.NewFlagSet("ru triage", flag.ContinueOnError)
		fs.SetOutput(stderr)
		provider := fs.String("provider", "", "local, yandexgpt or gigachat")
		folder := fs.String("folder", "", "Yandex Cloud folder ID")
		local := fs.String("local-url", "", "loopback OpenAI-compatible root")
		model := fs.String("model", "", "local model name")
		if fs.Parse(args[1:]) != nil {
			return 2
		}
		r, e := advisor.RankRules(ctx, *provider, *folder, *local, *model, fs.Args(), func(body string) bool {
			fmt.Fprintf(stderr, "One advisory call to %q, possibly billable. No tools. Payload: %s\nType yes: ", *provider, body)
			line, err := bufio.NewReader(io.LimitReader(in, 16)).ReadString('\n')
			return err == nil && strings.TrimSpace(line) == "yes"
		})
		if e != nil {
			return fail("invalid or declined triage request")
		}
		if json.NewEncoder(out).Encode(r) != nil || r.State != "advisory" {
			return 1
		}
		return 0
	case "sourcecraft":
		if len(args) != 1 {
			return fail("sourcecraft exports YAML without flags")
		}
		_, err := io.WriteString(out, craftWorkflow+"      "+strings.ReplaceAll(strings.TrimSuffix(reviewScript, "\n"), "\n", "\n      ")+"\n")
		if err != nil {
			return 1
		}
		return 0
	case "sourcecraft-status":
		var r source.CraftReport
		if len(args) == 3 && args[1] == "--snapshot" {
			b, e := io.ReadAll(io.LimitReader(in, 2097153))
			if e != nil {
				return 2
			}
			r = source.CraftSnapshot(args[2], b)
		} else if len(args) == 5 && args[1] == "--run" {
			r = source.ReadCraftRun(ctx, args[2], args[3], args[4], func(target string) bool {
				fmt.Fprintf(stderr, "Anonymous GET %s? Type yes: ", target)
				line, e := bufio.NewReader(io.LimitReader(in, 16)).ReadString('\n')
				return e == nil && strings.TrimSpace(line) == "yes"
			})
		} else {
			return fail("sourcecraft-status --snapshot SLUG < run.json | --run ORG REPO SLUG")
		}
		if json.NewEncoder(out).Encode(r) != nil {
			return 2
		}
		if r.State != "success" {
			return 1
		}
		return 0
	case "gitverse":
		if len(args) != 1 {
			return fail("gitverse writes YAML to stdout and accepts no flags")
		}
		if _, e := io.WriteString(out, gitVerseWorkflow); e != nil {
			return 2
		}
		return 0
	case "inspect":
	default:
		return fail("expected inspect, capabilities, sourcecraft, sourcecraft-status or gitverse")
	}
	var s source.RegionalScope
	fs := flag.NewFlagSet("ru inspect", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for _, v := range []struct {
		target    *string
		key, help string
	}{
		{&s.Provider, "provider", "yandex or selectel"}, {&s.Cluster, "cluster", "managed cluster ID"},
		{&s.Context, "context", "trusted kubectl context"}, {&s.Namespace, "namespace", "namespace"},
		{&s.Deployment, "deployment", "Deployment name"}, {&s.Container, "container", "container name"},
		{&s.Digest, "digest", "expected sha256 image digest"}, {&s.Project, "project", "GitFlic Enterprise numeric project ID"},
		{&s.SHA, "sha", "exact lowercase 40-character commit SHA"},
	} {
		fs.StringVar(v.target, v.key, "", v.help)
	}
	snapshot := fs.String("snapshot", "", "offline JSON containing scope and evidence (or - for stdin)")
	live := fs.Bool("run", false, "confirm and perform live reads")
	asJSON := fs.Bool("json", false, "print a structured report")
	gate := fs.Bool("fail-on-finding", false, "exit 1 for any non-ok check")
	if e := fs.Parse(args[1:]); errors.Is(e, flag.ErrHelp) {
		fs.SetOutput(out)
		fs.PrintDefaults()
		return 0
	} else if e != nil || fs.NArg() != 0 {
		return fail("invalid flags, see inspect --help")
	}
	var r analysis.RegionalEvidence
	mode := "preview"
	if *snapshot != "" {
		if *live || s != (source.RegionalScope{}) {
			return fail("snapshot cannot be combined with live inputs")
		}
		var e error
		s, r, e = decodeRegional(source.Read(*snapshot, in))
		if e != nil {
			return fail(e.Error())
		}
		mode = "snapshot"
	} else {
		if !s.Valid() {
			return fail("invalid scope, see inspect --help")
		}
		if *live {
			fmt.Fprintln(stderr, "Read selected managed cluster, Kubernetes and/or GitFlic metadata? Type yes:")
			a, e := bufio.NewReader(io.LimitReader(in, 16)).ReadString('\n')
			if len(a) >= 16 || e != nil && e != io.EOF || strings.TrimSpace(a) != "yes" {
				return fail("read declined")
			}
			mode = "live"
			r, e = source.ReadRegional(ctx, s)
			if e != nil {
				return fail("read failed")
			}
		}
	}
	checks := []analysis.RegionalCheck{}
	if mode == "preview" {
		for _, name := range []string{s.Provider, "kubectl", "gitflic"} {
			if name == "" || name == "kubectl" && s.Context == "" || name == "gitflic" && s.Project == "" {
				continue
			}
			checks = append(checks, analysis.RegionalCheck{Source: name, State: "planned"})
		}
	} else {
		checks = regionalChecks(s, r)
	}
	if *asJSON {
		if json.NewEncoder(out).Encode(map[string]any{"command": "ru inspect", "mode": mode, "checks": checks}) != nil {
			return 2
		}
	} else {
		fmt.Fprintln(out, "OpenDevOps |", mode)
		for _, c := range checks {
			fmt.Fprintf(out, "%s: %s %s\n", c.Source, c.State, c.Next)
		}
	}
	if *gate && mode != "preview" {
		for _, c := range checks {
			if c.State != "ok" {
				return 1
			}
		}
	}
	return 0
}

func decodeRegional(raw string, readErr error) (source.RegionalScope, analysis.RegionalEvidence, error) {
	var data struct {
		Scope    source.RegionalScope
		Evidence analysis.RegionalEvidence
	}
	if readErr != nil || !analysis.UniqueJSON([]byte(raw)) || json.Unmarshal([]byte(raw), &data) != nil || !data.Scope.Valid() {
		return source.RegionalScope{}, analysis.RegionalEvidence{}, errors.New("invalid or unreadable snapshot")
	}
	return data.Scope, data.Evidence, nil
}
func regionalChecks(s source.RegionalScope, r analysis.RegionalEvidence) []analysis.RegionalCheck {
	var checks []analysis.RegionalCheck
	if s.Provider != "" {
		checks = append(checks, r.InspectCloud(s.Provider, s.Cluster)...)
	}
	if s.Context != "" {
		if r.CloudError != "" || !strings.EqualFold(s.Cluster, r.Cluster.ID) {
			checks = append(checks, analysis.RegionalCheck{Source: "kubectl", State: "unverified", Next: "Verify cloud identity first."})
		} else {
			checks = append(checks, r.InspectWorkload(s.Provider == "yandex", s.Namespace, s.Deployment, s.Container, s.Digest)...)
		}
	}
	if s.Project != "" {
		checks = append(checks, r.InspectPipeline(s.SHA))
	}
	return checks
}
