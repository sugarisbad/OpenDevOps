package advisor

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

// Each decision is independent: only the question and aggregate observations
// are carried forward. No provider session, transcript or raw tool result.
type Decide func(ctx context.Context, input string, available []planner.Kind) (Decision, error)

type Decision struct {
	Checks []planner.Kind
	Advice
}

const toolInstructions = guidance + `
You can request one inspect call per turn. Group related checks in a single call.
Use git for tracked changes, docker for container health, pods with events for Kubernetes symptoms,
and releases for Helm. Only use helmrelease for a named Flux HelmRelease. Request terraform with opentofu to compare saved plans.
Use prometheus for scrape health, loki for log errors and grafana for annotations when available.
Group them with pods and events in one call to correlate by pod name. Missing findings do not establish coverage or health.
Use aws, gcp, azure, yandex, selectel or vk for VM inventory when available. Running does not imply application health.
For Linux use service for a systemd unit, disk for root filesystem space and pressure for CPU, memory and I/O stalls.
Use only check names. Targets and confirmation are handled by the CLI.
Use completed observations to choose a useful next check. Never repeat a check.
When no further check is needed or no tool is available, give a concise final answer.
For unsupported requests, explain the limitation without calling any tool.`

const inspectDescription = "Propose a batch of built-in read-only checks for user confirmation."

func inspectParameters(kinds []planner.Kind) map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"checks"},
		"properties": map[string]any{
			"checks": map[string]any{
				"type": "array", "minItems": 1, "maxItems": len(kinds),
				"items": map[string]any{"type": "string", "enum": kinds},
			},
		},
	}
}

func parseInspect(name, arguments string) ([]planner.Kind, error) {
	invalid := errors.New("invalid inspect call; expected only a list of supported checks")
	if name != "inspect" || len(arguments) > 1024 || !json.Valid([]byte(arguments)) {
		return nil, invalid
	}
	// Require exactly one property, including in the presence of duplicate keys.
	d := json.NewDecoder(strings.NewReader(arguments))
	start, _ := d.Token()
	key, _ := d.Token()
	var kinds []planner.Kind
	if start != json.Delim('{') || key != "checks" || d.Decode(&kinds) != nil || d.More() || len(kinds) > len(planner.Kinds()) {
		return nil, invalid
	}
	if err := planner.ValidateKinds(kinds); err != nil {
		return nil, invalid
	}
	// The event adapter joins warnings by pod UID inside a single batch.
	if slices.Contains(kinds, planner.Events) && !slices.Contains(kinds, planner.Pods) {
		return nil, errors.New("inspect events together with pods to correlate warnings")
	}
	return kinds, nil
}
