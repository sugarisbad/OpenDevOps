package source

import (
	"context"
	"encoding/json"
	"errors"
)

// This root module needs no providers, modules or backend initialization.
// Terraform's local output state lives only in the private workspace.
const terraformTemplate = `variable "before" {
  type = object({
    uid              = string
    resource_version = string
    replicas         = number
  })
}

variable "to" {
  type = number
}

output "patch" {
  value = [
    { op = "test", path = "/metadata/uid", value = var.before.uid },
    { op = "test", path = "/metadata/resourceVersion", value = var.before.resource_version },
    { op = "test", path = "/spec/replicas", value = var.before.replicas },
    { op = "replace", path = "/spec/replicas", value = var.to },
  ]
}
`

const terraformPlanFile = "scale.tfplan"

func terraformPrepare(ctx context.Context, w *scaleWorkspace, before ScaleState, to int) ([]byte, error) {
	vars, err := json.Marshal(struct {
		Before ScaleState `json:"before"`
		To     int        `json:"to"`
	}{before, to})
	if err != nil {
		return nil, errors.New("cannot encode Terraform scale inputs")
	}
	if err := w.write("scale.tf", []byte(terraformTemplate)); err != nil {
		return nil, err
	}
	if err := w.write("scale.tfvars.json", vars); err != nil {
		return nil, err
	}
	if _, err := w.run(ctx, "plan", "-input=false", "-no-color", "-refresh=false", "-var-file=scale.tfvars.json", "-out="+terraformPlanFile); err != nil {
		return nil, err
	}
	raw, err := w.run(ctx, "show", "-json", terraformPlanFile)
	if err != nil {
		return nil, err
	}
	return terraformPlannedPatch(raw)
}

func terraformExecute(ctx context.Context, w *scaleWorkspace) ([]byte, error) {
	if _, err := w.run(ctx, "apply", "-input=false", "-no-color", terraformPlanFile); err != nil {
		return nil, err
	}
	raw, err := w.run(ctx, "output", "-json")
	if err != nil {
		return nil, err
	}
	var outputs terraformOutputs
	if json.Unmarshal(raw, &outputs) != nil {
		return nil, errors.New("invalid Terraform scale output")
	}
	return outputs.patch()
}

type terraformOutputs map[string]struct {
	Value json.RawMessage `json:"value"`
}

func (outputs terraformOutputs) patch() ([]byte, error) {
	value := outputs["patch"].Value
	if len(outputs) != 1 || len(value) == 0 || value[0] != '[' {
		return nil, errors.New("expected only a Terraform scale patch output")
	}
	return value, nil
}

func terraformPlannedPatch(raw []byte) ([]byte, error) {
	var plan struct {
		ResourceChanges   []json.RawMessage `json:"resource_changes"`
		ActionInvocations []json.RawMessage `json:"action_invocations"`
		PlannedValues     struct {
			Outputs terraformOutputs `json:"outputs"`
		} `json:"planned_values"`
	}
	if json.Unmarshal(raw, &plan) != nil || len(plan.ResourceChanges) != 0 || len(plan.ActionInvocations) != 0 {
		return nil, errors.New("expected an output-only Terraform scale plan")
	}
	return plan.PlannedValues.Outputs.patch()
}
