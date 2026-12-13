package advisor

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

type Complete func(ctx context.Context, instructions, input string) (*Advice, error)

// Summary retains only the rule catalog fields, never locations or tool output.
func Summary(findings []analysis.Finding) string {
	counts := make(map[string]int)
	for _, f := range findings {
		counts[f.ID+" "+f.Issue]++
	}
	data, _ := json.Marshal(counts)
	return string(data)
}

// HistoricalSummary rebuilds the same catalog labels from validated counts.
// Timestamps, session IDs, paths and original prompts never enter this input.
func HistoricalSummary(counts map[string]int) string {
	labeled := make(map[string]int)
	for id, count := range counts {
		if title := analysis.RuleTitle(id); title != "" {
			labeled[id+" "+title] = count
		}
	}
	data, _ := json.Marshal(labeled)
	return "Historical findings from a prior investigation, not current state. Verify again: " + string(data)
}

const guidance = `You advise a DevOps maintainer. Answer concisely in the user's language.
You have only aggregate counts of heuristic findings, if provided. Distinguish evidence from hypotheses.
Prioritize read-only verification. Never claim to have inspected raw data, executed commands, changed infrastructure or confirmed a root cause.`

func (complete Complete) Explain(ctx context.Context, question, summary string) (*Advice, error) {
	input := "Question: " + question
	if summary != "" {
		input = "Findings: " + summary + "\n" + input
	}
	return complete(ctx, guidance, input)
}

const routing = `Classify the request. Return ONLY a JSON array of check names, no arguments or prose.
Available checks: git (tracked changes), docker (container health), pods, events, releases (Helm), terraform, opentofu, ansible, argocd, flux, helmrelease, prometheus (scrape health), loki (log errors), grafana (annotations).
Cloud VM inventory checks: aws, gcp (Google Cloud), azure, yandex, selectel, vk (VK Cloud).
Linux host checks: service (one systemd unit), disk (root filesystem), pressure (CPU, memory and I/O stalls).
For an explicit request to start a supported local dialog return exactly one string in an array, e.g. ["workflow:scale"].
Never include arguments, targets, commands or approval. For advice, negation, follow-ups and unsupported operations return [].
Examples:
Check my containers => ["docker"]
Review the diff => ["git"]
Investigate the failed rollout => ["pods","events","releases"]
Check Kubernetes => ["pods","events"]
What should I check first? => []
Increase the replica count => ["workflow:scale"]
Create a Kubernetes cluster in Yandex Cloud => ["workflow:provision"]
Разверни приложение в Kubernetes => ["workflow:platform"]
Настрой CI/CD => ["workflow:delivery"]
Update deployment image => ["workflow:rollout"]
Настрой мониторинг => ["workflow:observe"]
Plan cluster maintenance => ["workflow:ops"]
Проверь готовность кластера => ["workflow:verify-cluster"]
Разверни кластер в AWS => ["workflow:infra"]
Remove my provisioned Yandex cluster => ["workflow:destroy"]
Review failed GitHub Actions jobs => ["workflow:ci"]
Workflow names (prefix with workflow:): `

// Route proposes check names only. planner.Select validates every name and
// obtains all arguments from the user's separately supplied options.
func (complete Complete) Route(ctx context.Context, question string) (Decision, error) {
	reply, err := complete(ctx, routing+strings.Join(planner.Workflows(), ", "), "Request: "+question+"\nJSON array:")
	if err != nil {
		return Decision{}, err
	}
	text := strings.TrimSpace(reply.Text)
	if strings.HasPrefix(text, "```json\n") && strings.HasSuffix(text, "\n```") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "```json\n"), "\n```")
	}
	var kinds []planner.Kind
	if len(text) > 1024 || json.Unmarshal([]byte(text), &kinds) != nil || kinds == nil || len(kinds) > len(planner.Kinds()) {
		return Decision{}, errors.New("invalid model selection; no checks ran. Try /ask for advice or --provider offline for keyword checks")
	}
	if len(kinds) == 1 {
		if name, ok := strings.CutPrefix(string(kinds[0]), "workflow:"); ok && slices.Contains(planner.Workflows(), name) {
			return Decision{Workflow: name}, nil
		}
	}
	if len(kinds) > 0 {
		if err := planner.ValidateKinds(kinds); err != nil {
			return Decision{}, err
		}
	}
	return Decision{Checks: kinds}, nil
}
