package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const changeUsage = `Usage: opendevops change scale --context NAME --namespace NS --name DEPLOYMENT --from N --to N [--engine terraform|ansible] [--dry-run | --run] [--json]

Preview only by default. --run reads the live Deployment scale and requires
approval of the exact change and its conditional rollback before writing.
An optional engine runs a built-in local template to produce the scale patch.
Only kubectl can submit the reviewed patch.`

func runChange(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, changeUsage)
		return 0
	}
	if len(args) == 0 || args[0] != "scale" {
		fmt.Fprintln(stderr, changeUsage)
		return 2
	}
	fs := flag.NewFlagSet("change scale", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, changeUsage); fs.PrintDefaults() }
	var req change.Request
	fs.Func("engine", "prepare and execute a built-in terraform or ansible scale template", func(v string) error {
		if req.Engine != "" || (v != "terraform" && v != "ansible") {
			return errors.New("choose exactly one of terraform or ansible")
		}
		req.Engine = v
		return nil
	})
	fs.StringVar(&req.Target.Context, "context", "", "explicit kubeconfig context")
	fs.StringVar(&req.Target.Namespace, "namespace", "", "explicit namespace")
	fs.StringVar(&req.Target.Name, "name", "", "Deployment name")
	from := fs.String("from", "", "expected desired replicas (1–100)")
	to := fs.String("to", "", "new desired replicas (1–100)")
	dry := fs.Bool("dry-run", false, "preview offline (default)")
	execute := fs.Bool("run", false, "read live state, ask for exact approval and apply")
	asJSON := fs.Bool("json", false, "write the report to stdout as JSON")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	if fs.NArg() != 0 {
		return fail(errors.New("unexpected positional argument; see change --help"))
	}
	if *dry && *execute {
		return fail(errors.New("choose --dry-run or --run"))
	}
	var err error
	req.From, err = strconv.Atoi(*from)
	if err != nil {
		return fail(errors.New("supply --from with the current replica count"))
	}
	req.To, err = strconv.Atoi(*to)
	if err != nil {
		return fail(errors.New("supply --to with the new replica count"))
	}
	if err := req.Validate(); err != nil {
		return fail(err)
	}
	return executeScale(ctx, req, *execute, *asJSON, in, out, stderr)
}

func executeScale(ctx context.Context, req change.Request, execute, asJSON bool, in io.Reader, out, stderr io.Writer) int {
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	r := struct {
		Command   string `json:"command"`
		Operation string `json:"operation"`
		change.Request
		change.Result
	}{Command: "change", Operation: change.Operation, Request: req, Result: change.Result{Status: "preview"}}
	var runErr error
	if execute {
		audit, err := openScaleAudit()
		if err != nil {
			return fail(err)
		}
		runner := change.Runner{Cluster: source.Scaler{}, Record: audit.Record,
			Confirm: func(ctx context.Context, p change.Review) string { return approveScale(ctx, p, in, stderr) }}
		r.Result, runErr = runner.Run(ctx, req)
		runErr = errors.Join(runErr, audit.Close())
	}
	if asJSON {
		runErr = errors.Join(runErr, json.NewEncoder(out).Encode(r))
	} else {
		fmt.Fprintf(out, "OpenDevOps change | %s\n%s\n", r.Status, describeScale(req))
		if r.InputSHA256 != "" {
			fmt.Fprintln(out, describeEvidence(r.ScaleEvidence))
		}
		if r.PlanID != "" {
			fmt.Fprintln(out, "Plan ID:", r.PlanID)
		}
		if !execute {
			fmt.Fprintln(out, "Offline preview. Add --run to check live state and review before writing.")
		}
	}
	if runErr != nil {
		return fail(runErr)
	}
	return 0
}

func openScaleAudit() (*change.Audit, error) {
	path, err := config.Path()
	if err != nil {
		return nil, errors.New("cannot locate audit directory")
	}
	return change.OpenAudit(filepath.Dir(path))
}

func describeScale(req change.Request) string {
	desc := fmt.Sprintf("Context %q | Deployment %s/%s | desired replicas: %d -> %d", req.Target.Context, req.Target.Namespace, req.Target.Name, req.From, req.To)
	if req.Engine != "" {
		desc += "\nPatch engine: " + req.Engine + " (built-in template, local execution)"
	}
	return desc
}

func describeEvidence(e source.ScaleEvidence) string {
	return fmt.Sprintf("Engine version %s | kubectl %s\nInputs SHA-256: %s\nWorkspace SHA-256: %s", e.ToolVersion, e.KubectlVersion, e.InputSHA256, e.WorkspaceSHA256)
}

func approveScale(ctx context.Context, p change.Review, in io.Reader, stderr io.Writer) string {
	description := describeScale(p.Request)
	if p.Engine != "" {
		description += "\n" + describeEvidence(p.ScaleEvidence)
	}
	_, err := fmt.Fprintf(stderr, `%s
UID %q | resourceVersion %q | expires %s
Verify desired replicas only. If the verification read fails, attempt to restore %d replicas only at the exact post-write version.
Type approve %s to continue: `, description, p.Before.UID, p.Before.ResourceVersion, p.Expires.Format(time.RFC3339), p.From, p.ID())
	if err != nil {
		return ""
	}
	return readApproval(ctx, in, stderr)
}

func readApproval(ctx context.Context, in io.Reader, stderr io.Writer) string {
	defer fmt.Fprintln(stderr)
	line := confirmationLine(ctx, in, 80)
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	id, ok := strings.CutPrefix(line, "approve ")
	if !ok || ctx.Err() != nil {
		return ""
	}
	return id
}
