package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"github.com/sugarisbad/OpenDevOps/v2/internal/team"
)

func (c *chat) replay() bool {
	return c.opts.Snapshots != "" || c.opts.CloudSnapshots != "" || c.opts.LinuxSnapshots != ""
}

// Only a catalog name crosses the routing boundary. Dialog responses are
// local inputs, never additional chat turns or part of the model transcript.
func (c *chat) workflow(ctx context.Context, name string, proposed bool) error {
	if !slices.Contains(planner.Workflows(), name) {
		return errors.New("unknown workflow; use /do to list dialogs")
	}
	if c.replay() {
		switch name {
		case "scale", "fix", "infra", "provision", "destroy", "platform", "delivery", "rollout", "observe":
			return errors.New("changes are disabled in snapshot chat; start a fresh chat without snapshots")
		case "ops", "verify-cluster":
			return errors.New("live maintenance checks are disabled in snapshot chat; start a fresh chat without snapshots")
		case "incident":
			if c.opts.Snapshots == "" {
				return errors.New("incident replay requires --snapshots")
			}
		}
	}
	if proposed {
		if err := c.confirm(ctx, "Model suggests opening the local "+name+" dialog."); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(c.prompts, "Local workflow:", name, "| Only marked questions go to a model."); err != nil {
		return err
	}
	switch name {
	case "infra":
		c.summary, c.historical = "", false
		return c.infraDialog(ctx)
	case "provision", "destroy":
		c.summary, c.historical = "", false
		return c.clusterDialog(ctx, name == "destroy")
	case "platform":
		c.summary, c.historical = "", false
		return c.platformDialog(ctx)
	case "delivery":
		c.summary, c.historical = "", false
		return c.deliveryDialog(ctx)
	case "rollout":
		c.summary, c.historical = "", false
		return c.rolloutDialog(ctx)
	case "observe":
		c.summary, c.historical = "", false
		return c.observeDialog(ctx)
	case "ops", "verify-cluster":
		c.summary, c.historical = "", false
		return c.opsDialog(ctx, name == "verify-cluster")
	case "scale", "incident", "team":
		c.summary, c.historical = "", false
		return c.operations(ctx, name)
	case "ci", "checklist", "review", "diagnose", "fix":
		c.summary, c.historical = "", false
		return c.reportAction(ctx, name)
	default:
		return c.settingsAction(ctx, name)
	}
}

type chatInput struct {
	io.Reader
	chat *chat
}

func (c *chat) input(_ context.Context) io.Reader { return chatInput{c.reader, c} }

func chatStatus(code int) error {
	if code != 0 {
		return errors.New("workflow stopped; see the report above")
	}
	return nil
}

func (c *chat) optional(ctx context.Context, label string) (string, error) {
	s, err := c.read(ctx, label+": ")
	if err != nil {
		return "", err
	}
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", errors.New("invalid input")
	}
	return s, nil
}

func (c *chat) field(ctx context.Context, label string) (string, error) {
	s, err := c.optional(ctx, label+" (blank cancels)")
	if err == nil && s == "" {
		err = errors.New("workflow cancelled")
	}
	return s, err
}

func (c *chat) confirm(ctx context.Context, description string) error {
	answer, err := c.read(ctx, description+"\nType yes to continue: ")
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if answer != "yes" {
		return errors.New("workflow cancelled")
	}
	return nil
}

func (c *chat) scaleFields(ctx context.Context, opts *planner.Options) (change.Request, error) {
	var req change.Request
	var err error
	if opts.Snapshots == "" && opts.Context == "" {
		opts.Context, err = c.field(ctx, "Kubernetes context")
		if err != nil {
			return req, err
		}
	}
	if !c.namespaceSet {
		opts.Namespace, err = c.field(ctx, "Kubernetes namespace")
		if err != nil {
			return req, err
		}
	}
	req.Target.Context, req.Target.Namespace = opts.Context, opts.Namespace
	if opts.Snapshots != "" {
		req.Target.Context = "snapshot"
	}
	req.Target.Name, err = c.field(ctx, "Deployment name")
	if err != nil {
		return req, err
	}
	if err := source.ValidateScaleTarget(req.Target); err != nil {
		return req, err
	}
	for _, f := range []struct {
		label string
		n     *int
	}{
		{"Expected current desired replicas", &req.From}, {"New desired replicas", &req.To},
	} {
		s, err := c.field(ctx, f.label+" (1-100)")
		if err != nil {
			return req, err
		}
		*f.n, err = strconv.Atoi(s)
		if err != nil || *f.n < 1 || *f.n > 100 {
			return req, errors.New("enter a decimal replica count from 1 to 100")
		}
	}
	return req, req.Validate()
}

func (c *chat) engine(ctx context.Context, req *change.Request) error {
	engine, err := c.optional(ctx, "Patch engine (blank for native, terraform or ansible)")
	if err != nil {
		return err
	}
	req.Engine = engine
	return req.Validate()
}

func (c *chat) operations(ctx context.Context, name string) error {
	o := incidentOptions{opts: c.opts, run: true, provider: "offline"}
	var err error
	if name != "team" {
		o.Request, err = c.scaleFields(ctx, &o.opts)
		if err != nil {
			return err
		}
	}
	if name == "scale" {
		if err := c.engine(ctx, &o.Request); err != nil {
			return err
		}
		if err := c.confirm(ctx, "Offline preview | "+describeScale(o.Request)+"\nRead live state and prepare a separate approval?"); err != nil {
			return err
		}
		return chatStatus(executeScale(ctx, o.Request, true, false, c.input(ctx), c.out, c.prompts))
	}
	choices := planner.Kinds()
	if name == "incident" {
		choices = slices.Concat(team.Allowed(team.Rollout), team.Allowed(team.Telemetry))
		fmt.Fprintln(c.prompts, "Include pods,events for the incident.")
	}
	fmt.Fprintln(c.prompts, "Check names:", choices)
	raw, err := c.field(ctx, "Checks to authorize and run, comma-separated")
	if err != nil {
		return err
	}
	for s := range strings.SplitSeq(raw, ",") {
		k := planner.Kind(strings.TrimSpace(s))
		if !slices.Contains(choices, k) || slices.Contains(o.allow, k) {
			return errors.New("choose unique check names from the list")
		}
		o.allow = append(o.allow, k)
	}
	o.budget = len(o.allow)
	if name == "incident" && o.opts.Snapshots == "" {
		mode, err := c.optional(ctx, "Blank for read-only diagnosis, or type remediate for a separate scale review")
		if err != nil {
			return err
		}
		switch mode {
		case "":
		case "remediate":
			o.remediate = true
			o.budget *= 2
			if err := c.engine(ctx, &o.Request); err != nil {
				return err
			}
		default:
			return errors.New("expected blank or remediate")
		}
	}
	if err := o.validate(); err != nil {
		return err
	}
	if err := c.specialistTargets(ctx, &o); err != nil {
		return err
	}
	if c.complete != nil {
		o.question, err = c.optional(ctx, "Optional question to send to "+c.provider+" with each specialist's rule counts (blank skips)")
		if err != nil {
			return err
		}
		if len(o.question) > 4096 {
			return errors.New("question exceeds 4096 bytes")
		}
		if o.question != "" {
			o.provider = c.provider
		}
	}
	if name == "incident" {
		p, err := o.build(o.allow)
		if err != nil {
			return err
		}
		return chatStatus(o.execute(ctx, p, c.input(ctx), c.out, c.prompts, source.Scaler{}))
	}
	p, err := team.Build(o.opts, o.allow, o.allow)
	if err != nil {
		return err
	}
	if err := p.ValidateRun(); err != nil {
		return err
	}
	r := teamReport{Command: "team", Assignments: p.Assignments(), Budget: o.budget}
	var preview strings.Builder
	r.preview(&preview, p.Steps())
	if o.question != "" {
		fmt.Fprintf(&preview, "Send the question and per-role counts to %s (%d calls maximum).\n", o.provider, len(r.Assignments))
	}
	ctx, cancel := context.WithTimeout(ctx, sessionLimit)
	defer cancel()
	if err := c.confirm(ctx, preview.String()+"Run these assignments?"); err != nil {
		return err
	}
	err = r.collect(ctx, p, o.provider, o.question)
	r.print(c.out)
	return err
}

func (c *chat) specialistTargets(ctx context.Context, o *incidentOptions) error {
	opts := &o.opts
	for _, k := range o.allow {
		if slices.Contains(team.Allowed(team.Rollout), k) && opts.Context == "" && opts.Snapshots == "" {
			if opts.CloudSnapshots != "" || opts.LinuxSnapshots != "" {
				return errors.New("attach --snapshots for rollout checks")
			}
			value, err := c.field(ctx, "Kubernetes context")
			if err != nil {
				return err
			}
			opts.Context = value
		}
		var target *string
		switch k {
		case planner.ArgoCD, planner.Flux, planner.HelmRelease:
			target = &opts.Name
		case planner.Terraform:
			target = &opts.TerraformFile
		case planner.OpenTofu:
			target = &opts.OpenTofuFile
		case planner.Ansible:
			target = &opts.AnsibleFile
		}
		if target != nil && *target == "" {
			label := string(k) + " JSON file"
			if target == &opts.Name {
				label = "GitOps workload name"
			}
			value, err := c.field(ctx, label)
			if err != nil {
				return err
			}
			*target = value
		}
	}
	return nil
}
