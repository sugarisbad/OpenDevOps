package advisor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

func TestLocalToolsTurns(t *testing.T) {
	const key = "sk-private-cloud-key"
	t.Setenv("OPENAI_API_KEY", key)
	const question = "Why is the rollout stuck?"
	const observed = question + "\nObservations: pods: 2 findings, events: 0 findings"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPost || r.RequestURI != "/v1/chat/completions" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected local tool request")
			return
		}
		if r.Header.Values("Authorization") != nil || r.Header.Values("Proxy-Authorization") != nil || strings.Contains(string(body), key) {
			t.Error("sent credentials to a local model")
		}
		var req struct {
			Model     string
			Stream    *bool
			MaxTokens int `json:"max_tokens"`
			Messages  []map[string]string
			Tools     json.RawMessage
			Parallel  *bool `json:"parallel_tool_calls"`
		}
		if json.Unmarshal(body, &req) != nil || req.Model != "org/model:7b" || req.Stream == nil || *req.Stream || req.MaxTokens != 900 {
			t.Error("unexpected chat parameters")
			return
		}
		if len(req.Messages) != 2 || !reflect.DeepEqual(req.Messages[0], map[string]string{"role": "system", "content": toolInstructions}) || req.Messages[1]["role"] != "user" {
			t.Error("expected only the system instructions and current input")
			return
		}
		switch req.Messages[1]["content"] {
		case question:
			var tools []struct {
				Type     string
				Function struct {
					Name, Description string
					Strict            bool
					Parameters        json.RawMessage
				}
			}
			schema, err := json.Marshal(inspectParameters([]planner.Kind{planner.Pods, planner.Events}))
			if err != nil || req.Parallel == nil || *req.Parallel || json.Unmarshal(req.Tools, &tools) != nil || len(tools) != 1 ||
				tools[0].Type != "function" || tools[0].Function.Name != "inspect" || tools[0].Function.Description != inspectDescription ||
				!tools[0].Function.Strict || string(tools[0].Function.Parameters) != string(schema) {
				t.Error("expected only the strict inspect function")
			}
			io.WriteString(w, `{"model":"served:7b","choices":[{"finish_reason":"tool_calls",
				"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function",
				"function":{"name":"inspect","arguments":"{\"checks\":[\"pods\",\"events\"]}"}}]}}],
				"usage":{"prompt_tokens":125,"completion_tokens":12}}`)
		case observed:
			if req.Tools != nil || req.Parallel != nil {
				t.Error("advertised tools on the final turn")
			}
			io.WriteString(w, `{"model":"bad\nid","choices":[{"finish_reason":"stop",
				"message":{"role":"assistant","content":"  Check pod readiness.\n"}}],
				"usage":{"prompt_tokens":152,"completion_tokens":6}}`)
		default:
			t.Error("unexpected local tool input")
		}
	}))
	defer server.Close()

	decide := LocalTools(server.URL+"/v1/", "org/model:7b")
	got, err := decide(t.Context(), question, []planner.Kind{planner.Pods, planner.Events}, false)
	if err != nil || !slices.Equal(got.Checks, []planner.Kind{planner.Pods, planner.Events}) ||
		got.Advice != (Advice{Model: "served:7b", InputTokens: 125, OutputTokens: 12}) {
		t.Fatalf("inspect: %+v, %v", got, err)
	}
	got, err = decide(t.Context(), observed, nil, false)
	if err != nil || len(got.Checks) != 0 ||
		got.Advice != (Advice{Model: "org/model:7b", Text: "Check pod readiness.", InputTokens: 152, OutputTokens: 6}) {
		t.Fatalf("answer: %+v, %v", got, err)
	}
}

func TestLocalToolsStop(t *testing.T) {
	for _, tc := range []struct {
		name    string
		message string
		want    Decision
	}{
		{"direct answer", `{"content":"No check needed."}`, Decision{Advice: Advice{Model: "local", Text: "No check needed."}}},
		{"object arguments", `{"content":"","tool_calls":[{"type":"function","function":{"name":"inspect","arguments":{"checks":["git"]}}}]}`,
			Decision{Checks: []planner.Kind{planner.Git}, Advice: Advice{Model: "local"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":`+tc.message+`}],"usage":{"prompt_tokens":-1}}`)
			}))
			defer server.Close()
			got, err := LocalTools(server.URL+"/v1", "local")(t.Context(), "input", planner.Kinds(), false)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("decision: %+v, %v", got, err)
			}
		})
	}
}

func TestLocalToolsRejectsInvalidDecisions(t *testing.T) {
	const call = `{"type":"function","function":{"name":"inspect","arguments":{"checks":["git"]}}}`
	const choice = `{"finish_reason":"stop","message":{"role":"assistant","content":null,"tool_calls":[` + call + `]}}`
	const valid = `{"choices":[` + choice + `]}`
	for _, tc := range []struct {
		name  string
		body  string
		final bool
	}{
		{"final call", valid, true},
		{"wrong role", strings.Replace(valid, "assistant", "user", 1), false},
		{"unknown function", strings.Replace(valid, "inspect", "private", 1), false},
		{"wrong type", strings.Replace(valid, "function", "private", 1), false},
		{"parallel", strings.Replace(valid, call, call+","+call, 1), false},
		{"multiple choices", `{"choices":[` + choice + `,` + choice + `]}`, false},
		{"mixed", strings.Replace(valid, "null", `"private"`, 1), false},
		{"extra argument", strings.Replace(valid, `"checks"`, `"path":"private","checks"`, 1), false},
		{"duplicate property", strings.Replace(valid, `"checks"`, `"checks":["pods"],"checks"`, 1), false},
		{"malformed arguments", strings.Replace(valid, `{"checks":["git"]}`, `"{private"`, 1), false},
		{"missing function", strings.Replace(valid, call, `{}`, 1), false},
		{"truncated call", strings.Replace(valid, "stop", "length", 1), false},
		{"missing call", `{"choices":[{"finish_reason":"tool_calls","message":{"content":"private"}}]}`, false},
		{"legacy call", `{"choices":[{"finish_reason":"stop","message":{"content":"private","function_call":{}}}]}`, true},
		{"blank answer", `{"choices":[{"finish_reason":"stop","message":{"content":" \n"}}]}`, true},
		{"truncated answer", `{"choices":[{"finish_reason":"length","message":{"content":"private"}}]}`, true},
		{"error envelope", `{"error":"private","choices":[` + choice + `]}`, false},
		{"invalid JSON", valid + `private`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			available := planner.Kinds()
			if tc.final {
				available = nil
			}
			got, err := LocalTools(server.URL+"/v1", "local")(t.Context(), "private", available, false)
			if err == nil || strings.Contains(err.Error(), "private") || !reflect.DeepEqual(got, Decision{}) {
				t.Fatalf("unexpected result: %+v, %v", got, err)
			}
		})
	}
}

func TestLocalToolsBeforeRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected request")
	}))
	defer server.Close()
	root := server.URL + "/v1"
	if _, err := LocalTools(root, "sk-private")(t.Context(), "input", planner.Kinds(), false); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatalf("invalid model: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := LocalTools(root, "local")(ctx, "input", planner.Kinds(), false); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
