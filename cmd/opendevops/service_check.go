package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"io"
	"time"
)

func runServiceCheck(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("service-check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	live := fs.Bool("run", false, "read a selected pod, EndpointSlices and events instead of JSON stdin")
	release := fs.String("helm-release", "", "also read up to 32 matching Helm revisions")
	previous := fs.Bool("previous", false, "also read previous logs for one container, 100 lines / 16 KiB / 1h")
	k := fs.String("kubeconfig", "", "absolute kubeconfig path")
	c := fs.String("context", "", "context")
	ns := fs.String("namespace", "", "application namespace")
	service := fs.String("service", "", "service")
	pod := fs.String("pod", "", "pod")
	container := fs.String("container", "", "container")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	var input struct {
		Before *source.ServiceSample
		After  source.ServiceSample
	}
	if *live {
		ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		s, err := source.ReadService(ctx, *k, *c, *ns, *service, *pod, *container, *previous, *release)
		if err != nil {
			fmt.Fprintln(stderr, "Read failed. Check scope, access and evidence availability.")
			return 1
		}
		input.After = s
	} else {
		if fs.NFlag() != 0 {
			return 2
		}
		b, err := io.ReadAll(io.LimitReader(in, 2097153))
		if err != nil || len(b) > 2097152 || json.Unmarshal(b, &input) != nil {
			fmt.Fprintln(stderr, "Expected service-check JSON up to 2 MiB")
			return 2
		}
	}
	report, err := source.CompareService(input.Before, input.After)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return 1
	}
	return 0
}

func runChartCheck(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "Usage: opendevops chart-check < charts.json")
		return 2
	}
	var input source.ChartPair
	b, err := io.ReadAll(io.LimitReader(in, 2097153))
	if err != nil || len(b) > 2097152 || json.Unmarshal(b, &input) != nil {
		fmt.Fprintln(stderr, "Expected two local chart revisions up to 2 MiB")
		return 2
	}
	report, err := source.ReviewCharts(ctx, input)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return 1
	}
	return 0
}
