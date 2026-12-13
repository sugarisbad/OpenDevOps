package advisor

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

const (
	openAIInspectCall = `{"type":"function_call","status":"completed","name":"inspect","arguments":"{\"checks\":[\"pods\",\"events\"]}"}`
	openAITextMessage = `{"type":"message","role":"assistant","content":[{"type":"output_text","text":" Check events. "}]}`
)

func TestOpenAIToolsIndependentTurns(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	const question = "What failed?"
	const observations = "What failed?\nObservations: POD001=2"
	turn := 0
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.String() != "https://api.openai.com/v1/responses" ||
			req.Header.Get("Authorization") != "Bearer test-key" || req.Header.Get("Content-Type") != "application/json" {
			t.Fatal("expected an authenticated Responses request")
		}
		if deadline, ok := req.Context().Deadline(); !ok || time.Until(deadline) > time.Minute {
			t.Fatal("missing request timeout")
		}
		body, err := io.ReadAll(req.Body)
		var payload map[string]any
		if err != nil || json.Unmarshal(body, &payload) != nil || strings.Contains(string(body), "test-key") {
			t.Fatal("invalid request body")
		}
		if payload["instructions"] != toolInstructions || payload["store"] != false || payload["stream"] != false ||
			payload["max_output_tokens"] != float64(900) || payload["previous_response_id"] != nil {
			t.Fatal("unexpected Responses settings")
		}
		var output string
		switch turn {
		case 0:
			if payload["input"] != question || payload["model"] != DefaultModel || payload["parallel_tool_calls"] != false {
				t.Fatal("unexpected selection request")
			}
			tools, ok := payload["tools"].([]any)
			if !ok || len(tools) != 1 {
				t.Fatal("expected one tool")
			}
			fn, _ := tools[0].(map[string]any)
			parameters, _ := json.Marshal(fn["parameters"])
			schema, _ := json.Marshal(inspectParameters([]planner.Kind{planner.Pods, planner.Events}))
			if fn["type"] != "function" || fn["name"] != "inspect" || fn["strict"] != true ||
				fn["description"] != inspectDescription || string(parameters) != string(schema) {
				t.Fatal("expected strict inspect function")
			}
			output = openAIInspectCall
		case 1:
			if _, advertised := payload["tools"]; advertised || payload["input"] != observations ||
				payload["model"] != DefaultModel || strings.Contains(string(body), "previous-id") {
				t.Fatal("final request included tools or unexpected history")
			}
			output = openAITextMessage
		default:
			t.Fatal("unexpected extra request")
		}
		turn++
		reply := `{"id":"previous-id","status":"completed","model":"resolved","usage":{"input_tokens":42,"output_tokens":5},
			"output":[{"type":"reasoning","summary":[]},` + output + `]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	decide := OpenAITools("test-key", "")
	got, err := decide(t.Context(), question, []planner.Kind{planner.Pods, planner.Events}, false)
	want := Advice{Model: "resolved", InputTokens: 42, OutputTokens: 5}
	if err != nil || !slices.Equal(got.Checks, []planner.Kind{planner.Pods, planner.Events}) || got.Advice != want {
		t.Fatal("expected proposed checks and usage only")
	}
	got, err = decide(t.Context(), observations, nil, false)
	want.Text = "Check events."
	if err != nil || len(got.Checks) != 0 || got.Advice != want || turn != 2 {
		t.Fatal("expected a final text answer and usage")
	}
}

func TestOpenAIToolsResponseValidation(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	var body string
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		var payload struct{ Model string }
		if json.NewDecoder(req.Body).Decode(&payload) != nil || payload.Model != "custom-model" {
			t.Fatal("missing configured model")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	decide := OpenAITools("test-key", "custom-model")
	completed := func(items string) string { return `{"status":"completed","output":[` + items + `]}` }
	const limit = 2 << 20
	text := completed(openAITextMessage)
	body = text + strings.Repeat(" ", limit-len(text))
	got, err := decide(t.Context(), "private-input", planner.Kinds(), false)
	if err != nil || got.Text != "Check events." || len(got.Checks) != 0 {
		t.Fatal("expected an immediate answer at the response size limit")
	}
	for _, tc := range []struct {
		name, response string
		final          bool
	}{
		{"oversized", body + " ", false},
		{"trailing data", text + `{}`, false},
		{"incomplete", strings.Replace(text, "completed", "incomplete", 1), false},
		{"incomplete call", completed(strings.Replace(openAIInspectCall, "completed", "incomplete", 1)), false},
		{"provider error", `{"status":"completed","error":{"message":"private-error"},"output":[` + openAIInspectCall + `]}`, false},
		{"mixed", completed(openAITextMessage + "," + openAIInspectCall), false},
		{"mixed reversed", completed(openAIInspectCall + "," + openAITextMessage), false},
		{"multiple calls", completed(openAIInspectCall + "," + openAIInspectCall), false},
		{"unknown function", completed(strings.Replace(openAIInspectCall, "inspect", "private-error", 1)), false},
		{"invalid checks", completed(strings.Replace(openAIInspectCall, "pods", "private-error", 1)), false},
		{"unknown tool", completed(`{"type":"custom_tool_call"}`), false},
		{"final call", completed(openAIInspectCall), true},
		{"reasoning only", completed(`{"type":"reasoning"}`), true},
		{"empty text", strings.Replace(text, "Check events.", "", 1), true},
		{"refusal", strings.Replace(text, "output_text", "refusal", 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body = tc.response
			available := planner.Kinds()
			if tc.final {
				available = nil
			}
			got, err := decide(t.Context(), "private-input", available, false)
			if err == nil || len(got.Checks) != 0 || got.Advice != (Advice{}) || strings.Contains(err.Error(), "private-") {
				t.Fatal("expected a safe error without a partial decision")
			}
		})
	}
}

func TestOpenAIToolsTransportErrors(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("private-input " + req.Header.Get("Authorization"))
	})
	_, err := OpenAITools("private-key", "")(t.Context(), "private-input", planner.Kinds(), false)
	if err == nil || strings.Contains(err.Error(), "private-") {
		t.Fatal("expected a sanitized transport error")
	}
}
