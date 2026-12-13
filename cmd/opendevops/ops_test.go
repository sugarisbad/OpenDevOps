package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestOpsOffline(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	path := filepath.Join(t.TempDir(), "private kubeconfig")
	args := []string{"ops", "--kubeconfig", path, "--context", "lab"}
	for _, invalid := range []string{
		"--kubeconfig relative", "--context=", "--node bad/node", "--target-version v1.33", "--target-version 1.33.1",
		"--expect-workers 2", "--expect-version 1.33", "--expect-workers 13 --expect-version 1.33", "--expect-workers 1 --expect-version latest",
		"--node-hourly-cents 0x10", "--node-hourly-cents -1", "--node-hourly-cents 1000001",
		"--snapshots missing", "--ask=question", "--yes", "extra",
	} {
		out, prompts := compatRun(t, append(args, strings.Fields("--run "+invalid)...), "yes\n", 2)
		if out != "" || strings.Contains(prompts, "Type yes") {
			t.Fatal(invalid, out, prompts)
		}
	}
	args = append(args, "--node", "worker-a", "--target-version", "1.33", "--node-hourly-cents", "012")
	text, prompts := compatRun(t, args, "", 0)
	for _, want := range []string{"Offline preview", "read-only", path, `Context "lab"`, "all nodes", "worker-a", "1.33", "12 USD cents", "730 hours", "--run"} {
		if prompts != "" || !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s %s", want, text, prompts)
		}
	}
	out, prompts := compatRun(t, append(args, "--json"), "yes\n", 0)
	var r opsReport
	if prompts != "" || strings.Contains(out, "private kubeconfig") || strings.Contains(out, `"report"`) || json.Unmarshal([]byte(out), &r) != nil ||
		r.Command != "ops" || r.Status != "preview" || r.Spec != (source.OpsSpec{Context: "lab", Node: "worker-a", TargetVersion: "1.33", NodeHourlyCents: 12}) {
		t.Fatal(out, prompts)
	}
	out, prompts = compatRun(t, append(args, "--run", "--json"), "no\n", 2)
	preview, _, offered := strings.Cut(prompts, "Type yes")
	if out != "" || !offered || !strings.Contains(preview, strings.Split(text, "Add --run")[0]) || strings.Contains(prompts, "Type approve") {
		t.Fatal(out, prompts)
	}
}

func TestOpsExpectedTopologyMismatch(t *testing.T) {
	o := opsOptions{run: true, json: true, spec: source.OpsSpec{Kubeconfig: t.TempDir(), Context: "lab", ExpectWorkers: 2, ExpectVersion: "1.34"}}
	var out, prompts strings.Builder
	c := chat{reader: bufio.NewReader(strings.NewReader("yes\n")), out: &out, prompts: &prompts}
	err := o.execute(t.Context(), &c, func(context.Context, source.OpsSpec) (source.OpsReport, error) {
		return source.OpsReport{ClusterCheck: "not_ready"}, nil
	})
	if err == nil || !strings.Contains(prompts.String(), "kube-dns") || !strings.Contains(out.String(), `"cluster_check":"not_ready"`) {
		t.Fatal(err, prompts.String(), out.String())
	}
}

func TestOpsReadOnly(t *testing.T) {
	o := opsOptions{run: true, spec: source.OpsSpec{Kubeconfig: t.TempDir(), Context: "lab", Node: "worker-a"}}
	report := source.OpsReport{ServerVersion: "1.32", Nodes: 2, Maintenance: "blocked", Warnings: []string{"check worker health"}}
	for _, tc := range []struct {
		answer, status string
		json           bool
		err            error
	}{
		{"approve\n", "", true, nil},
		{"yes", "", true, nil},
		{"yes\n", "inspected", false, nil},
		{"yes\n", "inspected", true, nil},
		{"yes\n", "read_failed", true, errors.New("unavailable")},
	} {
		o.json = tc.json
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader(tc.answer)), out: &out, prompts: &prompts}
		calls := 0
		err := o.execute(t.Context(), &c, func(_ context.Context, s source.OpsSpec) (source.OpsReport, error) {
			calls++
			if s != o.spec {
				t.Fatal("different live target")
			}
			return report, tc.err
		})
		if tc.status == "" {
			if err == nil || calls != 0 || out.Len() != 0 {
				t.Fatal("read without consent", err, calls, out.String())
			}
			continue
		}
		if calls != 1 || !errors.Is(err, tc.err) || strings.Count(prompts.String(), "Type yes") != 1 || strings.Contains(prompts.String(), "approve") {
			t.Fatal(err, calls, prompts.String())
		}
		if tc.json {
			var r opsReport
			if json.Unmarshal([]byte(out.String()), &r) != nil || r.Status != tc.status ||
				tc.err != nil && strings.Contains(out.String(), `"report"`) ||
				tc.err == nil && (r.Report == nil || r.Report.Maintenance != "blocked" || r.Report.Nodes != 2) {
				t.Fatal(out.String())
			}
		} else if !strings.Contains(out.String(), strings.Join(report.Lines(), "\n")) {
			t.Fatal(out.String())
		}
	}
}
