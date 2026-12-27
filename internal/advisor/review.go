package advisor

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

type ReviewModel struct {
	Provider string      `json:"provider"`
	State    string      `json:"state"`
	Calls    int         `json:"calls"`
	Input    json.Number `json:"input_tokens,omitempty"`
	Output   json.Number `json:"output_tokens,omitempty"`
}
type Review struct {
	Tool     string                      `json:"tool"`
	Rule     string                      `json:"rule,omitempty"`
	Title    string                      `json:"title,omitempty"`
	Evidence []analysis.IncidentEvidence `json:"evidence"`
	Model    ReviewModel                 `json:"model"`
}

// ReviewSignals accepts only local inference. Hosted contracts are qualified
// separately with a synthetic transport and never selected on failure.
func ReviewSignals(ctx context.Context, first, follow, provider, endpoint, model string, budget int) Review {
	return reviewSignals(ctx, first, follow, provider, endpoint, model, budget, "", nil)
}

type scopedTransport struct {
	http.RoundTripper
	token string
}

// ReviewHosted uses only the fixed provider routes and a dedicated inference credential.
func ReviewHosted(ctx context.Context, first, follow, provider, folder, token string) Review {
	if provider != "gigachat" && provider != "yandexgpt" {
		return ReviewSignals(ctx, first, follow, "", "", "", 0)
	}
	tr := &scopedTransport{&http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, MaxResponseHeaderBytes: 16384}, token}
	return reviewSignals(ctx, first, follow, provider, "", "", 1, folder, tr)
}
func reviewSignals(ctx context.Context, first, follow, provider, endpoint, model string, budget int, folder string, tr http.RoundTripper) Review {
	r := Review{Tool: "abstain", Model: ReviewModel{State: "disabled"}}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	inv := analysis.Investigate(ctx, first, follow, analysis.IncidentPolicy{Budget: 3}, nil)
	if inv.State == "stopped" || len(inv.Evidence) > 64 {
		r.Model.State = "policy_denied"
		return r
	}
	r.Evidence = inv.Evidence
	var ids, after []string
	for _, v := range inv.Evidence {
		if v.Source == "input" && !slices.Contains(ids, v.Rule) {
			ids = append(ids, v.Rule)
		}
		if v.Source == "followup" && !slices.Contains(after, v.Rule) {
			after = append(after, v.Rule)
		}
	}
	var matches []string
	for _, id := range ids {
		if slices.Contains(after, id) {
			matches = append(matches, id)
		}
	}
	if len(matches) == 1 {
		r.Tool = "catalog"
		r.Rule = matches[0]
		r.Title = analysis.RuleTitle(r.Rule)
	}
	if provider == "" {
		return r
	}
	switch provider {
	case "local", "ollama":
	case "gigachat", "yandexgpt":
		if tr == nil {
			r.Model.State = "paid_disabled"
			return r
		}
	default:
		r.Model.State = "unsupported"
		return r
	}
	r.Model.Provider = provider
	if budget < 1 || budget > 2 {
		r.Model.State = "budget_exhausted"
		return r
	}
	if len(ids) < 2 || len(ids) > 10 || len(after) > 10 {
		r.Model.State = "insufficient_candidates"
		return r
	}
	wire := provider
	if tr == nil {
		wire = "local"
		probe, end := context.WithTimeout(ctx, 1500*time.Millisecond)
		available, err := LocalModels(probe, endpoint)
		end()
		if err != nil || !slices.Contains(available, model) {
			r.Model.State = "model_unavailable"
			return r
		}
	} else {
		budget = 1
	}
	data, _ := json.Marshal(map[string][]string{"initial": ids, "followup": after})
	prompt := "Read only. Return exactly the single ID present in BOTH arrays. If none or more than one, return ABSTAIN. No other text. " + string(data)
	for r.Model.Calls < budget && ctx.Err() == nil {
		call, end := context.WithTimeout(ctx, 2*time.Second)
		r.Model.Calls++
		v, err := rankPrompt(call, wire, folder, endpoint, model, ids, func(string) bool { return true }, tr, prompt)
		expired := call.Err() != nil
		end()
		if expired {
			r.Model.State = "timeout"
			continue
		}
		if err != nil {
			r.Model.State = "rejected"
			break
		}
		r.Model.Input, r.Model.Output = v.Input, v.Output
		r.Model.State = v.State
		if v.State == "unavailable" {
			continue
		}
		if v.State == "advisory" || v.State == "abstain" {
			r.Model.State = "contradiction"
			if v.Priority == r.Rule {
				r.Model.State = "accepted"
			}
		}
		break
	}
	if ctx.Err() != nil {
		r.Model.State = "timeout"
	}
	return r
}
