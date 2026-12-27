package advisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

type Triage struct {
	Provider string      `json:"provider"`
	State    string      `json:"state"`
	Priority string      `json:"priority,omitempty"`
	Latency  int64       `json:"latency_ms"`
	Input    json.Number `json:"input_tokens,omitempty"`
	Output   json.Number `json:"output_tokens,omitempty"`
}
type triageReply struct {
	Error   json.RawMessage
	Choices []struct {
		Finish  string `json:"finish_reason"`
		Message struct {
			Role, Content string
			Function      json.RawMessage `json:"function_call"`
			Tools         json.RawMessage `json:"tool_calls"`
			Refusal       json.RawMessage
		}
	}
	Result *struct {
		Alternatives []struct {
			Status  string
			Message struct {
				Role, Text   string
				ToolCallList json.RawMessage
			}
		}
		Usage struct{ InputTextTokens, CompletionTokens json.Number }
	}
	Usage struct {
		Input  json.Number `json:"prompt_tokens"`
		Output json.Number `json:"completion_tokens"`
	}
}

func RankRules(ctx context.Context, provider, folder, local, model string, ids []string, approve func(string) bool) (Triage, error) {
	return rankRules(ctx, provider, folder, local, model, ids, approve, nil)
}
func rankRules(ctx context.Context, provider, folder, local, model string, ids []string, approve func(string) bool, tr http.RoundTripper) (Triage, error) {
	return rankPrompt(ctx, provider, folder, local, model, ids, approve, tr, "")
}
func rankPrompt(ctx context.Context, provider, folder, local, model string, ids []string, approve func(string) bool, tr http.RoundTripper, review string) (Triage, error) {
	invalid := errors.New("invalid provider scope, rule set or approval")
	if len(ids) < 2 || len(ids) > 10 {
		return Triage{}, invalid
	}
	catalog := map[string]string{}
	for _, id := range ids {
		title := analysis.RuleTitle(id)
		if title == "" || catalog[id] != "" {
			return Triage{}, invalid
		}
		catalog[id] = title
	}
	data, _ := json.Marshal(catalog)
	prompt := "Choose the most urgent DevOps finding for read-only investigation. Respond with exactly one supplied ID, no prose. " + string(data)
	if review != "" {
		prompt = review
	}
	var endpoint, key string
	pilot := provider == "local" && model == "od-pilot" && local == "http://127.0.0.1:18089/v1" && review == ""
	payload := map[string]any{"messages": []map[string]string{{"role": "user", "content": prompt}}, "stream": false, "max_tokens": 32}
	switch provider {
	case "local":
		if folder != "" || local == "" || !safeLocalModel(model) {
			return Triage{}, invalid
		}
		payload["model"] = model
		if pilot {
			// llama.cpp GBNF. Only catalog IDs, never untrusted labels or descriptions.
			options := []string{`"ABSTAIN"`}
			for _, id := range ids {
				quoted, _ := json.Marshal(id)
				options = append(options, string(quoted))
			}
			payload["grammar"] = "root ::= " + strings.Join(options, " | ") + "\n"
			payload["messages"] = []map[string]string{{"role": "user", "content": prompt + " If uncertain, answer ABSTAIN."}}
		}
	case "gigachat":
		if folder+local+model != "" {
			return Triage{}, invalid
		}
		endpoint = "https://api.giga.chat/v1/chat/completions"
		key = "OPENDEVOPS_GIGACHAT_ACCESS"
		payload["model"] = "GigaChat-2"
	case "yandexgpt":
		if !regexp.MustCompile("^[a-z0-9]{20}$").MatchString(folder) || local+model != "" {
			return Triage{}, invalid
		}
		endpoint = "https://llm.api.cloud.yandex.net/foundationModels/v1/completion"
		key = "OPENDEVOPS_YC_IAM"
		payload = map[string]any{"modelUri": "gpt://" + folder + "/yandexgpt/latest", "completionOptions": map[string]any{"stream": false, "maxTokens": "32"}, "messages": []map[string]string{{"role": "user", "text": prompt}}}
	default:
		return Triage{}, invalid
	}
	body, _ := json.Marshal(payload)
	if approve == nil || !approve(string(body)) {
		return Triage{}, invalid
	}
	r := Triage{Provider: provider, State: "unavailable"}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	start := time.Now()
	var reply triageReply
	if provider == "local" {
		if localRequest(ctx, local, http.MethodPost, "/chat/completions", bytes.NewReader(body), &reply) != nil {
			return r, nil
		}
	} else {
		token := os.Getenv(key)
		if t, ok := tr.(*scopedTransport); ok {
			token = t.token
		}
		if token == "" || strings.ContainsAny(token, " \t\r\n") {
			r.State = "credential_missing"
			return r, nil
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return r, nil
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		client := http.Client{Transport: tr, Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Do(req)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				r.State = "timeout"
			}
			return r, nil
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			switch res.StatusCode {
			case 401, 403:
				r.State = "access_denied"
			case 429:
				r.State = "rate_limited"
			}
			return r, nil
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, 65537))
		if e != nil || len(b) > 65536 || !analysis.UniqueJSON(b) || json.Unmarshal(b, &reply) != nil {
			return r, nil
		}
	}
	r.Latency = time.Since(start).Milliseconds()
	r.State = "rejected"
	var answer string
	if len(reply.Error) > 0 {
		return r, nil
	}
	if provider == "yandexgpt" {
		if reply.Result == nil || len(reply.Result.Alternatives) != 1 {
			return r, nil
		}
		v := reply.Result.Alternatives[0]
		if v.Status != "ALTERNATIVE_STATUS_FINAL" || v.Message.Role != "assistant" || len(v.Message.ToolCallList) > 0 {
			return r, nil
		}
		answer = v.Message.Text
		r.Input, r.Output = reply.Result.Usage.InputTextTokens, reply.Result.Usage.CompletionTokens
	} else {
		if len(reply.Choices) != 1 {
			return r, nil
		}
		v := reply.Choices[0]
		if v.Finish != "stop" || v.Message.Role != "assistant" || len(v.Message.Tools) > 0 || len(v.Message.Function) > 0 || len(v.Message.Refusal) > 0 {
			return r, nil
		}
		answer = v.Message.Content
		r.Input, r.Output = reply.Usage.Input, reply.Usage.Output
	}
	for _, n := range []json.Number{r.Input, r.Output} {
		if n != "" {
			if v, e := n.Int64(); e != nil || v < 0 || v > 1000000 {
				return Triage{Provider: provider, State: "rejected"}, nil
			}
		}
	}
	if review != "" || pilot {
		if n, _ := r.Output.Int64(); n > 32 {
			return r, nil
		}
		if strings.TrimSpace(answer) == "ABSTAIN" {
			r.State = "abstain"
			return r, nil
		}
	}
	if id := strings.TrimSpace(answer); catalog[id] != "" {
		r.Priority = id
		r.State = "advisory"
	}
	return r, nil
}
