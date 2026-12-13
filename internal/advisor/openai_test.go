package advisor

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestCheckModelDoesNotGenerateOrRevealCredentials(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	status := 200
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.String() != "https://api.openai.com/v1/models/gpt-5.4-mini" || req.Body != nil || req.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("expected only an authenticated metadata request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"id":"model-id","error":"test-key"}`))}, nil
	})
	id, err := CheckModel(t.Context(), "test-key", "")
	if err != nil || id != "model-id" {
		t.Fatalf("%s %v", id, err)
	}
	status = 401
	_, err = CheckModel(t.Context(), "test-key", "")
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "test-key") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAskSendsOnlySummaryAndReadsUsage(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		data, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if strings.Contains(text, "confidential") || !strings.Contains(text, "POD001") || !strings.Contains(text, "What next?") || !strings.Contains(text, `"store":false`) {
			t.Fatalf("unexpected payload: %s", text)
		}
		if req.URL.String() != "https://api.openai.com/v1/responses" || req.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("wrong endpoint or credentials")
		}
		const response = `{"status":"completed","model":"test","output":[{"type":"reasoning"},{"content":[{"type":"output_text","text":"Check events."}]}],"usage":{"input_tokens":42,"output_tokens":5}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	f := analysis.Diagnose("confidential-service CrashLoopBackOff", true)
	f[0].File = "confidential-path"
	answer, err := OpenAI("test-key", "test").Explain(t.Context(), "What next?", Summary(f))
	if err != nil || answer.Text != "Check events." || answer.InputTokens != 42 || answer.OutputTokens != 5 {
		t.Fatalf("%+v %v", answer, err)
	}
}
