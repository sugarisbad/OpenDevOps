package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const platformUsage = `Usage: opendevops platform [--run] [--json] --kubeconfig ABS --context NAME --namespace NS
  --name NAME --image registry/path@sha256:HEX --port 8080 --replicas 1
  [--max-replicas N] [--host FQDN --ingress-class CLASS [--tls-secret NAME] [--external-dns]]
  [--pull-secret NAME] [--object-secret NAME]
  [--database postgres|mysql|redis --db-secret NAME --storage-gib N [--storage-class NAME]
    [--snapshot-class NAME] [--restore-from NAME]]

Offline preview by default. Use --json to inspect the full Kubernetes manifests.
Supply names of existing Secrets, never their values. With --run, type yes for
live reads, then approve PLAN_ID to authorize writes.`

type platformOptions struct {
	spec              source.PlatformSpec
	run, json, dialog bool
}

// Keep both entry points decimal-only. Objects checks the ranges together.
func platformNumber(dst *int) func(string) error {
	return func(value string) error {
		n, err := strconv.ParseUint(value, 10, 31)
		if err != nil || n == 0 {
			return errors.New("expected a positive decimal integer")
		}
		*dst = int(n)
		return nil
	}
}

func runPlatform(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	var o platformOptions
	fs := flag.NewFlagSet("platform", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, platformUsage); fs.PrintDefaults() }
	fs.BoolVar(&o.run, "run", false, "prompt before live reads and again before changes")
	fs.BoolVar(&o.json, "json", false, "write the JSON report and manifests to stdout")
	s := &o.spec
	fs.StringVar(&s.Kubeconfig, "kubeconfig", "", "absolute local kubeconfig file path")
	fs.StringVar(&s.Context, "context", "", "explicit Kubernetes context")
	fs.StringVar(&s.Namespace, "namespace", "", "existing application namespace")
	fs.StringVar(&s.Name, "name", "", "application name (1–24 lowercase letters, digits and hyphens)")
	fs.StringVar(&s.Image, "image", "", "fully qualified application image pinned by SHA-256")
	fs.Func("port", "application TCP port (1–65535)", platformNumber(&s.Port))
	fs.Func("replicas", "initial and minimum replica count (1–100)", platformNumber(&s.Replicas))
	fs.Func("max-replicas", "enable CPU autoscaling up to this count (at most 100)", platformNumber(&s.MaxReplicas))
	fs.StringVar(&s.Host, "host", "", "ingress DNS hostname")
	fs.StringVar(&s.IngressClass, "ingress-class", "", "ingress class for --host")
	fs.StringVar(&s.TLSSecret, "tls-secret", "", "existing ingress TLS Secret name")
	fs.BoolVar(&s.ExternalDNS, "external-dns", false, "annotate the ingress for ExternalDNS")
	fs.StringVar(&s.PullSecret, "pull-secret", "", "existing registry pull Secret name")
	fs.StringVar(&s.ObjectSecret, "object-secret", "", "existing S3-compatible storage Secret name")
	fs.StringVar(&s.Database, "database", "", "deploy postgres, mysql or redis")
	fs.StringVar(&s.DBSecret, "db-secret", "", "existing database password Secret name")
	fs.Func("storage-gib", "database volume size in GiB (1–1024)", platformNumber(&s.StorageGiB))
	fs.StringVar(&s.StorageClass, "storage-class", "", "database storage class (otherwise cluster default)")
	fs.StringVar(&s.SnapshotClass, "snapshot-class", "", "take a database volume snapshot using this class")
	fs.StringVar(&s.RestoreFrom, "restore-from", "", "initialize the new database volume from this VolumeSnapshot")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "opendevops: unexpected positional argument; see platform --help")
		return 2
	}
	c := chat{reader: bufio.NewReader(in), out: out, prompts: stderr}
	if err := o.execute(ctx, &c, change.Platform); err != nil {
		fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
		return 2
	}
	return 0
}

type platformReport struct {
	Command string                  `json:"command"`
	Spec    source.PlatformSpec     `json:"spec"`
	Objects []source.PlatformObject `json:"objects"`
	change.PlatformResult
}

type platformFunc func(context.Context, source.PlatformSpec, func(context.Context, string) string, func(string)) (change.PlatformResult, error)

func (o platformOptions) execute(ctx context.Context, c *chat, apply platformFunc) error {
	objects, err := o.spec.Objects()
	if err != nil {
		return err
	}
	r := platformReport{Command: "platform", Spec: o.spec, Objects: objects, PlatformResult: change.PlatformResult{Status: "preview"}}
	if o.run {
		prompt := r.description()
		if o.dialog {
			prompt += "Введите yes для проверки кластера. Изменения требуют отдельного подтверждения.\n"
		}
		if err := c.confirm(ctx, prompt+"Read live Kubernetes state before separate write approval?"); err != nil {
			return err
		}
		review := operationReview{c: c, dialog: o.dialog}
		r.PlatformResult, err = apply(ctx, o.spec, review.confirm, review.progress)
		err = errors.Join(err, review.err)
	}
	if o.json {
		return errors.Join(err, json.NewEncoder(c.out).Encode(r))
	}
	if !o.run {
		_, err := fmt.Fprintln(c.out, r.description()+"Add --run to review live state and approve changes.")
		return err
	}
	var result strings.Builder
	fmt.Fprintf(&result, "OpenDevOps platform | %s | completed: %d\n", r.Status, r.Completed)
	if r.PlanID != "" {
		fmt.Fprintln(&result, "Plan ID:", r.PlanID)
	}
	_, writeErr := io.WriteString(c.out, result.String())
	return errors.Join(err, writeErr)
}
