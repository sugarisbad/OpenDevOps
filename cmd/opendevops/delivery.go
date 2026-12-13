package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const deliveryUsage = `Usage: opendevops delivery --repo DIR --output ABS --base main --remote https://github.com/org/repo.git
  --name NAME --namespace NS --image registry.example.org/path@sha256:HEX --port N --replicas N
  --ci github|gitlab --format manifests|helm --gitops argocd|flux [--run] [--json]

Offline preview by default. With --run, type yes to inspect the committed Git tree,
then approve PLAN_ID to export the reviewed files to a new directory outside the checkout.
The checkout is never modified and nothing is pushed.`

func runDelivery(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	d := newDelivery()
	fs := flag.NewFlagSet(d.name, flag.ContinueOnError)
	s := &d.spec
	fs.StringVar(&s.Repo, "repo", "", "local Git repository directory")
	fs.StringVar(&s.Output, "output", "", "new absolute directory outside the checkout")
	fs.StringVar(&s.Base, "base", "", "local Git branch")
	fs.StringVar(&s.Remote, "remote", "", "public HTTPS GitHub or GitLab URL ending in .git")
	fs.StringVar(&s.Name, "name", "", "application name")
	fs.StringVar(&s.Namespace, "namespace", "", "application namespace")
	fs.StringVar(&s.Image, "image", "", "fully qualified image pinned by SHA-256")
	fs.Func("port", "application TCP port (1–65535)", platformNumber(&s.Port))
	fs.Func("replicas", "replica count (1–100)", platformNumber(&s.Replicas))
	fs.StringVar(&s.CI, "ci", "", "github or gitlab")
	fs.StringVar(&s.Format, "format", "", "manifests or helm")
	fs.StringVar(&s.GitOps, "gitops", "", "argocd or flux")
	return d.cli(ctx, fs, deliveryUsage, args, in, out, stderr)
}

func newDelivery() deliveryCommand[source.DeliverySpec] {
	return deliveryCommand[source.DeliverySpec]{name: "delivery", describe: describeDelivery, apply: change.Delivery}
}

func describeDelivery(s source.DeliverySpec, dialog bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Offline preview | CI/CD delivery\nRepository: %s | base: %s\nRemote: %s\nNew output directory: %s\n",
		s.Repo, s.Base, s.Remote, s.Output)
	fmt.Fprintf(&b, "Application: %s/%s | TCP port: %d | replicas: %d\nImage: %s\nCI: %s | format: %s | GitOps: %s\n",
		s.Namespace, s.Name, s.Port, s.Replicas, s.Image, s.CI, s.Format, s.GitOps)
	fmt.Fprintln(&b, "Inspect the committed tree, then export a local review bundle outside the checkout. No checkout changes, push or deployment.")
	if dialog {
		fmt.Fprintln(&b, "Введите yes для чтения коммита. Запись файлов в новый каталог вне репозитория требует отдельного подтверждения. Отправки в Git и развёртывания не будет.")
	}
	return b.String()
}

// Both operations use the same read consent, plan approval and report format.
type deliveryCommand[S interface{ Validate() error }] struct {
	name              string
	spec              S
	run, json, dialog bool
	describe          func(S, bool) string
	apply             func(context.Context, S, func(context.Context, string) string, func(string)) (change.DeliveryResult, error)
}

type deliveryReport[S any] struct {
	Command string `json:"command"`
	Spec    S      `json:"spec"`
	change.DeliveryResult
}

func (d *deliveryCommand[S]) cli(ctx context.Context, fs *flag.FlagSet, usage string, args []string, in io.Reader, out, stderr io.Writer) int {
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	fs.BoolVar(&d.run, "run", false, "prompt before reads and again before changes")
	fs.BoolVar(&d.json, "json", false, "write a JSON report to stdout")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "opendevops: unexpected positional argument; see %s --help\n", d.name)
		return 2
	}
	c := chat{reader: bufio.NewReader(in), out: out, prompts: stderr}
	if err := d.execute(ctx, &c); err != nil {
		fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
		return 2
	}
	return 0
}

func (d deliveryCommand[S]) execute(ctx context.Context, c *chat) error {
	if err := d.spec.Validate(); err != nil {
		return err
	}
	r := deliveryReport[S]{Command: d.name, Spec: d.spec, DeliveryResult: change.DeliveryResult{Status: "preview"}}
	var err error
	if d.run {
		if err := c.confirm(ctx, d.describe(d.spec, d.dialog)+"Allow these reads before separate write approval?"); err != nil {
			return err
		}
		review := operationReview{c: c, dialog: d.dialog}
		r.DeliveryResult, err = d.apply(ctx, d.spec, review.confirm, review.progress)
		err = errors.Join(err, review.err)
	}
	if d.json {
		return errors.Join(err, json.NewEncoder(c.out).Encode(r))
	}
	if !d.run {
		_, err := fmt.Fprintln(c.out, d.describe(d.spec, false)+"Add --run to review and approve changes.")
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "OpenDevOps %s | %s\n", r.Command, r.Status)
	if r.PlanID != "" {
		fmt.Fprintln(&b, "Plan ID:", r.PlanID)
	}
	if r.Commit != "" {
		fmt.Fprintf(&b, "Commit: %s | runtime: %s | files: %d\n", r.Commit, r.Runtime, len(r.Files))
	}
	_, writeErr := io.WriteString(c.out, b.String())
	return errors.Join(err, writeErr)
}
