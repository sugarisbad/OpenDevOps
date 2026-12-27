package advisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

// Resolve localhost ourselves so neither DNS nor a hosts file can send a
// prompt off-machine. Check the actual dial target even after URL validation.
func dialLoopback(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, errors.New("invalid local model address")
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	if strings.EqualFold(host, "localhost") {
		conn, err := d.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
		if err == nil || ctx.Err() != nil {
			return conn, err
		}
		host = "::1"
	}
	ip := net.ParseIP(host)
	if !ip.IsLoopback() {
		return nil, errors.New("local models require a loopback address")
	}
	return d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
}

// A direct RoundTrip neither follows redirects nor adds authentication.
// Leave Proxy nil instead of inheriting the environment's proxy settings.
var localTransport = &http.Transport{
	DialContext:            dialLoopback,
	DisableKeepAlives:      true,
	MaxResponseHeaderBytes: 64 << 10,
}

const localResponseLimit = 2 << 20

func localRequest(ctx context.Context, baseURL, method, path string, body io.Reader, result any) error {
	if err := config.ValidateLocalURL(baseURL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(baseURL, "/")+path, body)
	if err != nil || req.URL.User != nil {
		return errors.New("invalid local model API URL")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := localTransport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot reach local model server")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("local model server returned HTTP %d", res.StatusCode)
	}
	// Read one extra byte and validate the entire document: a valid JSON
	// prefix alone must not make a truncated or oversized response succeed.
	data, err := io.ReadAll(io.LimitReader(res.Body, localResponseLimit+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot read local model response")
	}
	if len(data) > localResponseLimit || !utf8.Valid(data) || !analysis.UniqueJSON(data) || json.Unmarshal(data, result) != nil {
		return errors.New("invalid or oversized local model response")
	}
	return nil
}

// Only display IDs that can be used as-is in the local provider settings.
func safeLocalModel(id string) bool {
	s := config.Settings{Provider: "local", LocalModel: id}
	return s.Validate() == nil
}

// LocalModels lists model IDs from an OpenAI-compatible loopback API root.
func LocalModels(ctx context.Context, baseURL string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var response struct {
		Data  []struct{ ID string }
		Error *json.RawMessage
	}
	if err := localRequest(ctx, baseURL, http.MethodGet, "/models", nil, &response); err != nil {
		return nil, err
	}
	if response.Error != nil || response.Data == nil {
		return nil, errors.New("invalid local model list")
	}
	models := make([]string, 0, len(response.Data))
	for _, item := range response.Data {
		if safeLocalModel(item.ID) {
			models = append(models, item.ID)
		}
	}
	return models, nil
}

// LocalComplete submits a non-streaming chat request to a loopback API root.
func LocalComplete(ctx context.Context, baseURL, model, instructions, input string) (*Advice, error) {
	if !safeLocalModel(model) {
		return nil, errors.New("invalid local model name")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"model":  model,
		"stream": false,
		"messages": []map[string]string{
			{"role": "system", "content": instructions},
			{"role": "user", "content": input},
		},
	})
	if err != nil {
		return nil, errors.New("cannot encode local model request")
	}
	var response struct {
		Model   string
		Error   *json.RawMessage
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct{ Role, Content string }
		}
		Usage struct {
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
		}
	}
	if err := localRequest(ctx, baseURL, http.MethodPost, "/chat/completions", bytes.NewReader(body), &response); err != nil {
		return nil, err
	}
	incomplete := errors.New("local model did not return a complete text answer")
	if response.Error != nil || len(response.Choices) == 0 {
		return nil, incomplete
	}
	choice := response.Choices[0]
	text := strings.TrimSpace(choice.Message.Content)
	if choice.FinishReason != "stop" || text == "" || (choice.Message.Role != "" && choice.Message.Role != "assistant") {
		return nil, incomplete
	}
	if safeLocalModel(response.Model) {
		model = response.Model
	}
	return &Advice{
		Text:         text,
		Model:        model,
		InputTokens:  max(0, response.Usage.Prompt),
		OutputTokens: max(0, response.Usage.Completion),
	}, nil
}
