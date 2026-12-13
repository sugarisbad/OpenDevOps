package source

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

// DeliverySpec is approved locally. Remote is a public HTTPS Git URL.
// The output directory is a new, standalone review bundle, not a checkout.
type DeliverySpec struct {
	Repo      string `json:"-"`
	Output    string `json:"-"`
	Base      string `json:"base"`
	Remote    string `json:"remote"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Image     string `json:"image"`
	Port      int    `json:"port"`
	Replicas  int    `json:"replicas"`
	CI        string `json:"ci"`
	Format    string `json:"format"`
	GitOps    string `json:"gitops"`
}

type DeliveryProject struct {
	Commit  string `json:"commit"`
	Runtime string `json:"runtime"`
	Entry   string `json:"entry"`
}

type RolloutSpec struct {
	Kubeconfig string `json:"-"`
	Context    string `json:"context"`
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	Container  string `json:"container"`
	From       string `json:"from"`
	To         string `json:"to"`
}

func (s DeliverySpec) Platform() PlatformSpec {
	return PlatformSpec{Name: s.Name, Namespace: s.Namespace, Image: s.Image, Port: s.Port, Replicas: s.Replicas}
}

var deliveryRemote = regexp.MustCompile(`^https://(github\.com|gitlab\.com)/[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}/[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}\.git$`)
var deliveryBranch = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)

func (s DeliverySpec) Validate() error {
	if err := s.Platform().validateResources(); err != nil {
		return err
	}
	if !validScaleText(s.Repo) || !validScaleText(s.Output) || !filepath.IsAbs(s.Output) || filepath.Clean(s.Output) != s.Output ||
		filepath.Dir(s.Output) == s.Output || strings.HasPrefix(filepath.ToSlash(s.Output), "//") || strings.HasPrefix(filepath.ToSlash(s.Repo), "//") {
		return errors.New("provide a local Git repository and a new absolute output directory")
	}
	if !deliveryBranch.MatchString(s.Base) || ValidateFixBase(s.Base) != nil || inventoryCredential.MatchString(s.Base) ||
		!deliveryRemote.MatchString(s.Remote) || strings.Contains(s.Remote, "..") || inventoryCredential.MatchString(s.Remote) {
		return errors.New("provide a local branch and a public HTTPS GitHub or GitLab repository URL ending in .git")
	}
	if s.CI != "github" && s.CI != "gitlab" || s.Format != "manifests" && s.Format != "helm" || s.GitOps != "argocd" && s.GitOps != "flux" {
		return errors.New("select github or gitlab, manifests or helm, and argocd or flux")
	}
	return nil
}

func (s RolloutSpec) Validate() error {
	if !ValidNamespace(s.Container) || inventoryCredential.MatchString(s.Container) || s.From == s.To {
		return errors.New("provide a container and two distinct digest-pinned images")
	}
	for _, image := range []string{s.From, s.To} {
		target := PlatformSpec{Kubeconfig: s.Kubeconfig, Context: s.Context, Namespace: s.Namespace, Name: s.Name, Image: image, Port: 8080, Replicas: 1}
		if err := target.Validate(); err != nil {
			return err
		}
	}
	return nil
}
