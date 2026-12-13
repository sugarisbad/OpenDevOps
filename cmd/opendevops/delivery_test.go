package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func deliveryTarget(t *testing.T) source.DeliverySpec {
	root := t.TempDir()
	return source.DeliverySpec{
		Repo: filepath.Join(root, "private repo"), Output: filepath.Join(root, "private bundle"),
		Base: "main", Remote: "https://github.com/org/repo.git", Name: "checkout", Namespace: "staging",
		Image: "registry.example.org/team/checkout@sha256:" + strings.Repeat("a", 64),
		Port:  8080, Replicas: 2, CI: "github", Format: "manifests", GitOps: "argocd",
	}
}

func TestDeliveryOffline(t *testing.T) {
	s := deliveryTarget(t)
	args := []string{"delivery", "--repo", s.Repo, "--output", s.Output, "--base", s.Base, "--remote", s.Remote,
		"--name", s.Name, "--namespace", s.Namespace, "--image", s.Image, "--port", "8080", "--replicas", "2",
		"--ci", s.CI, "--format", s.Format, "--gitops", s.GitOps}
	raw := checkDeliveryOffline(t, args,
		[]string{s.Repo, s.Output, s.Base, s.Remote, "staging/checkout", s.Image, "8080", "replicas: 2", "CI: github", "manifests", "argocd", "committed tree", "outside the checkout"},
		[]string{"--output relative", "--base ../main", "--remote https://private-token@github.com/org/repo.git",
			"--image repo:latest", "--port 0x50", "--replicas 101", "--ci custom", "--format script", "--gitops shell", "--push"})
	var r deliveryReport[source.DeliverySpec]
	if _, err := os.Stat(s.Output); !os.IsNotExist(err) {
		t.Fatal("preview or refusal created output", err)
	}
	s.Repo, s.Output = "", ""
	if json.Unmarshal([]byte(raw), &r) != nil || r.Command != "delivery" || r.Status != "preview" || r.Spec != s || len(r.Files) != 0 {
		t.Fatal(raw)
	}
}

func checkDeliveryOffline(t *testing.T, args, expected, invalid []string) string {
	t.Helper()
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	compatRun(t, []string{args[0], "--help"}, "", 0)
	text, prompts := compatRun(t, args, "", 0)
	for _, field := range append(expected, "Offline preview", "--run") {
		if !strings.Contains(text, field) || prompts != "" {
			t.Fatalf("missing %q: %s %s", field, text, prompts)
		}
	}
	raw, prompts := compatRun(t, append(args, "--json"), "", 0)
	if prompts != "" || strings.Contains(raw, "private") || strings.Contains(raw, "plan_id") {
		t.Fatal(raw, prompts)
	}
	for _, bad := range append(invalid, "--snapshots missing", "--ask=question", "--yes", "extra") {
		out, prompts := compatRun(t, append(args, strings.Fields("--run "+bad)...), "yes\n", 2)
		if out != "" || strings.Contains(prompts, "Type yes") || strings.Contains(prompts, "private-token") {
			t.Fatal(bad, out, prompts)
		}
	}
	out, prompts := compatRun(t, append(args, "--run", "--json"), "no\n", 2)
	preview, _, offered := strings.Cut(prompts, "Type yes")
	if out != "" || !offered || !strings.Contains(preview, strings.Split(text, "Add --run")[0]) || strings.Contains(prompts, "Type approve") {
		t.Fatal(out, prompts)
	}
	if _, err := os.Stat(filepath.Dir(cfg)); !os.IsNotExist(err) {
		t.Fatal("preview or refusal created local state", err)
	}
	return raw
}

func TestDeliveryReview(t *testing.T) {
	d := newDelivery()
	d.spec = deliveryTarget(t)
	checkDeliveryReview(t, d, "review Dockerfile", change.DeliveryResult{
		Status: "exported", Commit: strings.Repeat("f", 40), Runtime: "go", Files: map[string]string{"Dockerfile": "FROM scratch\n"},
	})
}

func checkDeliveryReview[S interface {
	comparable
	Validate() error
}](t *testing.T, d deliveryCommand[S], progressText string, result change.DeliveryResult) {
	t.Helper()
	id := strings.Repeat("c", 64)
	d.run, d.json = true, true
	for _, tc := range []struct {
		input          string
		read, approved bool
	}{
		{"no\napprove " + id + "\n", false, false},
		{"yes\nyes\n", true, false},
		{"yes\napprove " + strings.Repeat("d", 64) + "\n", true, false},
		{"yes\napprove " + id, true, false},
		{"yes\napprove " + id + "\r\n", true, true},
	} {
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader(tc.input)), out: &out, prompts: &prompts}
		called := false
		d.apply = func(ctx context.Context, s S, confirm func(context.Context, string) string, progress func(string)) (change.DeliveryResult, error) {
			called = true
			if s != d.spec {
				t.Fatal("different live target")
			}
			progress(progressText)
			if got := confirm(ctx, id); got == "" {
				return change.DeliveryResult{Status: "declined", PlanID: id}, errors.New("declined")
			} else if got != id {
				t.Fatal("accepted approval for a different plan")
			}
			result.PlanID = id
			return result, nil
		}
		err := d.execute(t.Context(), &c)
		if called != tc.read || (err == nil) != tc.approved || strings.Contains(prompts.String(), progressText+"\nType approve "+id) != tc.read {
			t.Fatal(tc, err, out.String(), prompts.String())
		}
		if !tc.read {
			if out.Len() != 0 {
				t.Fatal(out.String())
			}
			continue
		}
		var r deliveryReport[S]
		if json.Unmarshal([]byte(out.String()), &r) != nil || r.Command != d.name || !strings.Contains(out.String(), `"plan_id":"`+id+`"`) ||
			strings.Contains(out.String(), progressText) || (r.Status == result.Status) != tc.approved {
			t.Fatal(tc, out.String())
		}
		if tc.approved && (r.Commit != result.Commit || r.Runtime != result.Runtime || r.Files["Dockerfile"] != result.Files["Dockerfile"]) {
			t.Fatal("incomplete result", out.String())
		}
	}
}
