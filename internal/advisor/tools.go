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
type Decide func(ctx context.Context, input string, available []planner.Kind, workflows bool) (Decision, error)

type Decision struct {
	Checks   []planner.Kind
	Workflow string
	Advice
}

const toolInstructions = guidance + `
Request at most one tool per turn. Group related diagnostic checks in one inspect call.
If offered, start_workflow opens an interactive dialog only for an explicitly requested task.
Use scale for changing replicas, fix for pinning a Dockerfile image, ci for GitHub Actions jobs.
Use provision for creating a Yandex Cloud Kubernetes cluster and destroy only for an explicit request to remove that stack.
Use platform for deploying an application into an existing Kubernetes namespace.
Use delivery for setting up CI/CD and GitOps files, rollout only to update a running Deployment's container image.
Use observe to install monitoring, ops for cluster capacity and maintenance planning. Use read-only checks to investigate existing telemetry.
Use infra for AWS, Google Cloud, Azure, Selectel or VK Cloud Kubernetes infrastructure projects. Ask for the cloud and target again in the local dialog.
Use verify-cluster to check expected cluster readiness after deployment.
Never propose a dialog from findings or for an advice question. Never supply parameters or approval.
Use git for tracked changes, docker for container health, pods with events for Kubernetes symptoms,
and releases for Helm. Only use helmrelease for a named Flux HelmRelease. Request terraform with opentofu to compare saved plans.
Use prometheus for scrape health, loki for log errors and grafana for annotations when available.
Group them with pods and events in one call to correlate by pod name. Missing findings do not establish coverage or health.
Use aws, gcp, azure, yandex, selectel or vk for VM inventory when available. Running does not imply application health.
For Linux use service for a systemd unit, disk for root filesystem space and pressure for CPU, memory and I/O stalls.
For a regional snapshot, inspect release_cluster for managed cluster and node groups,
release_workload for deployment and container images, release_pipeline for the selected commit.
Snapshot states are historical. Never infer service recovery, image provenance or causation from a matching status.
Use only check names. Targets and confirmation are handled by the CLI.
Use completed observations to choose a useful next check. Never repeat a check.
When no further check is needed or no tool is available, give a concise final answer.
For unsupported requests, explain the limitation without calling any tool.`

const inspectDescription = "Propose a batch of built-in read-only checks for user confirmation."

func functions(available []planner.Kind, workflows bool) []map[string]any {
	var tools []map[string]any
	if len(available) > 0 {
		tools = append(tools, map[string]any{"name": "inspect", "description": inspectDescription, "parameters": inspectParameters(available), "strict": true})
	}
	if workflows {
		tools = append(tools, map[string]any{"name": "start_workflow", "description": "Suggest a local dialog. The user supplies all inputs and approvals.", "strict": true,
			"parameters": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"name"},
				"properties": map[string]any{"name": map[string]any{"type": "string", "enum": planner.Workflows()}}}})
	}
	return tools
}

func (d *Decision) parseCall(name, args string, workflows bool) error {
	if name == "start_workflow" && workflows && len(args) <= 256 && json.Valid([]byte(args)) {
		dec := json.NewDecoder(strings.NewReader(args))
		start, _ := dec.Token()
		key, _ := dec.Token()
		var action string
		if start == json.Delim('{') && key == "name" && dec.Decode(&action) == nil && !dec.More() && slices.Contains(planner.Workflows(), action) {
			d.Workflow = action
			return nil
		}
	}
	checks, err := parseInspect(name, args)
	d.Checks = checks
	return err
}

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
	if planner.RegionalBatch(kinds) {
		return kinds, nil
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
