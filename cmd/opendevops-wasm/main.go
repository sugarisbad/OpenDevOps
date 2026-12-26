//go:build js && wasm

// Browser adapter: only the in-memory renderers and offline checks are exported.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"syscall/js"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type request struct {
	Command   string             `json:"command"`
	Files     map[string]string  `json:"files"`
	Kind      string             `json:"kind"`
	Spec      source.InfraSpec   `json:"spec"`
	Yandex    source.ClusterSpec `json:"yandex"`
	Documents []string           `json:"documents"`
	Namespace string             `json:"namespace"`
}

func render(spec source.InfraSpec) (any, error) {
	// No filesystem is used; Validate requires a clean absolute project path.
	spec.Output = "/project"
	files, err := spec.Files()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, name := range []string{"main.tf", ".gitignore", "bootstrap.yml", "terraform.tfvars.json"} {
		if text, ok := files[name]; ok {
			f, err := writer.Create(name)
			if err != nil {
				return nil, err
			}
			if _, err := f.Write([]byte(text)); err != nil {
				return nil, err
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return map[string]any{"files": files, "archive": base64.StdEncoding.EncodeToString(buf.Bytes()), "estimate": spec.Estimate()}, nil
}

func analyze(r request) (any, error) {
	d := r.Documents
	switch {
	case r.Kind == "cli":
		return cli(r.Command, r.Files)
	case r.Kind == "infra":
		return render(r.Spec)
	case r.Kind == "provision":
		s := r.Yandex
		// The offline preview validates path syntax but never opens SSH files.
		// Real paths are supplied only when running the local CLI.
		if s.Mode == "k3s" {
			s.PublicKey, s.Identity, s.KnownHosts = "/preview/id.pub", "/preview/id", "/preview/known_hosts"
		}
		if err := s.Validate(); err != nil {
			return nil, err
		}
		steps, estimate := s.Steps(), s.Estimate()
		// Match the CLI preview: never include local SSH paths in the export.
		s.PublicKey, s.Identity, s.KnownHosts = "", "", ""
		return map[string]any{
			"command": "provision", "cloud": "Yandex Cloud", "status": "preview",
			"spec": s, "steps": steps, "estimate": estimate,
		}, nil
	case r.Kind == "ci" && len(d) == 1:
		return analysis.CI(d[0])
	case r.Kind == "plan" && len(d) == 1:
		return analysis.Terraform(d[0])
	case r.Kind == "plan" && len(d) == 2:
		return analysis.ComparePlans(d[0], d[1])
	case r.Kind == "cluster" && len(d) == 3 && r.Namespace != "":
		var cluster analysis.Cluster
		for i, k := range []string{"pods", "events", "releases"} {
			if err := cluster.Add(k, d[i]); err != nil {
				return nil, err
			}
		}
		var pods struct {
			Items []struct{ Metadata struct{ Namespace string } }
		}
		if json.Unmarshal([]byte(d[0]), &pods) != nil || !slices.ContainsFunc(pods.Items, func(p struct{ Metadata struct{ Namespace string } }) bool {
			return p.Metadata.Namespace == r.Namespace
		}) {
			return nil, errors.New("no pods in this namespace")
		}
		evidence, findings := cluster.Correlate(r.Namespace)
		return map[string]any{"evidence": evidence, "findings": findings}, nil
	}
	return nil, errors.New("check the required files and namespace")
}

func main() {
	js.Global().Set("openDevOps", js.FuncOf(func(_ js.Value, args []js.Value) any {
		var r request
		if len(args) != 1 || json.Unmarshal([]byte(args[0].String()), &r) != nil {
			return `{"error":"invalid input"}`
		}
		result, err := analyze(r)
		if err != nil {
			result = map[string]string{"error": err.Error()}
		}
		data, err := json.Marshal(result)
		if err != nil {
			return `{"error":"cannot serialize result"}`
		}
		return string(data)
	}))
	select {}
}
