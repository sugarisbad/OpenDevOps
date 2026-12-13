package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/zalando/go-keyring"
)

func TestOfflineConversation(t *testing.T) {
	path := isolatedConfig(t)
	t.Setenv("OPENAI_API_KEY", "not-consent-to-chat")
	t.Setenv("PATH", t.TempDir())
	out, prompts := compatRun(t, []string{"проверь контейнеры"}, "no\n", 2)
	if out != "" || !strings.Contains(prompts, "[planned] docker") || !strings.Contains(prompts, "cancelled") {
		t.Fatal(out, prompts)
	}
	args := []string{"chat", "--namespace", "staging", "--snapshots", "../../examples/rollout"}
	out, prompts = compatRun(t, args, "почему упал деплой\nno\nCheck the rollout\nyes\n/exit\n", 0)
	if strings.Count(out, "revision 12 (failed)") != 1 || strings.Count(prompts, "Type yes") != 2 {
		t.Fatal(out, prompts)
	}
	out, prompts = compatRun(t, []string{"Check Terraform in private.json"}, "../../examples/terraform.json\nyes\n", 0)
	if !strings.Contains(out, "1 replace") || strings.Contains(out+prompts, "private.json") {
		t.Fatal("inferred a path from the request:", out, prompts)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("chat persisted settings or history")
	}
}

func TestLocalConversation(t *testing.T) {
	path := isolatedConfig(t)
	keyring.MockInitWithError(fmt.Errorf("keyring unavailable"))
	t.Cleanup(keyring.MockInit)
	t.Setenv("OPENAI_API_KEY", "private-override")
	if err := (config.Settings{AWSProfile: "private-profile", KeyStored: true}).Save(path); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected authorization")
		}
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"test:7b"}]}`)
			return
		}
		data, _ := io.ReadAll(r.Body)
		for _, private := range []string{"private", "staging", "checkout", "examples", "BackOff", "revision 12"} {
			if strings.Contains(string(data), private) {
				t.Error("private input sent to the model:", private)
			}
		}
		n := requests.Add(1)
		text := "Inspect memory limits."
		switch n {
		case 1:
			if !strings.Contains(string(data), "Investigate the outage") {
				t.Error("missing user message")
			}
			text = `["events","pods","releases"]`
		case 2, 4:
			if !strings.Contains(string(data), "POD003") {
				t.Error("missing aggregate findings")
			}
		case 3:
			text = `[]`
		case 5:
			if strings.Contains(string(data), "POD003") {
				t.Error("clear did not forget prior findings")
			}
		case 6:
			if !strings.Contains(string(data), "POD002") {
				t.Error("missing diagnostic counts")
			}
		}
		fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, text)
	}))
	defer server.Close()
	compatRun(t, []string{"setup", "--provider", "local", "--url", server.URL + "/v1", "--model", "test:7b"}, "", 0)
	compatRun(t, []string{"setup", "--provider", "local", "--url", "http://example.org:8080/v1"}, "", 2)
	for _, args := range [][]string{{"models"}, {"check-api"}, {"setup", "--status"}} {
		out, _ := compatRun(t, args, "", 0)
		if !strings.Contains(out, "test:7b") || strings.Contains(out, "private-override") {
			t.Fatal("incorrect local model or key isolation")
		}
	}
	out, prompts := compatRun(t, []string{"chat", "--snapshots", "../../examples/rollout", "--namespace", "staging"},
		"Investigate the outage\nyes\nWhy?\n/clear\n/ask What now?\n/exit\n", 0)
	if !strings.Contains(out, "checkout-76bc6") || strings.Count(out, "Inspect memory limits.") != 3 || strings.Count(prompts, "Type yes") != 1 {
		t.Fatal(out, prompts)
	}
	out, _ = compatRun(t, []string{"diagnose", "--file", "-", "--ask", "What next?", "--json"}, "private-workload ImagePullBackOff\n", 0)
	var report report
	if json.Unmarshal([]byte(out), &report) != nil || report.Advice == nil || report.Advice.Model != "test:7b" || requests.Load() != 6 {
		t.Fatal(out)
	}
}

func TestChatRejectsUntrustedSelections(t *testing.T) {
	isolatedConfig(t)
	for _, selection := range []string{
		`["docker","change"]`, `["git","pods --context prod"]`, `{"cmd":"run"}`, `null`, `["terraform",null]`, `["pods"] trailing`,
	} {
		t.Run(selection, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, selection)
			}))
			defer s.Close()
			t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
			t.Setenv("OPENDEVOPS_LOCAL_URL", s.URL+"/v1")
			out, prompts := compatRun(t, []string{"chat", "--provider", "local", "Check my service"}, "yes\n", 2)
			if out != "" || strings.Contains(prompts, "Type yes") || strings.Contains(prompts, "blank cancels") {
				t.Fatal(out, prompts)
			}
		})
	}
}

func TestChatStopsOnInterrupt(t *testing.T) {
	isolatedConfig(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	in, w := io.Pipe()
	defer w.Close()
	defer in.Close()
	if run(ctx, []string{"chat"}, in, io.Discard, io.Discard) != 2 {
		t.Fatal("ignored interrupt")
	}
}
