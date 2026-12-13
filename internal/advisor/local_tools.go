package advisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

// LocalTools asks a loopback Chat Completions server for one decision per turn.
func LocalTools(baseURL, model string) Decide {
	return func(ctx context.Context, input string, available []planner.Kind) (Decision, error) {
		if !safeLocalModel(model) {
			return Decision{}, errors.New("invalid local model name")
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		request := map[string]any{
			"model":      model,
			"stream":     false,
			"max_tokens": 900,
			"messages": []map[string]string{
				{"role": "system", "content": toolInstructions},
				{"role": "user", "content": input},
			},
		}
		if len(available) > 0 {
			request["parallel_tool_calls"] = false
			request["tools"] = []map[string]any{{
				"type": "function",
				"function": map[string]any{
					"name":        "inspect",
					"description": inspectDescription,
					"parameters":  inspectParameters(available),
					"strict":      true,
				},
			}}
		}
		body, err := json.Marshal(request)
		if err != nil {
			return Decision{}, errors.New("cannot encode local model request")
		}
		var response localToolResponse
		if err := localRequest(ctx, baseURL, http.MethodPost, "/chat/completions", bytes.NewReader(body), &response); err != nil {
			return Decision{}, err
		}
		return response.decision(model, len(available) == 0)
	}
}

type localToolResponse struct {
	Model   string
	Error   *json.RawMessage
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Role, Content, Refusal string
			FunctionCall           *json.RawMessage `json:"function_call"`
			ToolCalls              []struct {
				Type     string
				Function struct {
					Name      string
					Arguments json.RawMessage
				}
			} `json:"tool_calls"`
		}
	}
	Usage struct {
		Prompt     int `json:"prompt_tokens"`
		Completion int `json:"completion_tokens"`
	}
}

func (r *localToolResponse) decision(model string, final bool) (Decision, error) {
	invalid := errors.New("local model did not return a single complete answer or inspect call")
	if r.Error != nil || len(r.Choices) != 1 {
		return Decision{}, invalid
	}
	choice := r.Choices[0]
	msg := choice.Message
	if (msg.Role != "" && msg.Role != "assistant") || msg.Refusal != "" || msg.FunctionCall != nil {
		return Decision{}, invalid
	}
	if safeLocalModel(r.Model) {
		model = r.Model
	}
	d := Decision{Advice: Advice{
		Model:        model,
		InputTokens:  max(0, r.Usage.Prompt),
		OutputTokens: max(0, r.Usage.Completion),
	}}
	text := strings.TrimSpace(msg.Content)
	if len(msg.ToolCalls) == 0 {
		if choice.FinishReason != "stop" || text == "" {
			return Decision{}, invalid
		}
		d.Text = text
		return d, nil
	}
	if final || len(msg.ToolCalls) != 1 || text != "" || (choice.FinishReason != "tool_calls" && choice.FinishReason != "stop") {
		return Decision{}, invalid
	}
	call := msg.ToolCalls[0]
	if call.Type != "function" {
		return Decision{}, invalid
	}
	// Some local servers send the arguments object directly. Preserve its
	// original JSON so parseInspect can still detect duplicate properties.
	raw := call.Function.Arguments
	args := string(raw)
	if len(raw) > 0 && raw[0] == '"' {
		if json.Unmarshal(raw, &args) != nil {
			return Decision{}, invalid
		}
	}
	checks, err := parseInspect(call.Function.Name, args)
	if err != nil {
		return Decision{}, err
	}
	d.Checks = checks
	return d, nil
}
