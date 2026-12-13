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
	"time"
)

func TestLocalAPI(t *testing.T) {
	const key = "sk-private-cloud-key"
	t.Setenv("OPENAI_API_KEY", key)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if r.Header.Values("Authorization") != nil || r.Header.Values("Proxy-Authorization") != nil ||
			strings.Contains(r.RequestURI+string(body), key) {
			t.Error("sent credentials to a local model")
		}
		for _, values := range r.Header {
			if strings.Contains(strings.Join(values, " "), key) {
				t.Error("sent a cloud key in a request header")
			}
		}
		switch r.Method + " " + r.RequestURI {
		case "GET /v1/models":
			if len(body) != 0 {
				t.Error("model discovery sent a body")
			}
			io.WriteString(w, `{"data":[{"id":"org/model-1:7b"},{"id":""},{"id":"bad\nid"},
				{"id":"\u001b[31mred"},{"id":"bad\u202eid"},{"id":"sk-hidden"},{"id":"q4_k.gguf"}]}`)
		case "POST /v1/chat/completions":
			want := map[string]any{
				"model": "org/model-1:7b", "stream": false,
				"messages": []any{
					map[string]any{"role": "system", "content": "Check evidence."},
					map[string]any{"role": "user", "content": "What next?\n\"logs\""},
				},
			}
			var got map[string]any
			if r.Header.Get("Content-Type") != "application/json" || json.Unmarshal(body, &got) != nil || !reflect.DeepEqual(got, want) {
				t.Error("unexpected chat request")
			}
			io.WriteString(w, `{"model":"model-1:7b","choices":[{"finish_reason":"stop",
				"message":{"role":"assistant","content":"  Check events.\n"}}],
				"usage":{"prompt_tokens":42,"completion_tokens":5,"total_tokens":47}}`)
		default:
			t.Error("unexpected local API request")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	root := strings.Replace(server.URL, "127.0.0.1", "localhost", 1) + "/v1/"
	models, err := LocalModels(t.Context(), root)
	if err != nil || !slices.Equal(models, []string{"org/model-1:7b", "q4_k.gguf"}) {
		t.Fatalf("models: %v, %v", models, err)
	}
	got, err := LocalComplete(t.Context(), server.URL+"/v1", models[0], "Check evidence.", "What next?\n\"logs\"")
	want := Advice{Text: "Check events.", Model: "model-1:7b", InputTokens: 42, OutputTokens: 5}
	if err != nil || got == nil || *got != want {
		t.Fatalf("completion: %+v, %v", got, err)
	}
}

func TestLocalMissingUsageAndUnsafeResponseModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"model":"bad\nid","choices":[{"finish_reason":"stop","message":{"content":"OK"}}]}`)
	}))
	defer server.Close()
	got, err := LocalComplete(t.Context(), server.URL+"/v1", "requested", "instructions", "input")
	if err != nil || got == nil || *got != (Advice{Text: "OK", Model: "requested"}) {
		t.Fatalf("completion: %+v, %v", got, err)
	}
}

func TestLocalRejectsUnsafeTargetsAndRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models", "/v1/chat/completions":
			http.Redirect(w, r, "/private", http.StatusTemporaryRedirect)
		default:
			t.Error("followed a local API redirect")
		}
	}))
	defer server.Close()
	root := server.URL + "/v1"
	for _, url := range []string{
		"http://example.invalid:8000/v1",
		strings.Replace(root, "http://", "http://private:password@", 1),
		root + "?private",
	} {
		if _, err := LocalModels(t.Context(), url); err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "307") {
			t.Errorf("unsafe URL: %v", err)
		}
	}
	if _, err := LocalModels(t.Context(), root); err == nil || !strings.Contains(err.Error(), "307") {
		t.Errorf("model list redirect: %v", err)
	}
	if _, err := LocalComplete(t.Context(), root, "model", "instructions", "input"); err == nil || !strings.Contains(err.Error(), "307") {
		t.Errorf("completion redirect: %v", err)
	}
}

func TestLocalRejectsIncompleteAndInvalidResponses(t *testing.T) {
	const valid = `{"choices":[{"finish_reason":"stop","message":{"content":"private"}}]}`
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"server error", 500, "private"},
		{"error envelope", 200, `{"error":{"message":"private"}}`},
		{"no choices", 200, `{"choices":[]}`},
		{"blank", 200, strings.Replace(valid, "private", ` \n`, 1)},
		{"length limit", 200, strings.Replace(valid, "stop", "length", 1)},
		{"tool call", 200, strings.Replace(valid, "stop", "tool_calls", 1)},
		{"truncated JSON", 200, valid[:len(valid)-1]},
		{"trailing data", 200, valid + `{}`},
		{"oversize", 200, valid + strings.Repeat(" ", localResponseLimit)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			got, err := LocalComplete(t.Context(), server.URL+"/v1", "private-model", "private prompt", "private input")
			if err == nil || got != nil || strings.Contains(err.Error(), "private") {
				t.Fatalf("unexpected result: %+v, %v", got, err)
			}
			if tc.code == 500 && !strings.Contains(err.Error(), "500") {
				t.Fatalf("missing status code: %v", err)
			}
		})
	}
}

func TestLocalModelsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("local request was not canceled")
		}
	}))
	defer server.Close()
	if _, err := LocalModels(ctx, server.URL+"/v1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
