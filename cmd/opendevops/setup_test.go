package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/zalando/go-keyring"
)

func isolatedConfig(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(name, root)
	}
	t.Setenv("OPENAI_API_KEY", "")
	for _, name := range []string{"OPENDEVOPS_PROVIDER", "OPENDEVOPS_LOCAL_URL", "OPENDEVOPS_LOCAL_MODEL", "OPENDEVOPS_MODEL", "OPENDEVOPS_LOKI_TOKEN", "OPENDEVOPS_GRAFANA_TOKEN", "OPENDEVOPS_PROMETHEUS_TOKEN", "GH_TOKEN"} {
		t.Setenv(name, "")
	}
	t.Setenv("CI", "")
	path, err := config.Path()
	if err != nil || !strings.HasPrefix(path, root) {
		t.Fatal("could not isolate configuration")
	}
	return path
}

func TestWizardPersistsDefaultsAndHidesKey(t *testing.T) {
	path := isolatedConfig(t)
	keyring.MockInit()
	const fake = "sk-test-only-not-a-real-credential"
	var out bytes.Buffer
	var login string
	w := wizard{
		in: bufio.NewReader(strings.NewReader("openai\n\nn\nn\naws\n--bad\n\naws,gcp\nteam\n\nconfigure\nsample-project\n\nn\n\n")), out: &out,
		secret: func() ([]byte, error) { return []byte(fake), nil },
		login: func(_ context.Context, provider string, s config.Settings) error {
			login += provider
			if s.AWSProfile != "team" {
				t.Fatal("login received incorrect profile")
			}
			return nil
		},
	}
	if err := w.configure(t.Context(), config.Settings{}, path); err != nil {
		t.Fatal(err)
	}
	s, exists, err := config.Load(path)
	if !exists || err != nil || !s.KeyStored || s.AWSProfile != "team" || s.GCPProject != "sample-project" || login != "aws" {
		t.Fatalf("saved defaults: %+v, %v", s, err)
	}
	if got, err := s.OpenAIKey(); err != nil || got != fake {
		t.Fatal("stored key was not resolved")
	}
	if code := run(t.Context(), []string{"setup", "--status"}, strings.NewReader(""), &out, &out); code != 0 {
		t.Fatal("status failed")
	}
	if strings.Contains(out.String(), fake) || !strings.Contains(out.String(), "OS credential store") {
		t.Fatal("unsafe or missing key status")
	}
	if code := run(t.Context(), []string{"setup", "--remove-key"}, strings.NewReader(""), &out, &out); code != 0 {
		t.Fatal("remove failed")
	}
	if _, err := s.OpenAIKey(); err == nil {
		t.Fatal("key still available after removal")
	}
	c, _, _ := config.Load(path)
	if c.KeyStored || c.AWSProfile != "team" || c.GCPProject != "sample-project" {
		t.Fatal("removal affected unrelated settings")
	}
}

func TestWizardSkipAndReconfigure(t *testing.T) {
	path := isolatedConfig(t)
	var out bytes.Buffer
	w := wizard{in: bufio.NewReader(strings.NewReader("\n\n")), out: &out, secret: func() ([]byte, error) { return nil, nil }}
	if err := w.configure(t.Context(), config.Settings{}, path); err != nil {
		t.Fatal(err)
	}
	if s, ok, err := config.Load(path); err != nil || !ok || s != (config.Settings{SetupComplete: true}) {
		t.Fatal("empty setup must still finish")
	}
	if err := setup(t.Context(), nil, true, nil, &out, &out); err != nil {
		t.Fatal("automatic wizard ran twice")
	}
	t.Setenv("OPENAI_API_KEY", "private-override")
	w.secret = func() ([]byte, error) { t.Fatal("wizard asked to store environment key"); return nil, nil }
	w.in = bufio.NewReader(strings.NewReader("openai\n\nn\nn\n\n"))
	if err := w.configure(t.Context(), config.Settings{AWSProfile: "team", GCPProject: "sample-project"}, path); err != nil {
		t.Fatal(err)
	}
	if err := setup(t.Context(), []string{"--forget", "aws"}, false, nil, &out, &out); err != nil {
		t.Fatal(err)
	}
	s, _, err := config.Load(path)
	if err != nil || s.AWSProfile != "" || s.GCPProject != "sample-project" || strings.Contains(out.String(), "private-override") {
		t.Fatal("unexpected saved settings or leaked override")
	}
}

func TestAutomaticSetupExclusions(t *testing.T) {
	path := isolatedConfig(t)
	if !automaticSetup(nil) || !automaticSetup([]string{"review"}) {
		t.Fatal("first launch should offer setup")
	}
	for _, args := range [][]string{{"--help"}, {"version"}, {"plan", "check git"}, {"review", "--json"}, {"diagnose", "-h"}, {"review", "--fail-on-finding"}} {
		if automaticSetup(args) {
			t.Fatalf("unexpected setup for %v", args)
		}
	}
	t.Setenv("CI", "true")
	if automaticSetup(nil) {
		t.Fatal("CI should not prompt")
	}
	var out bytes.Buffer
	if code := run(t.Context(), []string{"setup"}, strings.NewReader("piped\n"), &out, &out); code != 2 {
		t.Fatal("accepted piped secret input")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("noninteractive invocation wrote config")
	}
}
