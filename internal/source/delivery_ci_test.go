package source

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func deliveryCISpec(t *testing.T) DeliverySpec {
	t.Helper()
	output, err := filepath.Abs("bundle")
	if err != nil {
		t.Fatal(err)
	}
	return DeliverySpec{
		Repo: ".", Output: output, Base: "release/v2", Remote: "https://github.com/acme/orders.git",
		Name: "orders", Namespace: "shop", Port: 8080, Replicas: 2,
		Image: "registry.example.org/org/app@sha256:" + strings.Repeat("a", 64),
		CI:    "github", Format: "manifests", GitOps: "argocd",
	}
}

func TestDeliveryCI(t *testing.T) {
	for ci, path := range map[string]string{"github": ".github/workflows/delivery.yml", "gitlab": ".gitlab-ci.yml"} {
		for runtime, test := range map[string]string{"go": "go test ", "node": "npm test", "python": "python -m unittest discover"} {
			for format, render := range map[string]string{"helm": "helm template review /deploy", "manifests": "kubectl kustomize /deploy"} {
				t.Run(ci+"/"+runtime+"/"+format, func(t *testing.T) {
					s := deliveryCISpec(t)
					s.CI, s.Format = ci, format
					p := DeliveryProject{Runtime: runtime, Entry: "$(untrusted)", Commit: "untrusted"}
					files, err := DeliveryCI(s, p)
					if err != nil || len(files) != 1 || files[path] == "" {
						t.Fatalf("unexpected CI output for %s: %v", path, err)
					}
					doc := files[path]
					for _, unsafe := range []string{"untrusted", s.Remote, s.Image, "pull_request", "gitops/", "kubectl apply", "helm upgrade", "git push", ":latest"} {
						if strings.Contains(doc, unsafe) {
							t.Errorf("unexpected %q in workflow", unsafe)
						}
					}
					build, publish, ok := strings.Cut(doc, "publish:\n    needs: build")
					if ci == "gitlab" {
						build, publish, ok = strings.Cut(doc, "\npublish:\n")
					}
					if !ok || strings.Contains(build, "$REGISTRY_PASSWORD") || strings.Contains(build, "docker login") ||
						strings.Contains(publish, "checkout") || strings.Contains(publish, "docker build") || strings.Contains(publish, "docker run") {
						t.Fatal("build and credentialed publication must be separate jobs")
					}
					for _, want := range []string{"docker build --tag delivery:tested .", test, render, "docker save --output candidate/image.tar delivery:tested"} {
						if !strings.Contains(build, want) {
							t.Errorf("missing build step %q", want)
						}
					}
					for _, want := range []string{"'registry.example.org/org/app'", "docker load --input candidate/image.tar", "--password-stdin",
						`docker push "$target"`, "^sha256:[0-9a-f]{64}$", `"$IMAGE_REPOSITORY" "$digest" | tee image-digest.txt`} {
						if !strings.Contains(publish, want) {
							t.Errorf("missing publication safeguard %q", want)
						}
					}
				})
			}
		}
	}
}

func TestDeliveryCIRejectsInvalidInput(t *testing.T) {
	for _, field := range []string{"Base", "CI", "Image", "Runtime"} {
		s, p := deliveryCISpec(t), DeliveryProject{Runtime: "go"}
		switch field {
		case "Base":
			s.Base = "main' || true"
		case "CI":
			s.CI = "unknown"
		case "Image":
			s.Image = "registry.example.org/org/app:latest"
		case "Runtime":
			p.Runtime = "node; exit 0"
		}
		if files, err := DeliveryCI(s, p); err == nil || files != nil {
			t.Errorf("accepted invalid %s", field)
		}
	}
}

// Exercise the actual YAML types, job gates and block scalars when PyYAML
// is already available. No registry, CI service or package download is needed.
func TestDeliveryCIYAML(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	python, err := exec.LookPath("python")
	if err != nil {
		python, err = exec.LookPath("python3")
	}
	if err != nil || exec.CommandContext(ctx, python, "-B", "-c", "import yaml").Run() != nil {
		t.Skip("offline PyYAML not installed")
	}
	docs := map[string]string{}
	for _, ci := range []string{"github", "gitlab"} {
		s := deliveryCISpec(t)
		s.CI = ci
		files, err := DeliveryCI(s, DeliveryProject{Runtime: "go"})
		if err != nil {
			t.Fatal(err)
		}
		for _, doc := range files {
			docs[ci] = doc
		}
	}
	data, err := json.Marshal(docs)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, python, "-B", "-c", `
import json, re, sys, yaml
docs = json.load(sys.stdin)
gh, gl = (yaml.safe_load(docs[ci]) for ci in ("github", "gitlab"))
assert list(gh["on"]) == ["workflow_dispatch"]
assert gh["on"]["workflow_dispatch"]["inputs"]["publish"]["default"] is False
assert gh["permissions"] == {"contents": "read"}
build, publish = gh["jobs"]["build"], gh["jobs"]["publish"]
assert build["if"] == "github.ref_protected && github.ref == 'refs/heads/release/v2'"
assert publish["needs"] == "build" and publish["if"] == "inputs.publish"
assert publish["environment"] == "registry"
assert publish["steps"][-1]["with"]["path"] == "image-digest.txt"
for job in (build, publish):
    for step in job["steps"]:
        if "uses" in step:
            assert re.fullmatch(r"actions/[\w-]+@[0-9a-f]{40}", step["uses"])
rules = gl["workflow"]["rules"]
assert rules == [{"if": '$CI_PIPELINE_SOURCE == "web" && $CI_COMMIT_BRANCH == "release/v2" && $CI_COMMIT_REF_PROTECTED == "true"'}, {"when": "never"}]
assert gl["publish"]["when"] == "manual" and gl["publish"]["needs"] == ["build"]
assert gl["publish"]["environment"]["name"] == "registry"
assert gl["publish"]["variables"]["GIT_STRATEGY"] == "empty"
assert gl["publish"]["artifacts"]["paths"] == ["image-digest.txt"]
for job, key in ((build, "build"), (publish, "publish")):
    script, = gl[key]["script"]
    assert script in [step.get("run") for step in job["steps"]]
    assert "release/v2" not in script and "registry.example.org" not in script
assert "\nRENDER\n" in gl["build"]["script"][0]
`)
	cmd.Stdin = strings.NewReader(string(data))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("CI YAML: %v\n%s", err, out)
	}
}
