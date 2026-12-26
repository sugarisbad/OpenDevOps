package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func releaseFile(t *testing.T, data string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "scope.json")
	if e := os.WriteFile(file, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	return file
}

const testPipelineScope = `{"project":"42","sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`

func TestRegionalLiveCLI(t *testing.T) {
	isolatedConfig(t)
	// No usable endpoint or token. These tests never contact a provider.
	for _, k := range []string{"OPENDEVOPS_YC_IAM", "OPENDEVOPS_GITFLIC_URL", "OPENDEVOPS_GITFLIC_TOKEN"} {
		t.Setenv(k, "")
	}
	f := releaseFile(t, testPipelineScope)
	args := []string{"chat", "--agent", "--provider", "offline", "--regional-live", f}
	out, p := compatRun(t, append(args, "check"), "yes\nyes\n", 0)
	if !strings.Contains(out, "gitflic.pipeline: configuration") || !strings.Contains(p, "GitFlic project 42") {
		t.Fatal(out, p)
	}
	compatRun(t, append(args, "check"), "yes\nno\n", 2)
	compatRun(t, append(args, "--regional-snapshot", f, "check"), "yes\nyes\n", 2)
	compatRun(t, append(args, "--regional-recheck", "check"), "yes\nyes\nyes\n", 2)
	for _, bad := range []string{strings.Replace(testPipelineScope, "{", `{"Project":"1",`, 1), testPipelineScope + "{}", strings.Replace(testPipelineScope, "{", `{"endpoint":"https://example.org",`, 1), `{"sha":null}`, `{"project":"1"}`} {
		if _, e := readLiveScope(releaseFile(t, bad)); e == nil {
			t.Error("accepted invalid scope")
		}
	}
}

func TestRegionalRecheck(t *testing.T) {
	for _, mode := range []string{"same", "denied", "recovered", "uid", "scope", "changed", "blocked", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			path := releaseFile(t, testPipelineScope)
			var output bytes.Buffer
			c := chat{reader: bufio.NewReader(strings.NewReader("yes\nyes\nyes\nyes\n")), out: &output, prompts: &output}
			attempts := 0
			read := func(ctx context.Context, s source.RegionalScope, confirm func(string) bool) (analysis.RegionalEvidence, error) {
				attempts++
				var r analysis.RegionalEvidence
				if !confirm("gitflic") {
					return r, errors.New("denied")
				}
				r.Pipelines = []analysis.RegionalPipeline{{ID: "1", SHA: s.SHA, Status: "failed"}}
				if attempts == 1 {
					switch mode {
					case "scope":
						if e := os.WriteFile(path, []byte(strings.Replace(testPipelineScope, "42", "99", 1)), 0600); e != nil {
							t.Fatal(e)
						}
					case "blocked":
						r.CIError = "forbidden"
					case "cancelled":
						cancel()
					}
				} else {
					switch mode {
					case "uid":
						r.Deployment.Metadata.UID = "replacement"
					case "changed":
						r.Server = "other"
					case "denied":
						return r, errors.New("not allowed")
					case "recovered":
						r.Pipelines[0].Status = "success"
					}
				}
				return r, nil
			}
			_, _, e := c.releaseLive(ctx, releaseOptions{live: path, recheck: true}, read)
			ok := mode == "same" || mode == "recovered"
			if (e == nil) != ok || attempts > 2 {
				t.Fatal(e, attempts)
			}
			if (mode == "scope" || mode == "blocked" || mode == "cancelled") && attempts != 1 {
				t.Fatal("unexpected retry")
			}
			if ok && (attempts != 2 || strings.Count(output.String(), "Type yes") != 2) {
				t.Fatal(output.String())
			}
			if mode == "recovered" && !strings.Contains(output.String(), "recovery unconfirmed") {
				t.Fatal("claimed recovery")
			}
		})
	}
}
