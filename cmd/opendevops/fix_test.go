package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
)

func TestFixRejectsAmbiguousPublication(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	args := []string{"fix", "--repo", ".", "--base", "main", "--file", "Dockerfile", "--line", "2", "--digest", "sha256:" + strings.Repeat("a", 64)}
	for _, flags := range [][]string{
		{"--publish", "a/b", "--publish", "other/name"}, {"--publish", "a/b", "--patch"},
		{"--publish", "a/b", "--yes"}, {"--publish", "a/b", "--ask", "approve"},
		{"--publish", "https://example.invalid/a/b"}, {"--publish", "a/b", "--file", "../Dockerfile"},
	} {
		var out, stderr strings.Builder
		if code := run(t.Context(), append(args, flags...), strings.NewReader("yes\n"), &out, &stderr); code != 2 || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("invalid publication accepted: %v, code %d, report %q", flags, code, out.String())
		}
		if _, err := os.Stat(filepath.Dir(cfg)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid arguments reached audit: %v", flags)
		}
	}
}

func TestFixPromptBindsScopeAndTestEvidence(t *testing.T) {
	p := change.FixReview{FixProposal: change.FixProposal{
		FixRequest: change.FixRequest{Repo: "repo", Base: "main", Destination: "example/project"},
		BaseSHA:    strings.Repeat("1", 40), Diff: "-FROM app:latest\n+FROM app@sha256:" + strings.Repeat("a", 64) + "\n", Tests: "passed"},
		Branch: "opendevops/pin-" + strings.Repeat("b", 32), Expires: time.Now().UTC().Add(time.Minute)}
	approval := "approve " + p.ID() + "\n"
	for _, input := range []string{"yes\n", "", approval} {
		var prompt strings.Builder
		got := approveFix(t.Context(), p, strings.NewReader(input), &prompt)
		if (got == p.ID()) != (input == approval) {
			t.Fatal("incorrect approval result")
		}
		for _, text := range []string{p.BaseSHA, p.Diff, p.Destination, p.Branch, p.ID(), "Tests: passed", "draft PR against main"} {
			if !strings.Contains(prompt.String(), text) {
				t.Fatalf("missing %q in prompt", text)
			}
		}
	}
}
