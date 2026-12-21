package source

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

func TestDiffAgainstGitIndex(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git unavailable")
	}
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"init", "-q"}, {"config", "core.autocrlf", "false"}} {
		if err := exec.Command("git", args...).Run(); err != nil {
			t.Fatal(err)
		}
	}
	write := func(content string) {
		if err := os.WriteFile("deploy.yml", []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("replicas: 0\n")
	if err := exec.Command("git", "add", "deploy.yml").Run(); err != nil {
		t.Fatal(err)
	}
	write("replicas: 4\n")
	diff, err := Diff(t.Context(), true, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := analysis.Review(diff)
	if err != nil || len(got) != 1 || got[0].ID != "K8S001" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestHelmStatuses(t *testing.T) {
	raw := `[{"name":"web","status":"failed"},{"name":"worker","status":"pending-upgrade"},{"name":"api","status":"deployed"}]`
	data, err := helmStatuses(raw)
	if err != nil {
		t.Fatal(err)
	}
	got := analysis.Diagnose(data, true)
	if len(got) != 2 || got[0].Resource != "web" || got[0].ID != "HELM001" || got[1].ID != "HELM002" {
		t.Fatalf("%+v", got)
	}
}

func TestInputLimits(t *testing.T) {
	if _, err := Read("-", strings.NewReader(strings.Repeat("x", limit+1))); !errors.Is(err, tooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := Snapshot(t.Context(), "helm", "-A"); err == nil || !strings.Contains(err.Error(), "namespace") {
		t.Fatalf("namespace was not rejected: %v", err)
	}
}

func FuzzReadLimited(f *testing.F) {
	for _, seed := range [][]byte{nil, []byte("x"), []byte(strings.Repeat("x", limit))} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		t.Helper()
		got, err := readLimited(strings.NewReader(string(input)))
		if len(input) > limit {
			if !errors.Is(err, tooLarge) || got != "" {
				t.Fatalf("oversized input: len=%d err=%v", len(input), err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if got != string(input) {
			t.Fatalf("read changed input: got %q, want %q", got, input)
		}
	})
}
