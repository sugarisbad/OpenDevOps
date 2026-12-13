package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

const maxBatches = 3

// Prevent the model from expanding a snapshot replay to live sources. A file
// or named GitOps adapter must be explicitly attached before it is offered.
func availableChecks(opts planner.Options, seen map[planner.Kind]bool) []planner.Kind {
	replay := opts.CloudSnapshots != "" || opts.LinuxSnapshots != ""
	noCluster := replay && opts.Snapshots == "" && opts.Context == ""
	return slices.DeleteFunc(planner.Kinds(), func(k planner.Kind) bool {
		if seen[k] {
			return true
		}
		switch k {
		case planner.Git, planner.Docker:
			return opts.Snapshots != "" || replay
		case planner.Service, planner.Disk, planner.Pressure:
			return !opts.HasLinux(k)
		case planner.AWS, planner.GCP, planner.Azure, planner.Yandex, planner.Selectel, planner.VK:
			return !opts.HasCloud(k)
		case planner.Pods, planner.Releases:
			return noCluster
		case planner.Events:
			return seen[planner.Pods] || noCluster
		case planner.Terraform:
			return opts.TerraformFile == ""
		case planner.OpenTofu:
			return opts.OpenTofuFile == ""
		case planner.Ansible:
			return opts.AnsibleFile == ""
		case planner.ArgoCD, planner.Flux, planner.HelmRelease:
			return opts.Name == "" || noCluster
		case planner.Prometheus, planner.Loki, planner.Grafana:
			return !opts.HasTelemetry(k)
		}
		return false
	})
}

// investigate runs a finite series of independently approved, read-only plans.
// Each provider request is stateless and only receives aggregate observations.
func (c *chat) investigate(ctx context.Context, question string) error {
	if c.decide == nil {
		return noModel
	}
	if strings.TrimSpace(question) == "" {
		return errors.New("usage: /agent QUESTION")
	}
	operatorCtx := ctx
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	fmt.Fprintln(c.prompts, "Investigation | up to 3 confirmed batches and 4 model calls. Check names and finding counts go to the model.")
	// Scope entered at a target prompt applies only to this investigation.
	session := *c
	session.agent = true
	var history strings.Builder
	fmt.Fprintf(&history, "Question: %s\n", question)
	if c.historical {
		fmt.Fprintln(&history, c.summary)
	}
	history.WriteString("Completed observations:\n")
	seen := map[planner.Kind]bool{}
	var completed []planner.Step
	var findings []analysis.Finding
	var inputTokens, outputTokens int
	for batch := 0; batch <= maxBatches; batch++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var available []planner.Kind
		if batch < maxBatches {
			available = availableChecks(session.opts, seen)
		}
		step, err := c.decide(ctx, history.String(), available, batch == 0)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		inputTokens += step.InputTokens
		outputTokens += step.OutputTokens
		if step.Workflow != "" {
			if batch != 0 || len(step.Checks) != 0 || step.Text != "" {
				return errors.New("unexpected workflow proposal")
			}
			switch step.Workflow {
			case "infra", "provision", "destroy", "platform", "delivery", "rollout", "observe", "ops", "verify-cluster":
				// End the model loop. The operator's separate approval and
				// long-running operation have their own deadlines.
				cancel()
				return c.workflow(operatorCtx, step.Workflow, true)
			}
			return c.workflow(ctx, step.Workflow, true)
		}
		if len(step.Checks) == 0 && strings.TrimSpace(step.Text) != "" {
			if len(completed) > 0 {
				c.remember(completed, findings)
			}
			step.InputTokens, step.OutputTokens = inputTokens, outputTokens
			printAdvice(c.out, &step.Advice)
			return nil
		}
		if step.Text != "" || len(step.Checks) == 0 {
			return errors.New("expected a single inspect call or final answer")
		}
		if err := planner.ValidateKinds(step.Checks); err != nil {
			return err
		}
		for _, k := range step.Checks {
			if seen[k] {
				return errors.New("repeated check requested; stopped before collection")
			}
			if len(available) == 0 {
				return errors.New("expected a final answer")
			}
			if !slices.Contains(available, k) {
				return errors.New("requested check outside investigation scope")
			}
			seen[k] = true
		}
		fmt.Fprintf(c.prompts, "\nBatch %d/%d\n", batch+1, maxBatches)
		result, err := session.collect(ctx, step.Checks)
		c.summary = ""
		c.historical = false
		if err != nil {
			return err
		}
		fmt.Fprintf(&history, "%v: %s\n", step.Checks, advisor.Summary(result.Findings))
		completed = append(completed, result.Steps...)
		findings = append(findings, result.Findings...)
	}
	return errors.New("investigation budget exhausted")
}
