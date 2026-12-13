// Package analysis turns a local snapshot into deterministic, actionable findings.
package analysis

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type Finding struct {
	ID       string `json:"id"`
	File     string `json:"file,omitempty"`
	Resource string `json:"resource,omitempty"`
	Line     int    `json:"line"`
	Issue    string `json:"issue"`
	Action   string `json:"action"`
}

type rule struct {
	id, issue, action string
	match             *regexp.Regexp
}

// RuleTitle resolves stored IDs against the built-in catalog. Never take
// descriptive text from a session file for display or model input.
func RuleTitle(id string) string {
	for _, rules := range [][]rule{reviewRules, incidentRules} {
		for _, r := range rules {
			if r.id == id {
				return r.issue
			}
		}
	}
	return summaryTitles[id]
}

var summaryTitles = map[string]string{
	"CI002":     "CI jobs failed or timed out",
	"CI003":     "CI jobs were cancelled",
	"CI004":     "CI jobs are incomplete",
	"IAC001":    "Terraform and OpenTofu actions differ",
	"ANS001":    "Ansible reported failed tasks",
	"ANS002":    "Ansible reported unreachable hosts",
	"GITOPS001": "GitOps workload is not confirmed healthy",
	"OBS001":    "Prometheus reported a failed target scrape",
	"OBS002":    "Loki returned error-pattern log lines",
	"OBS003":    "Pod symptoms, scrape failures and error-pattern logs match by pod name",
	"CLOUD001":  "Cloud VM inventory contains failed or impaired instances",
	"CLOUD002":  "Cloud VM inventory contains instances with unknown status",
	"LNX001":    "The selected systemd service is not both loaded and active",
	"LNX002":    "The root filesystem is at least 90% full",
	"LNX003":    "Linux reports elevated CPU, memory or I/O pressure over 60 seconds",
}

var reviewRules = []rule{
	{"IMG001", "Mutable :latest image tag",
		"Pin the image by digest so rollbacks use the same artifact.",
		regexp.MustCompile(`(?i)^\s*(?:FROM\s+(?:--platform=\S+\s+)?|(?:-\s*)?image:\s*)['"]?[^'"\s]+:latest(?:['"\s]|$)`)},
	{"K8S001", "Zero replicas requested",
		"Confirm this scale-down is intentional and check whether an autoscaler manages replicas.",
		regexp.MustCompile(`^\s*replicas:\s*0\s*(?:#.*)?$`)},
	{"K8S002", "Image downloads disabled",
		"Verify the image is preloaded on every eligible node or use a pull policy that permits downloads.",
		regexp.MustCompile(`^\s*imagePullPolicy:\s*['"]?Never['"]?\s*(?:#.*)?$`)},
	{"CI001", "CI step ignores failures",
		"Verify that this step is optional; required checks should propagate failures.",
		regexp.MustCompile(`^\s*(?:-\s*)?continue-on-error:\s*true\s*(?:#.*)?$`)},
}

var incidentRules = []rule{
	{"POD001", "Container repeatedly crashes",
		"Check the previous container logs and exit code, then compare the entrypoint and configuration with the last working revision.",
		regexp.MustCompile(`(?i)\b(?:CrashLoopBackOff|Back-off restarting failed container)\b`)},
	{"POD002", "Image pull failed",
		"Check the image name, tag, registry availability and image pull secret in the workload namespace.",
		regexp.MustCompile(`(?i)\b(?:ErrImagePull|ImagePullBackOff|Failed to pull image)\b`)},
	{"POD003", "Container exceeded available memory",
		"Compare peak memory use with resource limits and inspect recent changes in traffic or memory consumption.",
		regexp.MustCompile(`(?i)\bOOMKilled\b`)},
	{"POD004", "Pod cannot be scheduled",
		"Inspect scheduling events, requested resources, node selectors and taints.",
		regexp.MustCompile(`(?i)\b(?:FailedScheduling|Unschedulable)\b`)},
	{"CTR001", "Container exited unsuccessfully or is restarting",
		"Inspect the exit status and the last startup logs. Check the command and required configuration.",
		regexp.MustCompile(`(?i)\b(?:Exited \([1-9]\d*\)|Restarting \(\d+\))`)},
	{"CTR002", "Container health check failed",
		"Check the health endpoint, expected port, startup time and probe timeout.",
		regexp.MustCompile(`(?i)\(unhealthy\)|\b(?:Readiness|Liveness) probe failed\b`)},
	{"HELM001", "Helm release failed",
		"Compare Helm history and rendered values with the previous revision, then inspect failed hooks and workload events.",
		regexp.MustCompile(`(?i)(?:\b(?:INSTALLATION|UPGRADE|ROLLBACK) FAILED:|\bhelm-status:\s*failed\s*$)`)},
	{"HELM002", "Helm operation is pending",
		"Check the release history and running deployment jobs before starting another operation.",
		regexp.MustCompile(`(?i)\bpending-(?:install|upgrade|rollback)\b`)},
}

func match(rules []rule, text, file string, line int) []Finding {
	var findings []Finding
	for _, r := range rules {
		if r.match.MatchString(text) {
			findings = append(findings, Finding{ID: r.id, File: file, Line: line, Issue: r.issue, Action: r.action})
		}
	}
	return findings
}

// Diagnose reports each symptom once per resource, or once per log file.
func Diagnose(input string, live bool) []Finding {
	seen := map[string]bool{}
	out := []Finding{}
	for n, line := range strings.Split(input, "\n") {
		var resource string
		if live {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			resource = fields[0]
			line = strings.Join(fields[1:], " ")
		}
		for _, f := range match(incidentRules, line, "", n+1) {
			key := f.ID + ":" + resource
			if !seen[key] {
				f.Resource = resource
				out = append(out, f)
				seen[key] = true
			}
		}
	}
	return out
}

var hunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// Review inspects only additions and reports line numbers in the new file.
func Review(diff string) ([]Finding, error) {
	out := []Finding{}
	var file string
	var line, remaining int
	valid := false
	for _, s := range strings.Split(diff, "\n") {
		s = strings.TrimSuffix(s, "\r")
		switch {
		case remaining > 0 && (strings.HasPrefix(s, "+") || strings.HasPrefix(s, " ")):
			if s[0] == '+' && isConfig(file) {
				out = append(out, match(reviewRules, s[1:], file, line)...)
			}
			line++
			remaining--
		case strings.HasPrefix(s, "diff --git "):
			if remaining > 0 {
				return nil, fmt.Errorf("incomplete diff hunk")
			}
			file, valid = "", true
		case strings.HasPrefix(s, "--- ") && remaining == 0:
			file = ""
		case strings.HasPrefix(s, "+++ ") && remaining == 0:
			path, _, _ := strings.Cut(s[4:], "\t")
			if unquoted, err := strconv.Unquote(path); err == nil {
				path = unquoted
			}
			file = strings.TrimPrefix(path, "b/")
		case strings.HasPrefix(s, "@@ "):
			m := hunk.FindStringSubmatch(s)
			if m == nil || file == "" || remaining > 0 {
				return nil, fmt.Errorf("invalid unified diff header")
			}
			var err error
			line, err = strconv.Atoi(m[1])
			if err != nil {
				return nil, fmt.Errorf("invalid diff line number")
			}
			remaining = 1
			if m[2] != "" {
				remaining, err = strconv.Atoi(m[2])
				if err != nil {
					return nil, fmt.Errorf("invalid diff line count")
				}
			}
			valid = true
		}
	}
	if remaining > 0 {
		return nil, fmt.Errorf("incomplete diff hunk")
	}
	if !valid && strings.TrimSpace(diff) != "" {
		return nil, fmt.Errorf("expected a unified Git diff; use diagnose for logs")
	}
	return out, nil
}

func isConfig(path string) bool {
	path = strings.ToLower(path)
	parts := strings.Split(path, "/")
	name := parts[len(parts)-1]
	return strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") ||
		strings.HasPrefix(name, "dockerfile") || strings.HasSuffix(name, ".dockerfile") || name == "containerfile"
}
