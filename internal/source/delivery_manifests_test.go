package source

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"text/template"
)

func deliveryDeploySpec(t *testing.T) DeliverySpec {
	t.Helper()
	return DeliverySpec{
		Repo: t.TempDir(), Output: filepath.Join(t.TempDir(), "bundle"),
		Base: "release/v2", Remote: "https://github.com/acme/orders.git",
		Name: "orders", Namespace: "shop", Port: 80, Replicas: 8,
		Image: "ghcr.io/acme/orders@sha256:" + strings.Repeat("a", 64),
		CI:    "github", Format: "manifests", GitOps: "argocd",
	}
}

func deployDocument(t *testing.T, data string) PlatformObject {
	t.Helper()
	var doc PlatformObject
	if err := json.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestDeliveryDeployWorkloads(t *testing.T) {
	s := deliveryDeploySpec(t)
	plain, err := DeliveryDeploy(s)
	if err != nil {
		t.Fatal(err)
	}
	k := deployDocument(t, plain["deploy/kustomization.yaml"])
	if k["apiVersion"] != "kustomize.config.k8s.io/v1beta1" || k["kind"] != "Kustomization" ||
		!reflect.DeepEqual(k["resources"], []any{"service.json", "deployment.json"}) {
		t.Fatalf("invalid Kustomize entry point: %v", k)
	}

	s.Format = "helm"
	chart, err := DeliveryDeploy(s)
	if err != nil {
		t.Fatal(err)
	}
	meta := deployDocument(t, chart["deploy/Chart.yaml"])
	values := deployDocument(t, chart["deploy/values.yaml"])
	if meta["apiVersion"] != "v2" || meta["name"] != s.Name || meta["version"] == nil ||
		values["image"] != s.Image || values["replicas"] != float64(s.Replicas) {
		t.Fatalf("wrong chart or values: %v %v", meta, values)
	}

	// Execute the chart's Go templates without a Helm binary or a cluster.
	funcs := template.FuncMap{"toJson": func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	}}
	override := s.Platform()
	override.Image = "ghcr.io/acme/orders@sha256:" + strings.Repeat("b", 64)
	override.Replicas = 12
	for i, obj := range platformApp(s.Platform()) {
		name := strings.ToLower(obj["kind"].(string))
		want, err := json.Marshal(obj)
		if err != nil {
			t.Fatal(err)
		}
		manifest := deployDocument(t, plain["deploy/"+name+".json"])
		if !reflect.DeepEqual(manifest, deployDocument(t, string(want))) {
			t.Fatalf("%s differs from the platform workload", name)
		}
		tmpl, err := template.New(name).Funcs(funcs).Parse(chart["deploy/templates/"+name+".yaml"])
		if err != nil {
			t.Fatal(err)
		}
		render := func(v PlatformObject) PlatformObject {
			t.Helper()
			var out strings.Builder
			if err := tmpl.Execute(&out, PlatformObject{"Values": v}); err != nil {
				t.Fatal(err)
			}
			return deployDocument(t, out.String())
		}
		if !reflect.DeepEqual(render(values), manifest) {
			t.Fatalf("default chart %s differs from raw manifest", name)
		}
		changed := render(PlatformObject{"image": override.Image, "replicas": override.Replicas})
		want, err = json.Marshal(platformApp(override)[i])
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(changed, deployDocument(t, string(want))) {
			t.Fatalf("chart overrides produced incorrect %s", name)
		}
	}
}

func TestDeliveryDeployGitOps(t *testing.T) {
	for _, format := range []string{"manifests", "helm"} {
		for _, controller := range []string{"argocd", "flux"} {
			t.Run(format+"/"+controller, func(t *testing.T) {
				s := deliveryDeploySpec(t)
				s.Format, s.GitOps = format, controller
				count := 4
				if format == "helm" {
					count++
				}
				if controller == "flux" {
					count++
					s.CI, s.Remote = "gitlab", "https://gitlab.com/acme/orders.git"
				}
				files, err := DeliveryDeploy(s)
				if err != nil {
					t.Fatal(err)
				}
				if again, err := DeliveryDeploy(s); err != nil || !maps.Equal(files, again) || len(files) != count {
					t.Fatalf("expected %d deterministic files, got %d: %v", count, len(files), err)
				}
				resource := func(kind, api, namespace string) PlatformObject {
					t.Helper()
					doc := deployDocument(t, files["gitops/"+strings.ToLower(kind)+".json"])
					meta := doc["metadata"].(PlatformObject)
					if doc["kind"] != kind || doc["apiVersion"] != api || meta["name"] != s.Name || meta["namespace"] != namespace {
						t.Fatalf("wrong %s identity: %v", kind, doc)
					}
					return doc["spec"].(PlatformObject)
				}
				if controller == "argocd" {
					app := resource("Application", "argoproj.io/v1alpha1", "argocd")
					src, dst := app["source"].(PlatformObject), app["destination"].(PlatformObject)
					if app["syncPolicy"] != nil || app["project"] != "default" || dst["namespace"] != s.Namespace ||
						dst["server"] != "https://kubernetes.default.svc" || src["repoURL"] != s.Remote ||
						src["targetRevision"] != s.Base || src["path"] != "deploy" ||
						(src["helm"] != nil) != (format == "helm") || (src["kustomize"] != nil) != (format == "manifests") {
						t.Fatalf("expected manual sync of the selected source: %v", app)
					}
					return
				}
				repo := resource("GitRepository", "source.toolkit.fluxcd.io/v1", "flux-system")
				if repo["suspend"] != true || repo["url"] != s.Remote || repo["ref"].(PlatformObject)["branch"] != s.Base {
					t.Fatalf("wrong or active Flux source: %v", repo)
				}
				var sync, ref PlatformObject
				if format == "helm" {
					sync = resource("HelmRelease", "helm.toolkit.fluxcd.io/v2", "flux-system")
					chart := sync["chart"].(PlatformObject)["spec"].(PlatformObject)
					if chart["chart"] != "./deploy" || chart["reconcileStrategy"] != "Revision" {
						t.Fatalf("wrong Git chart: %v", chart)
					}
					ref = chart["sourceRef"].(PlatformObject)
				} else {
					sync = resource("Kustomization", "kustomize.toolkit.fluxcd.io/v1", "flux-system")
					if sync["path"] != "./deploy" || sync["prune"] != false {
						t.Fatalf("wrong Kustomization: %v", sync)
					}
					ref = sync["sourceRef"].(PlatformObject)
				}
				if sync["suspend"] != true || sync["targetNamespace"] != s.Namespace ||
					ref["kind"] != "GitRepository" || ref["name"] != s.Name {
					t.Fatalf("wrong or active Flux reconciler: %v", sync)
				}
			})
		}
	}
}

func TestDeliveryDeployRejectsInvalidSpec(t *testing.T) {
	s := deliveryDeploySpec(t)
	s.Remote = "https://user:password@github.com/acme/orders.git"
	if files, err := DeliveryDeploy(s); err == nil || files != nil {
		t.Fatal("invalid source should produce no files")
	}
}
