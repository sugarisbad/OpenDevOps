package source

import (
	"context"
	"errors"
	"strings"
	"unicode"
)

var gitOpsResources = map[string]string{
	"argocd":      "applications.argoproj.io",
	"flux":        "kustomizations.kustomize.toolkit.fluxcd.io",
	"helmrelease": "helmreleases.helm.toolkit.fluxcd.io",
}

// ValidateGitOps checks a namespaced GitOps target without accessing the cluster.
func ValidateGitOps(kind, namespace, name string) error {
	if _, ok := gitOpsResources[kind]; !ok {
		return errors.New("unsupported GitOps kind: choose argocd, flux or helmrelease")
	}
	if !ValidNamespace(namespace) {
		return errors.New("invalid Kubernetes namespace")
	}
	if len(name) > 253 {
		return errors.New("GitOps resource name exceeds 253 characters")
	}
	for label := range strings.SplitSeq(name, ".") {
		if !ValidNamespace(label) {
			return errors.New("GitOps resource name must be a DNS subdomain")
		}
	}
	return nil
}

// GitOps fetches one named resource from an explicit Kubernetes context.
func GitOps(ctx context.Context, kind, kubeContext, namespace, name string) (string, error) {
	if err := ValidateGitOps(kind, namespace, name); err != nil {
		return "", err
	}
	if strings.TrimSpace(kubeContext) == "" || strings.IndexFunc(kubeContext, unicode.IsControl) >= 0 {
		return "", errors.New("GitOps checks require a Kubernetes context without control characters")
	}
	return run(ctx, "kubectl", "get", gitOpsResources[kind], name, "--context="+kubeContext, "--namespace="+namespace, "-o", "json")
}
