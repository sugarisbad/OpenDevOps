package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Run a copy of the test binary as kubectl so both Windows and Unix tests
// capture the actual argv (including JSON quoting) without a shell.
func TestMain(m *testing.M) {
	if os.Getenv("OPENDEVOPS_MOCK_SCALE") != "1" {
		// Subprocess tests must never pick up the developer's tool overrides.
		home, err := os.MkdirTemp("", "opendevops-source-")
		if err != nil {
			panic(err)
		}
		for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
			if err := os.Setenv(key, home); err != nil {
				panic(err)
			}
		}
		code := m.Run()
		os.RemoveAll(home)
		os.Exit(code)
	}
	f, err := os.OpenFile("calls.json", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil || json.NewEncoder(f).Encode(os.Args[1:]) != nil || f.Close() != nil {
		os.Exit(2)
	}
	if slices.Equal(os.Args[1:], []string{"version", "--client", "-o", "json"}) {
		fmt.Printf(`{"clientVersion":{"gitVersion":%q}}`, os.Getenv("MOCK_CLIENT_VERSION"))
		os.Exit(0)
	}
	fmt.Println(os.Getenv("MOCK_SCALE_RESPONSE"))
	if os.Getenv("MOCK_SCALE_FAIL") == "1" {
		fmt.Fprintln(os.Stderr, "secret-api-error")
		os.Exit(1)
	}
	os.Exit(0)
}

func mockScaleKubectl(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for _, key := range []string{"PATH", "HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(key, dir)
	}
	t.Setenv("OPENDEVOPS_MOCK_SCALE", "1")
	t.Setenv("MOCK_SCALE_FAIL", "")
	t.Setenv("MOCK_SCALE_RESPONSE", scaleResponse)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	name := "kubectl"
	if runtime.GOOS == "windows" {
		name += ".exe"
		t.Setenv("PATHEXT", ".EXE")
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0700); err != nil {
		t.Fatal(err)
	}
}

func singleScaleCall(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("calls.json")
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(data, &args); err != nil {
		t.Fatalf("expected exactly one kubectl call, got %s", data)
	}
	if err := os.Remove("calls.json"); err != nil {
		t.Fatal(err)
	}
	return args
}

var scaleTarget = ScaleTarget{Context: "dev cluster", Namespace: "team-1", Name: "web.v2"}

const scaleResponse = `{"apiVersion":"autoscaling/v1","kind":"Scale",
	"metadata":{"name":"web.v2","namespace":"team-1","uid":"secret-uid","resourceVersion":"secret-rv"},
	"spec":{"replicas":1},"status":{"replicas":9}}`

func TestScaleGetAndConditionalSet(t *testing.T) {
	mockScaleKubectl(t)
	s := Scaler{}
	before, err := s.Get(t.Context(), scaleTarget)
	if err != nil || before != (ScaleState{"secret-uid", "secret-rv", 1}) {
		t.Fatalf("Get: %+v, %v", before, err)
	}
	want := []string{"get", "deployments.apps", "web.v2", "--subresource=scale", "-o", "json", "--context=dev cluster", "--namespace=team-1"}
	if args := singleScaleCall(t); !slices.Equal(args, want) {
		t.Fatalf("get args: %q", args)
	}

	t.Setenv("MOCK_SCALE_RESPONSE", strings.NewReplacer("secret-rv", "new-rv", `"replicas":1`, `"replicas":100`).Replace(scaleResponse))
	after, err := s.Set(t.Context(), scaleTarget, before, 100)
	if err != nil || after != (ScaleState{"secret-uid", "new-rv", 100}) {
		t.Fatalf("Set: %+v, %v", after, err)
	}
	const patch = `[{"op":"test","path":"/metadata/uid","value":"secret-uid"},` +
		`{"op":"test","path":"/metadata/resourceVersion","value":"secret-rv"},` +
		`{"op":"test","path":"/spec/replicas","value":1},` +
		`{"op":"replace","path":"/spec/replicas","value":100}]`
	want = []string{"patch", "deployments.apps", "web.v2", "--subresource=scale", "--type=json", "-p", patch,
		"-o", "json", "--context=dev cluster", "--namespace=team-1"}
	if args := singleScaleCall(t); !slices.Equal(args, want) {
		t.Fatalf("patch args: %q", args)
	}
}

func TestScaleRejectsInvalidInputsBeforeExecution(t *testing.T) {
	mockScaleKubectl(t)
	s := Scaler{}
	before := ScaleState{"uid", "rv", 2}
	for _, target := range []ScaleTarget{
		{"", "ns", "web"}, {"  ", "ns", "web"}, {"--help", "ns", "web"},
		{"dev\nprod", "ns", "web"}, {"dev\u0085", "ns", "web"},
		{"dev", "", "web"}, {"dev", "-A", "web"}, {"dev", "team.dev", "web"},
		{"dev", "ns", ""}, {"dev", "ns", "--all"}, {"dev", "ns", "web/other"},
		{"dev", "ns", "web..v2"}, {"dev", "ns", strings.Repeat("x", 64)},
		{"dev", "ns", strings.Repeat("abc.", 63) + "ab"},
	} {
		if ValidateScaleTarget(target) == nil {
			t.Errorf("accepted target %+v", target)
		}
		if _, err := s.Get(t.Context(), target); err == nil {
			t.Errorf("Get accepted %+v", target)
		}
		if _, err := s.Set(t.Context(), target, before, 1); err == nil {
			t.Errorf("Set accepted %+v", target)
		}
	}
	for _, tc := range []struct {
		before ScaleState
		count  int
	}{
		{ScaleState{"", "rv", 2}, 1}, {ScaleState{"uid", " ", 2}, 1},
		{ScaleState{"uid", "rv", 0}, 1}, {ScaleState{"uid", "rv", 101}, 1},
		{before, 0}, {before, 101}, {before, 2},
	} {
		if _, err := s.Set(t.Context(), scaleTarget, tc.before, tc.count); err == nil {
			t.Errorf("Set accepted %+v", tc)
		}
	}
	if _, err := os.Stat("calls.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid input reached kubectl")
	}
}

func TestScaleResponseValidation(t *testing.T) {
	mockScaleKubectl(t)
	s := Scaler{}
	for _, count := range []int{0, 101} {
		t.Setenv("MOCK_SCALE_RESPONSE", strings.Replace(scaleResponse, `"replicas":1`, fmt.Sprintf(`"replicas":%d`, count), 1))
		if got, err := s.Get(t.Context(), scaleTarget); err != nil || got.Replicas != count {
			t.Fatalf("read count %d: %+v, %v", count, got, err)
		}
		singleScaleCall(t)
	}
	for _, change := range [][2]string{
		{"autoscaling/v1", "apps/v1"}, {"Scale", "Deployment"}, {"web.v2", "other"}, {"team-1", "other"},
		{"secret-uid", ""}, {"secret-rv", " "}, {`"replicas":1`, ""}, {`"replicas":1`, `"replicas":null`},
		{`"replicas":1`, `"replicas":-1`}, {`"replicas":1`, `"replicas":1.5`}, {"{", "secret-malformed"},
	} {
		t.Setenv("MOCK_SCALE_RESPONSE", strings.Replace(scaleResponse, change[0], change[1], 1))
		got, err := s.Get(t.Context(), scaleTarget)
		checkScaleFailure(t, got, err)
	}
	t.Setenv("MOCK_SCALE_RESPONSE", scaleResponse)
	for _, tc := range []struct {
		before ScaleState
		count  int
	}{
		{ScaleState{"other", "old-rv", 2}, 1},         // Different UID.
		{ScaleState{"secret-uid", "secret-rv", 2}, 1}, // Unchanged version.
		{ScaleState{"secret-uid", "old-rv", 2}, 3},    // Unexpected replicas.
	} {
		got, err := s.Set(t.Context(), scaleTarget, tc.before, tc.count)
		checkScaleFailure(t, got, err)
	}
}

func TestScaleKubectlFailure(t *testing.T) {
	mockScaleKubectl(t)
	t.Setenv("MOCK_SCALE_FAIL", "1")
	s := Scaler{}
	got, err := s.Get(t.Context(), scaleTarget)
	checkScaleFailure(t, got, err)
	got, err = s.Set(t.Context(), scaleTarget, ScaleState{"secret-uid", "old-rv", 2}, 1)
	checkScaleFailure(t, got, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Get(ctx, scaleTarget); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func checkScaleFailure(t *testing.T, got ScaleState, err error) {
	t.Helper()
	if err == nil || got != (ScaleState{}) || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "web.v2") {
		t.Errorf("expected a redacted error and no state, got %+v, %v", got, err)
	}
	singleScaleCall(t)
}
