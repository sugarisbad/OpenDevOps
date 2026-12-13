package source

import (
	"encoding/json"
	"strconv"
	"strings"
)

// DeliveryDeploy renders the workload and its separately applied GitOps resources.
func DeliveryDeploy(s DeliverySpec) (map[string]string, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}

	docs := deliveryGitOps(s)
	app := platformApp(s.Platform())
	if s.Format == "helm" {
		docs["deploy/Chart.yaml"] = PlatformObject{
			"apiVersion": "v2", "name": s.Name, "type": "application", "version": "0.1.0",
		}
		docs["deploy/values.yaml"] = PlatformObject{"image": s.Image, "replicas": s.Replicas}
		docs["deploy/templates/service.yaml"] = app[0]
		docs["deploy/templates/deployment.yaml"] = app[1]
	} else {
		docs["deploy/service.json"] = app[0]
		docs["deploy/deployment.json"] = app[1]
		docs["deploy/kustomization.yaml"] = PlatformObject{
			"apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization",
			"resources": []string{"service.json", "deployment.json"},
		}
	}

	// JSON is valid YAML and keeps names and branch-like scalars unambiguous.
	files := make(map[string]string, len(docs))
	for path, doc := range docs {
		data, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return nil, err
		}
		files[path] = string(data) + "\n"
	}
	if s.Format == "helm" {
		// Match whole fields, since port and replica counts may be identical.
		const path = "deploy/templates/deployment.yaml"
		files[path] = strings.NewReplacer(
			`"image": `+strconv.Quote(s.Image), `"image": {{ .Values.image | toJson }}`,
			`"replicas": `+strconv.Itoa(s.Replicas), `"replicas": {{ .Values.replicas | toJson }}`,
		).Replace(files[path])
	}
	return files, nil
}

func deliveryGitOps(s DeliverySpec) map[string]PlatformObject {
	docs := make(map[string]PlatformObject)
	if s.GitOps == "argocd" {
		source := PlatformObject{"repoURL": s.Remote, "targetRevision": s.Base, "path": "deploy"}
		if s.Format == "helm" {
			source["helm"] = PlatformObject{"releaseName": s.Name}
		} else {
			source["kustomize"] = PlatformObject{}
		}
		// Omitting syncPolicy keeps sync manual.
		docs["gitops/application.json"] = PlatformObject{
			"apiVersion": "argoproj.io/v1alpha1", "kind": "Application",
			"metadata": PlatformObject{"name": s.Name, "namespace": "argocd"},
			"spec": PlatformObject{
				"project": "default", "source": source,
				"destination": PlatformObject{"server": "https://kubernetes.default.svc", "namespace": s.Namespace},
			},
		}
		return docs
	}

	meta := PlatformObject{"name": s.Name, "namespace": "flux-system"}
	docs["gitops/gitrepository.json"] = PlatformObject{
		"apiVersion": "source.toolkit.fluxcd.io/v1", "kind": "GitRepository", "metadata": meta,
		"spec": PlatformObject{
			"suspend": true, "interval": "5m", "url": s.Remote, "ref": PlatformObject{"branch": s.Base},
		},
	}
	ref := PlatformObject{"kind": "GitRepository", "name": s.Name}
	spec := PlatformObject{"suspend": true, "interval": "5m", "targetNamespace": s.Namespace}
	if s.Format == "helm" {
		spec["releaseName"] = s.Name
		spec["chart"] = PlatformObject{"spec": PlatformObject{
			"chart": "./deploy", "sourceRef": ref, "reconcileStrategy": "Revision",
		}}
		docs["gitops/helmrelease.json"] = PlatformObject{
			"apiVersion": "helm.toolkit.fluxcd.io/v2", "kind": "HelmRelease", "metadata": meta, "spec": spec,
		}
	} else {
		spec["path"], spec["sourceRef"], spec["prune"] = "./deploy", ref, false
		docs["gitops/kustomization.json"] = PlatformObject{
			"apiVersion": "kustomize.toolkit.fluxcd.io/v1", "kind": "Kustomization", "metadata": meta, "spec": spec,
		}
	}
	return docs
}
