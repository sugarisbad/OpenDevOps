package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const opsUsage = `Usage: opendevops ops --kubeconfig ABS --context NAME [--node NAME]
  [--target-version 1.NN] [--node-hourly-cents N]
  [--expect-workers N --expect-version VERSION] [--run] [--json]

Preview cluster maintenance checks offline. With --run, type yes to read the
server version and nodes. Read-only: no cordon, drain or upgrade.`

type opsOptions struct {
	spec              source.OpsSpec
	run, json, dialog bool
}

func (o *opsOptions) hourlyCents(value string) error {
	n, err := strconv.ParseUint(value, 10, 31)
	if err != nil {
		return errors.New("expected a nonnegative decimal integer for USD cents per node-hour")
	}
	o.spec.NodeHourlyCents = int(n)
	return nil
}

func runOps(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	var o opsOptions
	fs := flag.NewFlagSet("ops", flag.ContinueOnError)
	s := &o.spec
	fs.StringVar(&s.Kubeconfig, "kubeconfig", "", "absolute local kubeconfig file path")
	fs.StringVar(&s.Context, "context", "", "explicit Kubernetes context")
	fs.StringVar(&s.Node, "node", "", "node name for a maintenance preview")
	fs.Func("expect-workers", "verify the exact number of Ready workers (1–12)", platformNumber(&s.ExpectWorkers))
	fs.StringVar(&s.ExpectVersion, "expect-version", "", "verify managed server minor or exact K3s release and DNS endpoints")
	fs.StringVar(&s.TargetVersion, "target-version", "", "Kubernetes minor version for an upgrade preview (1.NN)")
	fs.Func("node-hourly-cents", "USD cents per node-hour for a monthly estimate (0–1000000, 0 skips)", o.hourlyCents)
	fs.BoolVar(&o.run, "run", false, "prompt before read-only cluster inspection")
	fs.BoolVar(&o.json, "json", false, "write the JSON report to stdout")
	return runKubeCLI(fs, opsUsage, args, in, out, stderr, func(c *chat) error {
		return o.execute(ctx, c, source.InspectOps)
	})
}

type opsReport struct {
	Command string            `json:"command"`
	Spec    source.OpsSpec    `json:"spec"`
	Status  string            `json:"status"`
	Report  *source.OpsReport `json:"report,omitempty"`
}

func (o opsOptions) description() string {
	var b strings.Builder
	s := o.spec
	fmt.Fprintf(&b, "Offline preview | Kubernetes cluster maintenance | read-only\nKubeconfig: %s\nContext %q\n", s.Kubeconfig, s.Context)
	if s.ExpectWorkers != 0 {
		fmt.Fprintf(&b, "Read kube-system namespace identity and kube-dns EndpointSlices, server version and all nodes. Expect version %s and %d Ready workers (plus one server for K3s).\n", s.ExpectVersion, s.ExpectWorkers)
	} else {
		fmt.Fprintln(&b, "Verify the default namespace, read the server version and list all nodes to review readiness, scheduling and allocatable CPU and memory.")
	}
	if s.Node != "" {
		fmt.Fprintln(&b, "Maintenance preview for node:", s.Node)
	}
	if s.TargetVersion != "" {
		fmt.Fprintln(&b, "Upgrade preview to Kubernetes", s.TargetVersion)
	}
	if s.NodeHourlyCents > 0 {
		fmt.Fprintf(&b, "Cost estimate: %d USD cents per node-hour × 730 hours × all nodes.\n", s.NodeHourlyCents)
	}
	fmt.Fprintln(&b, "No cordon, drain or upgrade will be performed.")
	if o.dialog {
		if s.ExpectWorkers != 0 {
			fmt.Fprintln(&b, "Дополнительно проверяем пространство имён kube-system и конечные точки kube-dns.")
		}
		fmt.Fprintln(&b, "Введите yes для чтения версии Kubernetes и списка всех узлов. Изменений в кластере не будет.")
	}
	return b.String()
}

func (o opsOptions) execute(ctx context.Context, c *chat, inspect func(context.Context, source.OpsSpec) (source.OpsReport, error)) error {
	if err := o.spec.Validate(); err != nil {
		return err
	}
	r := opsReport{Command: "ops", Spec: o.spec, Status: "preview"}
	var err error
	if o.run {
		if err := c.confirm(ctx, o.description()+"Read live Kubernetes state?"); err != nil {
			return err
		}
		var report source.OpsReport
		report, err = inspect(ctx, o.spec)
		if err != nil {
			r.Status = "read_failed"
		} else {
			r.Status, r.Report = "inspected", &report
			if report.ClusterCheck == "not_ready" {
				err = errors.New("expected cluster readiness not verified")
			}
		}
	}
	if o.json {
		return errors.Join(err, json.NewEncoder(c.out).Encode(r))
	}
	if !o.run {
		_, err := fmt.Fprintln(c.out, o.description()+"Add --run to inspect live state.")
		return err
	}
	var result strings.Builder
	fmt.Fprintln(&result, "OpenDevOps ops |", r.Status)
	if r.Report != nil {
		for _, line := range r.Report.Lines() {
			fmt.Fprintln(&result, printable(line))
		}
	}
	_, writeErr := io.WriteString(c.out, result.String())
	return errors.Join(err, writeErr)
}
