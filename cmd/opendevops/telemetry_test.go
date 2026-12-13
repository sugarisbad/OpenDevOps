package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const replayEnd = "2026-01-15T12:15:00Z"

func TestTelemetryConfirmationAndPartialFailure(t *testing.T) {
	isolatedConfig(t)
	for _, name := range []string{"PROMETHEUS", "LOKI", "GRAFANA"} {
		t.Setenv("OPENDEVOPS_"+name+"_TOKEN", "isolated-token")
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/api/v1/query_range":
			http.ServeFile(w, r, "../../examples/rollout/prometheus.json")
		case "/loki/api/v1/query_range":
			http.Error(w, "synthetic-private", http.StatusServiceUnavailable)
		case "/api/annotations":
			http.ServeFile(w, r, "../../examples/rollout/grafana.json")
		default:
			t.Error("unexpected telemetry endpoint")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	args := []string{"plan", "--namespace", "staging", "--prometheus", server.URL, "--loki", server.URL,
		"--grafana", server.URL, "--until", replayEnd, "--window", "15m", "--limit", "2"}
	const message = "Check Prometheus, Loki and Grafana"
	out, _ := compatRun(t, append(args, message), "", 0)
	if !strings.Contains(out, "limit: 2") || !strings.Contains(out, replayEnd) || !strings.Contains(out, "namespace: staging") {
		t.Fatal(out)
	}
	compatRun(t, append(args, "--run", message), "no\n", 2)
	if requests.Load() != 0 {
		t.Fatal("sent a request before confirmation")
	}
	out, prompts := compatRun(t, append(args, "--run", "--json", "--ask", "Explain", message), "yes\n", 2)
	var report taskReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || requests.Load() != 3 ||
		len(report.Telemetry) != 2 || !report.Telemetry[0].AtLimit || report.Telemetry[1].Kind != "grafana" ||
		len(report.Findings) != 1 || report.Findings[0].ID != "OBS001" || report.Steps[1].Status != "failed" ||
		!strings.Contains(prompts, "incomplete") || strings.Contains(out+prompts, "synthetic-private") || strings.Contains(out+prompts, "isolated-token") {
		t.Fatal(out, prompts, err)
	}
}

func TestTelemetryScopeRejectedBeforeConfirmation(t *testing.T) {
	isolatedConfig(t)
	for _, flags := range [][]string{
		{}, {"--snapshots", "missing"}, {"--prometheus", "https://private-token@localhost"},
		{"--prometheus", "https://example.org", "--snapshots", "missing", "--until", replayEnd},
		{"--prometheus", "https://example.org", "--window", "90s"},
		{"--prometheus", "https://example.org", "--window", "61m"},
		{"--prometheus", "https://example.org", "--limit", "0"},
		{"--prometheus", "https://example.org", "--limit", "101"},
		{"--prometheus", "https://example.org", "--until", "3000-01-15T12:15:00Z"},
	} {
		args := append([]string{"plan", "--run"}, flags...)
		out, prompts := compatRun(t, append(args, "Check Prometheus https://private-token.example"), "", 2)
		if strings.Contains(prompts, "Type yes") || strings.Contains(out+prompts, "private-token") {
			t.Fatal(out, prompts)
		}
	}
}

func TestTelemetryAgentRedactionAndResume(t *testing.T) {
	path := isolatedConfig(t)
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		for _, private := range []string{"synthetic-private", "staging", "examples", "checkout", replayEnd, "cache warmup", "pod-123"} {
			if strings.Contains(string(body), private) {
				t.Error("leaked scope or telemetry:", private)
			}
		}
		switch calls.Add(1) {
		case 1:
			if !strings.Contains(string(body), `"prometheus"`) || !strings.Contains(string(body), `"grafana"`) {
				t.Error("missing scoped telemetry tools")
			}
			io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"inspect","arguments":{"checks":["pods","events","releases","prometheus","loki","grafana"]}}}]}}]}`)
		case 2:
			if !strings.Contains(string(body), "OBS003") {
				t.Error("missing correlated finding")
			}
			io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"Verify timestamps."}}]}`)
		default:
			t.Error("unexpected model call")
		}
	}))
	defer model.Close()
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
	t.Setenv("OPENDEVOPS_LOCAL_URL", model.URL+"/v1")
	scope := []string{"chat", "--namespace", "staging", "--snapshots", "../../examples/rollout", "--until", replayEnd}
	out, prompts := compatRun(t, append(scope, "--provider", "local", "--save", "--agent", "Investigate the outage"), "yes\n", 0)
	if calls.Load() != 2 || strings.Count(prompts, "Type yes") != 1 || !strings.Contains(out, "Loki error-pattern lines: 2") ||
		!strings.Contains(out, "Grafana annotations: 1") || strings.Contains(out+prompts, "synthetic-private") {
		t.Fatal(out, prompts)
	}
	id := savedID(t, out)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "sessions", id+".json"))
	if err != nil || !strings.Contains(string(data), "OBS003") || strings.Contains(string(data), "synthetic-private") ||
		strings.Contains(string(data), "staging") || strings.Contains(string(data), "checkout") || strings.Contains(string(data), replayEnd) {
		t.Fatal("session did not retain only redacted findings", err)
	}
	out, prompts = compatRun(t, append(scope, "--resume", id, "/rerun"), "yes\n", 0)
	if !strings.Contains(out, "OBS003: 1 -> 1") || strings.Count(prompts, "Type yes") != 1 {
		t.Fatal(out, prompts)
	}
}

func TestTelemetryRussianChatAndEmptyWindow(t *testing.T) {
	isolatedConfig(t)
	args := []string{"chat", "--snapshots", "../../examples/rollout", "--namespace", "staging", "--until", "2026-01-16T12:15:00Z"}
	out, prompts := compatRun(t, append(args, "Проверь Прометей, Локи и Графану"), "yes\n", 0)
	if strings.Count(out, "no matching data") != 3 || strings.Contains(out, "OBS00") || strings.Contains(prompts, "Kubernetes context") {
		t.Fatal(out, prompts)
	}
}
