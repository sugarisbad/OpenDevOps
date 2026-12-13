package main

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/session"
)

func runSettingsAction(t *testing.T, c *chat, action, input string, wantErr bool) (string, string) {
	t.Helper()
	var out, prompts strings.Builder
	c.reader = bufio.NewReader(strings.NewReader(input))
	c.out, c.prompts = &out, &prompts
	err := c.settingsAction(t.Context(), action)
	if (err != nil) != wantErr {
		t.Fatalf("%s: err=%v, output=%s, prompts=%s", action, err, &out, &prompts)
	}
	if err != nil {
		prompts.WriteString(err.Error())
	}
	return out.String(), prompts.String()
}

func TestChatSettingsProvider(t *testing.T) {
	path := isolatedConfig(t)
	const secret = "sk-test-only-not-a-real-credential"
	t.Setenv("OPENAI_API_KEY", secret)
	c := &chat{provider: "offline"}
	const local = "local\nhttp://localhost:1234/v1\n"
	for _, input := range []string{
		"openai\nno\n", "local\n\n", local + "\n", local + "test:7b\nno\n",
		secret + "\nyes\n", "local\nhttp://" + secret + "@localhost:1234/v1\n", local + secret + "\nyes\n",
	} {
		out, prompts := runSettingsAction(t, c, "provider", input, true)
		if strings.Contains(out+prompts, secret) {
			t.Fatal("echoed a credential")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("invalid or cancelled input wrote preferences")
		}
	}
	for _, provider := range []string{"local", "openai", "offline"} {
		input := provider + "\n"
		if provider == "local" {
			input = local + "test:7b\n"
		}
		out, prompts := runSettingsAction(t, c, "provider", input+"yes\n", false)
		cfg, ok, err := config.Load(path)
		if err != nil || !ok || cfg.Provider != provider || cfg.LocalModel != "test:7b" || cfg.LocalURL != "http://localhost:1234/v1" || cfg.KeyStored {
			t.Fatal("wrong saved preferences", err)
		}
		if c.provider != "offline" || !strings.Contains(prompts, "future chats") || strings.Contains(out+prompts, secret) {
			t.Fatal("unexpected provider change or unsafe output")
		}
	}
	out, _ := runSettingsAction(t, c, "settings", "no\n", true)
	if out != "" {
		t.Fatal("showed settings without approval")
	}
	out, prompts := runSettingsAction(t, c, "settings", "yes\n", false)
	if !strings.Contains(out, "OPENAI_API_KEY") || !strings.Contains(out, "separate terminal") || strings.Contains(out+prompts, secret) {
		t.Fatal("missing or unsafe setup status")
	}
}

type chatMetadataTransport func(*http.Request) (*http.Response, error)

func (fn chatMetadataTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestChatSettingsMetadataUsesChatProvider(t *testing.T) {
	isolatedConfig(t)
	const secret = "test-key-not-for-local"
	t.Setenv("OPENAI_API_KEY", secret)
	t.Setenv("OPENDEVOPS_PROVIDER", "openai")
	t.Setenv("OPENDEVOPS_MODEL", "test-cloud")
	var local, cloud atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local.Add(1)
		if r.Method != "GET" || r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "" {
			t.Error("expected unauthenticated local metadata request")
		}
		io.WriteString(w, `{"data":[{"id":"test:7b"}]}`)
	}))
	defer server.Close()
	t.Setenv("OPENDEVOPS_LOCAL_URL", server.URL+"/v1")
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test:7b")
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = chatMetadataTransport(func(r *http.Request) (*http.Response, error) {
		cloud.Add(1)
		if r.Method != "GET" || r.URL.String() != "https://api.openai.com/v1/models/test-cloud" || r.Body != nil || r.Header.Get("Authorization") != "Bearer "+secret {
			return nil, errors.New("unexpected cloud request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"test-cloud"}`))}, nil
	})
	compatRun(t, []string{"chat", "--provider", "offline", "Check model API"}, "yes\n", 2)
	c := &chat{provider: "local"}
	runSettingsAction(t, c, "models", "no\n", true)
	runSettingsAction(t, c, "check-api", "no\n", true)
	if local.Load() != 0 || cloud.Load() != 0 {
		t.Fatal("contacted a provider without consent")
	}
	out, prompts := compatRun(t, []string{"chat", "--provider", "local"}, "List models\nyes\nCheck model API\nyes\n/exit\n", 0)
	if strings.Count(out, "test:7b") != 2 || strings.Contains(out+prompts, secret) {
		t.Fatal("missing or unsafe local metadata")
	}
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "missing")
	runSettingsAction(t, c, "check-api", "yes\n", true)
	c.provider = "openai"
	t.Setenv("OPENDEVOPS_PROVIDER", "local")
	runSettingsAction(t, c, "check-api", "no\n", true)
	if local.Load() != 3 || cloud.Load() != 0 {
		t.Fatal("unexpected metadata requests or cloud fallback")
	}
	out, prompts = runSettingsAction(t, c, "check-api", "yes\n", false)
	if cloud.Load() != 1 || !strings.Contains(out, "OpenAI model metadata") || strings.Contains(out+prompts, secret) {
		t.Fatal("unexpected cloud metadata check")
	}
}

func TestChatSettingsSessions(t *testing.T) {
	isolatedConfig(t)
	c := &chat{opts: planner.Options{Snapshots: "../../examples/rollout", Namespace: "staging"}}
	c.ttl = session.DefaultTTL
	c.remember([]planner.Step{{Kind: planner.Releases}}, nil)
	runSettingsAction(t, c, "save", "no\n", true)
	runSettingsAction(t, c, "clear", "no\n", true)
	runSettingsAction(t, c, "resume", "0000000000000000\nyes\n", true)
	if !c.dirty || len(c.history) != 1 {
		t.Fatal("lost unsaved history")
	}
	out, _ := runSettingsAction(t, c, "save", "yes\n", false)
	id := savedID(t, out)
	runSettingsAction(t, c, "clear", "yes\n", false)
	if len(c.history) != 0 || c.summary != "" || c.ttl != session.DefaultTTL {
		t.Fatal("unexpected chat memory after clear")
	}
	for _, action := range []string{"sessions", "show-session", "delete-session", "resume", "prune-sessions"} {
		input := "no\n"
		if action == "show-session" || action == "delete-session" || action == "resume" {
			input = id + "\n" + input
		}
		out, _ := runSettingsAction(t, c, action, input, true)
		if out != "" || len(c.history) != 0 {
			t.Fatal("unapproved session operation:", action)
		}
	}
	_, prompts := runSettingsAction(t, c, "delete-session", "../private-value\nyes\n", true)
	if strings.Contains(prompts, "private-value") {
		t.Fatal("echoed invalid session ID")
	}
	runSettingsAction(t, c, "prune-sessions", "yes\n", false)
	out, _ = runSettingsAction(t, c, "sessions", "yes\n", false)
	if !strings.Contains(out, id) {
		t.Fatal("missing active session")
	}
	out, _ = runSettingsAction(t, c, "show-session", id+"\nyes\n", false)
	if !strings.Contains(out, "Investigation history") || len(c.history) != 0 {
		t.Fatal("expected read-only session display")
	}
	runSettingsAction(t, c, "resume", id+"\nyes\n", false)
	if !c.historical || len(c.history) != 1 {
		t.Fatal("missing historical context")
	}
	runSettingsAction(t, c, "rerun", "no\n", true)
	out, _ = runSettingsAction(t, c, "rerun", "yes\n", false)
	if !strings.Contains(out, "HELM001: 0 -> 1") || len(c.history) != 2 {
		t.Fatal(out)
	}
	out, _ = runSettingsAction(t, c, "history", "yes\n", false)
	if !strings.Contains(out, "HELM001 x1") {
		t.Fatal(out)
	}
	runSettingsAction(t, c, "delete-session", id+"\nyes\n", false)
	out, _ = runSettingsAction(t, c, "sessions", "yes\n", false)
	if !strings.Contains(out, "No active saved sessions") {
		t.Fatal(out)
	}
}

func TestChatSettingsInstructions(t *testing.T) {
	for action, expected := range map[string]string{"version": version, "help": chatHelp, "mcp": "opendevops mcp --serve --allow"} {
		out, prompts := runSettingsAction(t, &chat{}, action, "", false)
		if !strings.Contains(out, expected) || prompts != "" {
			t.Fatal(action, out, prompts)
		}
	}
	runSettingsAction(t, &chat{}, "setup --remove-key", "yes\n", true)
}
