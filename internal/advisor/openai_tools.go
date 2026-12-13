package advisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

// OpenAITools requests one independent decision. Only the caller supplies history.
func OpenAITools(key, model string) Decide {
	if model == "" {
		model = DefaultModel
	}
	return func(ctx context.Context, input string, available []planner.Kind) (Decision, error) {
		payload := map[string]any{
			"model":             model,
			"store":             false,
			"stream":            false,
			"max_output_tokens": 900,
			"instructions":      toolInstructions,
			"input":             input,
		}
		if len(available) > 0 {
			payload["parallel_tool_calls"] = false
			payload["tools"] = []map[string]any{{
				"type":        "function",
				"name":        "inspect",
				"description": inspectDescription,
				"parameters":  inspectParameters(available),
				"strict":      true,
			}}
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return Decision{}, errors.New("cannot encode OpenAI tool request")
		}
		ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		res, err := request(ctx, key, http.MethodPost, "responses", bytes.NewReader(body))
		if err != nil {
			if ctx.Err() != nil {
				return Decision{}, ctx.Err()
			}
			var transportErr *url.Error
			if errors.As(err, &transportErr) {
				return Decision{}, errors.New("cannot reach OpenAI")
			}
			return Decision{}, err
		}
		defer res.Body.Close()
		const limit = 2 << 20
		data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil {
			if ctx.Err() != nil {
				return Decision{}, ctx.Err()
			}
			return Decision{}, errors.New("cannot read OpenAI tool response")
		}
		if len(data) > limit || !utf8.Valid(data) {
			return Decision{}, errors.New("invalid or oversized OpenAI tool response")
		}
		return decodeOpenAIDecision(data, len(available) == 0)
	}
}

func decodeOpenAIDecision(data []byte, final bool) (Decision, error) {
	var response struct {
		Status string
		Model  string
		Error  *json.RawMessage
		Output []struct {
			Type, Status, Name, Arguments string
			Content                       []struct{ Type, Text string }
		}
		Usage struct {
			Input  int `json:"input_tokens"`
			Output int `json:"output_tokens"`
		}
	}
	invalid := errors.New("OpenAI did not return a single valid inspection or a complete text answer")
	if json.Unmarshal(data, &response) != nil || response.Status != "completed" || response.Error != nil {
		return Decision{}, invalid
	}
	var decision Decision
	var parts []string
	for _, item := range response.Output {
		if item.Status != "" && item.Status != "completed" {
			return Decision{}, invalid
		}
		switch item.Type {
		case "reasoning":
			continue
		case "function_call":
			if final || len(decision.Checks) != 0 || len(parts) != 0 || len(item.Content) != 0 {
				return Decision{}, invalid
			}
			checks, err := parseInspect(item.Name, item.Arguments)
			if err != nil || len(checks) == 0 {
				return Decision{}, invalid
			}
			decision.Checks = checks
		case "message":
			if len(decision.Checks) != 0 || len(item.Content) == 0 {
				return Decision{}, invalid
			}
			for _, part := range item.Content {
				if part.Type != "output_text" {
					return Decision{}, invalid
				}
				parts = append(parts, part.Text)
			}
		default:
			return Decision{}, invalid
		}
	}
	decision.Text = strings.TrimSpace(strings.Join(parts, "\n"))
	if len(decision.Checks) == 0 && decision.Text == "" {
		return Decision{}, invalid
	}
	decision.Model = response.Model
	decision.InputTokens = max(0, response.Usage.Input)
	decision.OutputTokens = max(0, response.Usage.Output)
	return decision, nil
}
