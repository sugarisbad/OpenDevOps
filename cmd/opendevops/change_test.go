package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestOfflineChangePreview(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	args := []string{"change", "scale", "--context", "lab", "--namespace", "staging", "--name", "checkout", "--from", "2", "--to", "3", "--json"}
	var out, stderr bytes.Buffer
	code := run(t.Context(), args, nil, &out, &stderr)
	var report struct {
		change.Request
		change.Result
	}
	if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &report) != nil || report.Status != "preview" || report.PlanID != "" || report.Target.Context != "lab" || report.Target.Name != "checkout" || report.From != 2 || report.To != 3 {
		t.Fatalf("exit %d, out %s, err %s", code, out.String(), stderr.String())
	}
	for _, engine := range []string{"terraform", "ansible"} {
		out.Reset()
		if run(t.Context(), append(args, "--engine", engine), nil, &out, &stderr) != 0 || json.Unmarshal(out.Bytes(), &report) != nil || report.Engine != engine || report.Status != "preview" || report.ToolVersion != "" || report.PlanID != "" {
			t.Fatalf("unexpected offline engine preview: %s %s", out.String(), stderr.String())
		}
	}
	for _, extra := range [][]string{{"--engine", ""}, {"--engine", "other"}, {"--engine", "terraform", "--engine", "ansible"}, {"--engine", "terraform", "--file", "plan.tfplan"}, {"--to", "0"}, {"--from", "101"}, {"--to", "2"}, {"--namespace", ""}, {"--context", ""}, {"--name", "-A"}, {"--dry-run", "--run"}, {"--ask", "approve"}, {"--yes"}, {"delete"}} {
		out.Reset()
		if run(t.Context(), append(args, extra...), nil, &out, &stderr) != 2 || out.Len() != 0 {
			t.Fatalf("accepted %v", extra)
		}
	}
	if _, err := os.Stat(filepath.Dir(cfg)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview touched config or audit directory", err)
	}
}

func TestEngineApprovalShowsExactInputs(t *testing.T) {
	p := change.Review{Request: change.Request{Engine: "ansible", Target: source.ScaleTarget{Context: "lab", Namespace: "staging", Name: "checkout"}, From: 2, To: 3},
		Before: source.ScaleState{UID: "uid-1", ResourceVersion: "17"}, Expires: time.Now().UTC().Add(time.Minute),
		ScaleEvidence: source.ScaleEvidence{ToolVersion: "2.20.1", KubectlVersion: "v1.35.0", InputSHA256: strings.Repeat("a", 64), WorkspaceSHA256: strings.Repeat("b", 64)}}
	var prompt bytes.Buffer
	if approveScale(t.Context(), p, strings.NewReader("no\n"), &prompt) != "" {
		t.Fatal("approved refusal")
	}
	for _, want := range []string{p.Engine, p.ToolVersion, p.KubectlVersion, p.InputSHA256, p.WorkspaceSHA256, p.ID(), "restore 2"} {
		if !strings.Contains(prompt.String(), want) {
			t.Fatalf("missing %s in %s", want, prompt.String())
		}
	}
}

func TestScalePrompt(t *testing.T) {
	p := change.Review{Request: change.Request{Target: source.ScaleTarget{Context: "lab", Namespace: "staging", Name: "checkout"}, From: 2, To: 3}, Before: source.ScaleState{UID: "uid-1", ResourceVersion: "17", Replicas: 2}, Expires: time.Now().UTC().Add(time.Minute)}
	approval := "approve " + p.ID()
	for _, input := range []string{approval + "\r\n", approval + "\n", "yes\n", approval, approval + " extra\n", p.ID() + "\n", ""} {
		var prompt bytes.Buffer
		got := approveScale(t.Context(), p, strings.NewReader(input), &prompt)
		if (got == p.ID()) != (input == approval+"\n" || input == approval+"\r\n") {
			t.Fatalf("unexpected approval for %q", input)
		}
		for _, want := range []string{"lab", "staging/checkout", "2 -> 3", "uid-1", "17", "restore 2", "Type " + approval} {
			if !strings.Contains(prompt.String(), want) {
				t.Fatalf("prompt missing %q", want)
			}
		}
	}
}
