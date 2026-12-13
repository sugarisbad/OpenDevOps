package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"github.com/zalando/go-keyring"
)

func TestConnectionTokensAndOrigins(t *testing.T) {
	path := isolatedConfig(t)
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	var out bytes.Buffer
	const fake = "private-test-token"
	secrets := 0
	w := wizard{in: bufio.NewReader(strings.NewReader("grafana,loki,prometheus,github\nhttps://grafana.example/\nn\nhttps://logs.example\nn\nhttps://metrics.example\nn\nn\n\n")), out: &out, secret: func() ([]byte, error) { secrets++; return []byte(fake), nil }}
	if err := w.configure(t.Context(), config.Settings{}, path); err != nil || secrets != 4 {
		t.Fatal(err, secrets)
	}
	if err := setup(t.Context(), []string{"--status"}, false, nil, &out, &out); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte(fake)) || strings.Contains(out.String(), fake) || !strings.Contains(out.String(), "https://grafana.example") {
		t.Fatal("unsafe connection output")
	}
	for _, test := range []struct{ kind, origin string }{
		{"grafana", "https://grafana.example/"}, {"prometheus", "https://metrics.example"}, {"loki", "https://logs.example"}, {"github", "https://api.github.com"},
	} {
		token, err := config.ServiceToken(test.kind, test.origin)
		if err != nil || token != fake {
			t.Fatal("missing service token", test.kind)
		}
		if token, err := config.ServiceToken(test.kind, "https://other.example"); err != nil || token != "" {
			t.Fatal("sent a token to the wrong origin")
		}
	}
	t.Setenv("OPENDEVOPS_LOKI_TOKEN", "env")
	if token, _ := config.ServiceToken("loki", "https://logs.example"); token != "env" {
		t.Fatal("environment did not take precedence")
	}
	old, _, _ := config.Load(path)
	if err := setup(t.Context(), []string{"--forget", "grafana"}, false, nil, &out, &out); err != nil {
		t.Fatal(err)
	}
	if token, err := config.ServiceToken("grafana", "https://grafana.example"); err != nil || token != "" {
		t.Fatal("token still configured")
	}
	if err := old.Save(path); err != nil {
		t.Fatal(err)
	}
	if token, err := config.ServiceToken("grafana", "https://grafana.example"); err == nil || token != "" {
		t.Fatal("token still in keyring")
	}
	// Rebinding the config marker must not rebind the secret in the keyring.
	old.Connections.Prometheus.Origin = "https://other.example"
	if err := old.Save(path); err != nil {
		t.Fatal(err)
	}
	if token, err := config.ServiceToken("prometheus", "https://other.example"); err == nil || token != "" {
		t.Fatal("stored secret moved with settings file")
	}
}

func TestConnectionValidation(t *testing.T) {
	path := isolatedConfig(t)
	keyring.MockInitWithError(errors.New("secret-keyring-detail"))
	t.Cleanup(keyring.MockInit)
	var out bytes.Buffer
	calls := 0
	w := wizard{in: bufio.NewReader(strings.NewReader("grafana\nhttps://user:password@other.example\nloki\nhttps://logs.example\nkubernetes\nrelative\nlab\nstaging\n\n")), out: &out, secret: func() ([]byte, error) { calls++; return []byte("secret-token"), nil }}
	if err := w.configure(t.Context(), config.Settings{}, path); err != nil {
		t.Fatal(err)
	}
	c, _, err := config.Load(path)
	if err != nil || calls != 1 || c.Connections != (config.Connections{}) || strings.Contains(out.String(), "secret-") || strings.Contains(out.String(), "user:password") {
		t.Fatal("invalid field or keyring failure leaked data")
	}
	for _, args := range [][]string{{"--connections"}, {"--install"}, {"--forget", "unknown"}} {
		if setup(t.Context(), args, false, strings.NewReader("yes\n"), &out, &out) == nil {
			t.Fatal("noninteractive setup", args)
		}
	}
}

func TestSavedConnectionScopes(t *testing.T) {
	path := isolatedConfig(t)
	root := t.TempDir()
	key := filepath.Join(root, "id test")
	known := filepath.Join(root, "known hosts")
	for _, p := range []string{key, known} {
		if err := os.WriteFile(p, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	answers := []string{
		"kubernetes,docker,ssh,local",
		"", "lab", "staging", "n",
		"work", "n",
		"host.example.org", "reader", "2222", known, key, "app.service", "n",
		"http://127.0.0.1:8080/v1", "test-model", "n",
		"aws,gcp,azure,yandex,selectel,vk",
		"team", "us-east-1", "login",
		"my-project", "asia-southeast1-a", "n",
		"11111111-2222-3333-4444-555555555555", "lab", "n",
		"team", "b1g0123456789abcdef0", "n",
		"sel", "ru-3", "n", "vk", "RegionOne", "n",
		"grafana", "https://grafana.example", "n", "", "",
	}
	var log bytes.Buffer
	var calls []string
	w := wizard{in: bufio.NewReader(strings.NewReader(strings.Join(answers, "\n"))), out: &log, secret: func() ([]byte, error) { return nil, nil }, access: func(_ context.Context, s string, scope source.CloudScope) error {
		calls = append(calls, s+":"+scope.Account)
		return nil
	}}
	if err := w.configure(t.Context(), config.Settings{}, path); err != nil || len(calls) != 1 || calls[0] != "aws:team" {
		t.Fatal(err, calls, log.String())
	}
	cfg, _, err := config.Load(path)
	if err != nil || cfg.Provider != "local" || cfg.LocalModel != "test-model" {
		t.Fatal("local provider")
	}
	for _, tc := range []struct{ q, fragment string }{
		{"Check Kubernetes", "lab"}, {"Check Docker", "work"}, {"Check Grafana", "grafana.example"}, {"Check Linux", "host.example.org:2222"}, {"Check VMs", "RegionOne"},
	} {
		out, _ := compatRun(t, []string{"plan", "--saved", tc.q}, "", 0)
		if !strings.Contains(out, tc.fragment) {
			t.Fatal(out)
		}
	}
	out, _ := compatRun(t, []string{"plan", "--saved", "--grafana", "https://override.example", "--namespace", "other", "Check Grafana"}, "", 0)
	if !strings.Contains(out, "override.example") || !strings.Contains(out, "namespace: other") {
		t.Fatal(out)
	}
	compatRun(t, []string{"plan", "--saved", "--ssh-host", "other.example", "Check Linux"}, "", 2)
	compatRun(t, []string{"plan", "--saved", "--aws-region", "eu-west-1", "Check AWS"}, "", 2)
	compatRun(t, []string{"plan", "Check Grafana"}, "", 2)
	for _, flag := range []string{"--snapshots", "--linux-snapshots", "--cloud-snapshots"} {
		compatRun(t, []string{"chat", "--provider", "offline", "--saved", flag, root, "Check Grafana"}, "", 2)
	}
	_, preview := compatRun(t, []string{"chat", "--saved", "--provider", "offline", "Проверь графану"}, "no\n", 2)
	if !strings.Contains(preview, "grafana.example") {
		t.Fatal(preview)
	}
	compatRun(t, []string{"team", "--saved", "--allow", "grafana", "Check Grafana"}, "", 0)
	workspace, _ := compatRun(t, []string{"team", "--saved", "--allow", "docker", "Check Docker"}, "", 0)
	if !strings.Contains(workspace, "Docker context work") {
		t.Fatal(workspace)
	}
	jsonOut, _ := compatRun(t, []string{"incident", "--saved", "--json", "--deployment", "checkout", "--from", "2", "--to", "3", "--allow", "pods,events", "Check Kubernetes"}, "", 0)
	if !json.Valid([]byte(jsonOut)) || !strings.Contains(jsonOut, "preview") {
		t.Fatal(jsonOut)
	}
}

func TestSetupNoImplicitLogin(t *testing.T) {
	path := isolatedConfig(t)
	w := wizard{in: bufio.NewReader(strings.NewReader("docker\nwork\n\n\n")), out: io.Discard}
	if err := w.configure(t.Context(), config.Settings{}, path); err != nil {
		t.Fatal(err)
	}
}

func TestSavedGrafanaCheckAndOverride(t *testing.T) {
	path := isolatedConfig(t)
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	var out bytes.Buffer
	headers := make(chan string, 3)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/annotations" || r.URL.Query().Get("tags") != "namespace:default" {
			t.Error("wrong Grafana query")
		}
		headers <- r.Header.Get("Authorization")
		io.WriteString(w, "[]")
	})
	first := httptest.NewServer(handler)
	defer first.Close()
	second := httptest.NewServer(handler)
	defer second.Close()
	w := wizard{in: bufio.NewReader(strings.NewReader("grafana\n" + first.URL + "\nyes\n\n")), out: &out, secret: func() ([]byte, error) { return []byte("only-for-first"), nil }}
	if err := w.configure(t.Context(), config.Settings{}, path); err != nil || !strings.Contains(out.String(), "Completed: grafana") {
		t.Fatal(err, out.String())
	}
	compatRun(t, []string{"plan", "--saved", "--run", "Check Grafana"}, "yes\n", 0)
	compatRun(t, []string{"plan", "--saved", "--grafana", second.URL, "--run", "Check Grafana"}, "yes\n", 0)
	if len(headers) != 3 || <-headers != "Bearer only-for-first" || <-headers != "Bearer only-for-first" || <-headers != "" {
		t.Fatal("incorrect token scope")
	}
}
