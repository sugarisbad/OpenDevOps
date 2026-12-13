package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

// Use the CLI test binary as a read-only kubectl fixture on all platforms.
// The scale subresource is simulated separately with version guards below.
func TestMain(m *testing.M) {
	dir := os.Getenv("OPENDEVOPS_TEST_INCIDENT")
	if dir == "" || !strings.EqualFold(strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe"), "kubectl") {
		os.Exit(m.Run())
	}
	if len(os.Args) < 3 || os.Args[1] != "get" || !slices.Contains(os.Args, "--context=lab") || !slices.Contains(os.Args, "--namespace=staging") {
		os.Exit(2)
	}
	_, applied := os.Stat(filepath.Join(dir, "applied"))
	mode := os.Getenv("OPENDEVOPS_TEST_FAILURE")
	if mode == "before" || (mode == "after" && applied == nil) {
		fmt.Fprint(os.Stderr, "private-diagnostic-error")
		os.Exit(2)
	}
	switch os.Args[2] {
	case "pods":
		if applied != nil {
			fmt.Print(`{"items":[{"metadata":{"name":"private-pod","namespace":"staging"},"status":{"containerStatuses":[{"name":"api","state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}}]}`)
			return
		}
	case "events":
	default:
		os.Exit(2)
	}
	fmt.Print(`{"items":[]}`)
}

type incidentCluster struct {
	dir, mode     string
	state         source.ScaleState
	reads, writes int
}

func (c *incidentCluster) Get(_ context.Context, t source.ScaleTarget) (source.ScaleState, error) {
	c.reads++
	if t.Context != "lab" || t.Name != "checkout" || t.Namespace != "staging" {
		return source.ScaleState{}, errors.New("wrong scope")
	}
	if c.mode == "drift" && c.reads == 2 {
		c.state.UID = "replaced"
	}
	if c.mode == "rollback" && c.writes == 1 {
		return source.ScaleState{}, errors.New("private-verification-failure")
	}
	return c.state, nil
}

func (c *incidentCluster) Set(_ context.Context, _ source.ScaleTarget, expected source.ScaleState, n int) (source.ScaleState, error) {
	c.writes++
	if expected != c.state || c.mode == "uncertain" {
		return source.ScaleState{}, errors.New("private-write-error")
	}
	c.state.ResourceVersion = strconv.Itoa(c.writes + 1)
	c.state.Replicas = n
	path := filepath.Join(c.dir, "applied")
	if n == 3 {
		return c.state, os.WriteFile(path, nil, 0600)
	}
	return c.state, os.Remove(path)
}

type incidentInput struct {
	prompt  *bytes.Buffer
	mode    string
	answers int
}

func (i *incidentInput) Read(b []byte) (int, error) {
	i.answers++
	if i.answers == 1 {
		return copy(b, "yes\n"), nil
	}
	match := regexp.MustCompile(`Type approve ([0-9a-f]{64}) to continue: $`).FindStringSubmatch(i.prompt.String())
	if len(match) != 2 || i.answers > 2 {
		return 0, io.EOF
	}
	if i.mode == "decline" {
		return copy(b, "yes\n"), nil
	}
	return copy(b, "approve "+match[1]+"\n"), nil
}

func TestIncidentLifecycle(t *testing.T) {
	dir := t.TempDir()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	name := "kubectl"
	if runtime.GOOS == "windows" {
		name += ".exe"
		t.Setenv("PATHEXT", ".EXE")
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	args := strings.Fields("--context lab --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events --json --run --remediate")
	for _, tc := range []struct {
		mode, status    string
		answers, writes int
	}{
		{"before", "incomplete", 1, 0}, {"drift", "stale", 1, 0}, {"decline", "declined", 2, 0},
		{"uncertain", "write_uncertain", 2, 1}, {"rollback", "rolled_back", 2, 2},
		{"after", "incomplete", 2, 1}, {"success", "verified", 2, 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			isolatedConfig(t)
			c := incidentCluster{dir: t.TempDir(), mode: tc.mode, state: source.ScaleState{UID: "private-uid", ResourceVersion: "1", Replicas: 2}}
			t.Setenv("OPENDEVOPS_TEST_INCIDENT", c.dir)
			t.Setenv("OPENDEVOPS_TEST_FAILURE", tc.mode)
			var out, stderr bytes.Buffer
			in := incidentInput{prompt: &stderr, mode: tc.mode}
			code := runIncident(t.Context(), append(args, "Check Kubernetes"), &in, &out, &stderr, &c)
			var report incidentReport
			want := 2
			if tc.mode == "success" {
				want = 0
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil || code != want || report.Status != tc.status || in.answers != tc.answers || c.writes != tc.writes || strings.Contains(out.String(), "private-") || strings.Contains(out.String(), "checkout") {
				t.Fatalf("exit %d answers %d writes %d report %s prompt %s", code, in.answers, c.writes, out.String(), stderr.String())
			}
			switch tc.mode {
			case "success":
				if report.RuleDelta["POD001"] != -1 || c.state.Replicas != 3 || report.After == nil {
					t.Fatal(out.String())
				}
			case "rollback":
				if c.state.Replicas != 2 || report.After == nil || len(report.RuleDelta) != 0 {
					t.Fatal(out.String())
				}
			case "after":
				if report.Change.Status != "verified" || report.After.Status != "incomplete" || c.state.Replicas != 3 || len(report.RuleDelta) != 0 {
					t.Fatal(out.String())
				}
			default:
				if report.After != nil {
					t.Fatal("follow-up on unconfirmed write")
				}
			}
		})
	}
}

func TestIncidentScope(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	base := strings.Fields("incident --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events --json")
	for _, flags := range []string{"--context lab --remediate", "--snapshots missing --run --remediate", "--context lab --run --remediate --budget 3", "--context lab --run --to 5", "--context lab --snapshots missing", "--context lab --run --engine ansible", "--run", "--context lab --namespace="} {
		args := append(slices.Clone(base), strings.Fields(flags)...)
		out, stderr := compatRun(t, append(args, "Check Kubernetes"), "yes\n", 2)
		if out != "" || strings.Contains(stderr, "Type yes") {
			t.Fatal(flags, out, stderr)
		}
	}
	args := append(slices.Clone(base), "--snapshots", "../../examples/rollout", "--run")
	out, prompt := compatRun(t, append(args, "Проверь Kubernetes"), "no\n", 2)
	if out != "" || !strings.Contains(prompt, "cancelled before collection") {
		t.Fatal(out, prompt)
	}
	out, _ = compatRun(t, append(args, "--deployment", "other", "Check Kubernetes"), "yes\n", 2)
	if !strings.Contains(out, "incomplete") || strings.Contains(out, "observed") {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Dir(cfg)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected audit or config access")
	}
}
