// Package advisor asks OpenAI for a second opinion on local findings.
package advisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/internal/analysis"
)

type Advice struct {
	Text         string `json:"text"`
	Model        string `json:"model"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
}

// Only fields from the built-in rule catalog cross the network boundary.
// The user-supplied question is sent verbatim.
func Ask(ctx context.Context, key, model, question string, findings []analysis.Finding) (*Advice, error) {
	if key == "" {
		return nil, errors.New("set OPENAI_API_KEY to use --ask")
	}
	if model == "" {
		model = "gpt-5.4-mini"
	}
	counts := make(map[string]int)
	for _, f := range findings {
		counts[f.ID+" "+f.Issue]++
	}
	summary, err := json.Marshal(counts)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{
		"model":             model,
		"store":             false,
		"max_output_tokens": 1200,
		"instructions":      "You advise a DevOps maintainer. You only have counts of local heuristic findings. Answer in concise English. Separate evidence from hypotheses, prioritize read-only verification and suggest next steps. Never claim to have inspected raw data, executed commands or confirmed a root cause.",
		"input":             "Findings: " + string(summary) + "\nQuestion: " + question,
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("OpenAI request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OpenAI returned %s", res.Status)
	}
	var response struct {
		Status string
		Model  string
		Output []struct {
			Content []struct{ Type, Text string }
		}
		Usage struct {
			Input  int `json:"input_tokens"`
			Output int `json:"output_tokens"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&response); err != nil {
		return nil, fmt.Errorf("decode OpenAI response: %w", err)
	}
	var parts []string
	for _, item := range response.Output {
		for _, c := range item.Content {
			if c.Type == "output_text" {
				parts = append(parts, c.Text)
			}
		}
	}
	text := strings.TrimSpace(strings.Join(parts, "\n"))
	if response.Status != "completed" || text == "" {
		return nil, errors.New("OpenAI did not return a complete text answer")
	}
	return &Advice{Text: text, Model: response.Model, InputTokens: response.Usage.Input, OutputTokens: response.Usage.Output}, nil
}
