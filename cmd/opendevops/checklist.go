package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type checklistReport struct {
	Command    string          `json:"command"`
	Version    string          `json:"version"`
	RuleCounts map[string]int  `json:"rule_counts"`
	Tasks      []checklistTask `json:"tasks"`
}

type checklistTask struct {
	Section string `json:"section"`
	Text    string `json:"text"`
	Checked bool   `json:"checked"`
}

var checklistVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func runChecklist(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("checklist", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: opendevops checklist --version vX.Y.Z [--base REF | --file PATCH] [--json]")
		fs.PrintDefaults()
	}
	tag := fs.String("version", "", "release tag (required, e.g. v1.2.3)")
	base := fs.String("base", "", "compare the merge base with this ref to HEAD (default: tracked changes against HEAD)")
	file := fs.String("file", "", "read a unified diff from a file (- for stdin)")
	asJSON := fs.Bool("json", false, "write JSON instead of GitHub Markdown")
	if err := fs.Parse(args); err != nil {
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
		return fail(errors.New("unexpected positional argument; see --help"))
	}
	if !checklistVersion.MatchString(*tag) {
		return fail(errors.New("supply --version vX.Y.Z with no leading zeros"))
	}
	var err error
	fs.Visit(func(f *flag.Flag) {
		if (f.Name == "base" || f.Name == "file") && strings.TrimSpace(f.Value.String()) == "" {
			err = fmt.Errorf("--%s cannot be empty", f.Name)
		}
	})
	if err != nil {
		return fail(err)
	}
	if *file != "" && *base != "" {
		return fail(errors.New("choose either --base or --file"))
	}

	var diff string
	if *file != "" {
		diff, err = source.Read(*file, in)
	} else {
		diff, err = source.Diff(ctx, false, *base)
	}
	if err != nil {
		return fail(err)
	}
	findings, err := analysis.Review(diff)
	if err != nil {
		return fail(err)
	}
	r := buildChecklist(*tag, diff, findings)
	if *asJSON {
		err = json.NewEncoder(out).Encode(r)
	} else {
		_, err = io.WriteString(out, r.markdown())
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

func buildChecklist(tag, diff string, findings []analysis.Finding) checklistReport {
	r := checklistReport{Command: "checklist", Version: tag, RuleCounts: map[string]int{}}
	add := func(section, text string) {
		r.Tasks = append(r.Tasks, checklistTask{Section: section, Text: text})
	}
	if strings.TrimSpace(diff) == "" {
		add("Preparation", "The diff is empty. Confirm the release range includes all intended changes.")
	}
	add("Preparation", "Verify the reported version matches `"+tag+"` and update the changelog with upgrade instructions.")
	for _, f := range findings {
		r.RuleCounts[f.ID]++
		if r.RuleCounts[f.ID] == 1 {
			// Only include rule metadata, never locations or input text.
			add("Review findings", fmt.Sprintf("`%s` — %s: %s", f.ID, f.Issue, f.Action))
		}
	}
	add("Testing", "Run the regression suite on the release commit and confirm all required CI checks pass.")
	for i, matched := range checklistAreas(diff) {
		if matched {
			add("Testing", checklistChecks[i].task)
		}
	}
	add("Release and rollback", "Record the last known good version, rollback triggers and steps to restore it.")
	add("Release and rollback", "Tag the tested commit as `"+tag+"` and publish release notes, artifacts and SHA-256 checksums.")
	add("Release and rollback", "Verify the published checksums, smoke-test a fresh install and an upgrade, and monitor for regressions.")
	return r
}

var checklistChecks = []struct {
	path *regexp.Regexp
	task string
}{
	{regexp.MustCompile(`\.go$|(^|/)go\.(mod|sum|work|work\.sum)$`),
		"Check Go formatting and run `go vet ./...` and `go test ./...`."},
	{regexp.MustCompile(`(^|/)(\.github/(workflows|actions)/|\.circleci/|\.gitlab-ci\.ya?ml$|jenkinsfile$|azure-pipelines\.ya?ml$)`),
		"Exercise the changed CI workflows and verify triggers, token permissions and failure handling."},
	{regexp.MustCompile(`(^|/)(dockerfile|containerfile)(\.|$)|\.(dockerfile|containerfile)$|(^|/)(docker-)?compose(\.[^/]+)?\.ya?ml$|(^|/)\.dockerignore$`),
		"Build the container image and smoke-test its entrypoint and health check."},
	{regexp.MustCompile(`(^|/)(charts?/|helm/|chart\.ya?ml$|values(\.[^/]+)?\.ya?ml$)`),
		"Run `helm lint` and inspect `helm template` output with the release values."},
	{regexp.MustCompile(`(^|/)(k8s/|kubernetes/|manifests/|deploy/|deployment\.ya?ml$|kustomization\.ya?ml$)`),
		"Validate Kubernetes manifests and test rollout and rollback in staging."},
	{regexp.MustCompile(`\.(tf|tfvars|tofu|tofuvars)(\.json)?$|\.terraform\.lock\.hcl$`),
		"Validate the Terraform or OpenTofu configuration and review the plan for replacements and deletions."},
	{regexp.MustCompile(`(^|/)(ansible/|playbooks/|ansible\.cfg$|playbook\.ya?ml$)`),
		"Run Ansible in check mode and review changed, failed and unreachable hosts."},
	{regexp.MustCompile(`(^|/)docs/|\.(md|mdx|rst|adoc)$`),
		"Check documentation links and run the updated examples against the release build."},
}

var checklistGitHeader = regexp.MustCompile(`^diff --git ("?a/.+?) ("?b/.+)$`)

// Inspect Git headers (including renames without hunks) and unified file
// headers immediately before a hunk. Added lines can themselves start with +++.
func checklistAreas(diff string) []bool {
	matched := make([]bool, len(checklistChecks))
	inspect := func(path string) {
		path, _, _ = strings.Cut(path, "\t")
		if unquoted, err := strconv.Unquote(path); err == nil {
			path = unquoted
		}
		path = strings.ToLower(path)
		for i, check := range checklistChecks {
			if !matched[i] && check.path.MatchString(path) {
				matched[i] = true
			}
		}
	}
	var before, prev string
	for line := range strings.SplitSeq(diff, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if paths := checklistGitHeader.FindStringSubmatch(line); paths != nil {
			inspect(paths[1])
			inspect(paths[2])
		} else if strings.HasPrefix(line, "@@ ") && strings.HasPrefix(prev, "+++ ") {
			if old, ok := strings.CutPrefix(before, "--- "); ok {
				inspect(old)
			}
			inspect(prev[4:])
		}
		before, prev = prev, line
	}
	return matched
}

func (r checklistReport) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Release checklist for %s\n", r.Version)
	var section string
	for _, task := range r.Tasks {
		if task.Section != section {
			section = task.Section
			fmt.Fprintf(&b, "\n### %s\n\n", section)
		}
		fmt.Fprintf(&b, "- [ ] %s\n", task.Text)
	}
	return b.String()
}
