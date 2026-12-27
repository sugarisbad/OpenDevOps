//go:build js && wasm

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

const browserHelp = `OpenDevOps browser CLI — offline, read-only
agent investigate f1 [f2] (incident log, follow-up)
help | version | demo [ci|terraform|diagnose|review|ansible]
ci f1 | terraform f1 [f2] | opentofu f1
cluster NAMESPACE f1 f2 f3 (pods, events, releases)
diagnose f1 (log, YAML or plain text)
review f1 (diff) | ansible f1 (JSON)
Use the file picker before running a command; files get numbered aliases (f1, f2...).
Commands use these aliases, not paths. Files stay in this tab.
Cloud access, apply, shell, SSH, Git operations and live queries require the native CLI.`

func cli(command string, files map[string]string) (any, error) {
	if len(command) > 512 {
		return nil, errors.New("command too long")
	}
	if len(files) > 20 {
		return nil, errors.New("too many files")
	}
	size := 0
	for _, s := range files {
		size += len(s)
		if len(s) > 10*1024*1024 || size > 20*1024*1024 {
			return nil, errors.New("files too large")
		}
	}
	a := strings.Fields(command)
	if len(a) > 0 && a[0] == "opendevops" {
		a = a[1:]
	}
	if len(a) == 0 {
		return nil, errors.New("type help for commands")
	}
	if len(a) == 1 {
		switch a[0] {
		case "help", "--help":
			return map[string]string{"output": browserHelp}, nil
		case "version", "--version":
			return map[string]string{"output": "OpenDevOps 3.0.0 · Browser WASM"}, nil
		}
	}
	if a[0] == "demo" && len(a) <= 2 {
		name := "ci"
		if len(a) == 2 {
			name = a[1]
		}
		switch name {
		case "ci":
			return analysis.CI(`{"jobs":[{"name":"build","conclusion":"success"},{"name":"deploy","conclusion":"failure","steps":[{"name":"helm upgrade","conclusion":"failure"}]}]}`)
		case "terraform":
			return analysis.Terraform(`{"format_version":"1.2","resource_changes":[{"address":"example.demo","change":{"actions":["delete","create"]}}]}`)
		case "diagnose":
			return map[string]any{"findings": analysis.Diagnose("Warning CrashLoopBackOff: previous container terminated OOMKilled", false)}, nil
		case "review":
			f, e := analysis.Review("diff --git a/Dockerfile b/Dockerfile\n--- a/Dockerfile\n+++ b/Dockerfile\n@@ -0,0 +1 @@\n+FROM nginx:latest\n")
			return map[string]any{"findings": f}, e
		case "ansible":
			return analysis.Ansible(`{"plays":[{"tasks":[{"task":{"name":"demo"},"hosts":{"test":{"failed":true,"changed":false,"unreachable":false}}}]}]}`)
		default:
			return nil, errors.New("unknown demo; type help")
		}
	}
	if a[0] == "agent" {
		if len(a) < 3 || len(a) > 4 || a[1] != "investigate" {
			return nil, errors.New("expected agent investigate f1 [f2]")
		}
		first, ok := files[a[2]]
		if !ok {
			return nil, errors.New("incident log missing")
		}
		var next string
		if len(a) == 4 {
			next, ok = files[a[3]]
			if !ok || a[2] == a[3] {
				return nil, errors.New("attach a separate follow-up")
			}
		}
		return analysis.Investigate(context.Background(), first, next, analysis.IncidentPolicy{Budget: 5}, nil), nil
	}
	var r request
	switch a[0] {
	case "ci", "diagnose", "review", "ansible":
		if len(a) != 2 {
			return nil, errors.New("expected one file alias")
		}
	case "opentofu":
		if len(a) != 2 {
			return nil, errors.New("expected one file alias")
		}
	case "terraform":
		if len(a) < 2 || len(a) > 3 {
			return nil, errors.New("expected one or two file aliases")
		}
	case "cluster":
		if len(a) != 5 {
			return nil, errors.New("expected namespace and three file aliases")
		}
		r.Namespace = a[1]
		a = append(a[:1], a[2:]...)
	default:
		return nil, errors.New("unsupported browser command; use the native OpenDevOps CLI")
	}
	for _, name := range a[1:] {
		value, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("file alias not attached")
		}
		r.Documents = append(r.Documents, value)
	}
	switch a[0] {
	case "diagnose":
		return map[string]any{"findings": analysis.Diagnose(r.Documents[0], false)}, nil
	case "review":
		f, e := analysis.Review(r.Documents[0])
		return map[string]any{"findings": f}, e
	case "ansible":
		return analysis.Ansible(r.Documents[0])
	case "opentofu":
		return analysis.OpenTofu(r.Documents[0])
	case "terraform":
		r.Kind = "plan"
	default:
		r.Kind = a[0]
	}
	return analyze(r)
}
