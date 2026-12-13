package source

import (
	"errors"
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
)

// PlatformSpec is entered locally. Secret fields are names of existing
// Kubernetes Secrets, never their values. Blank optional fields disable features.
type PlatformSpec struct {
	Kubeconfig    string `json:"-"`
	Context       string `json:"context"`
	Namespace     string `json:"namespace"`
	Name          string `json:"name"`
	Image         string `json:"image"`
	Port          int    `json:"port"`
	Replicas      int    `json:"replicas"`
	MaxReplicas   int    `json:"max_replicas,omitempty"`
	Host          string `json:"host,omitempty"`
	IngressClass  string `json:"ingress_class,omitempty"`
	TLSSecret     string `json:"tls_secret,omitempty"`
	ExternalDNS   bool   `json:"external_dns,omitempty"`
	PullSecret    string `json:"pull_secret,omitempty"`
	ObjectSecret  string `json:"object_secret,omitempty"`
	Database      string `json:"database,omitempty"`
	DBSecret      string `json:"db_secret,omitempty"`
	StorageGiB    int    `json:"storage_gib,omitempty"`
	StorageClass  string `json:"storage_class,omitempty"`
	SnapshotClass string `json:"snapshot_class,omitempty"`
	RestoreFrom   string `json:"restore_from,omitempty"`
}

// PlatformObject is an internally generated, namespaced Kubernetes manifest.
type PlatformObject = map[string]any

func platformObject(s PlatformSpec, api, kind, name string, spec PlatformObject) PlatformObject {
	return PlatformObject{"apiVersion": api, "kind": kind,
		"metadata": PlatformObject{"name": name, "namespace": s.Namespace,
			"labels": map[string]string{"app.kubernetes.io/managed-by": "opendevops", "app.kubernetes.io/part-of": s.Name}},
		"spec": spec}
}

var imagePath = regexp.MustCompile(`^([a-z0-9]+([._-][a-z0-9]+)*/)*[a-z0-9]+([._-][a-z0-9]+)*@sha256:[0-9a-f]{64}$`)

func platformDNS(name string) bool {
	if len(name) > 253 || inventoryCredential.MatchString(name) {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if !ValidNamespace(label) {
			return false
		}
	}
	return true
}

func (s PlatformSpec) Validate() error {
	if err := s.validateContext(); err != nil {
		return err
	}
	return s.validateResources()
}

func (s PlatformSpec) validateContext() error {
	if !filepath.IsAbs(s.Kubeconfig) || filepath.Clean(s.Kubeconfig) != s.Kubeconfig ||
		strings.HasPrefix(filepath.ToSlash(s.Kubeconfig), "//") || !validScaleText(s.Kubeconfig) ||
		!validScaleText(s.Context) || strings.HasPrefix(s.Context, "-") || len(s.Context) > 253 || inventoryCredential.MatchString(s.Context) {
		return errors.New("provide an absolute local kubeconfig path and an explicit context")
	}
	return nil
}

func (s PlatformSpec) validateName() error {
	if !ValidNamespace(s.Namespace) || strings.HasPrefix(s.Namespace, "kube-") || inventoryCredential.MatchString(s.Namespace) ||
		!clusterName.MatchString(s.Name) || inventoryCredential.MatchString(s.Name) || s.Name == "kubernetes" {
		return errors.New("provide an application namespace and a 1-24 character lowercase DNS name starting with a letter")
	}
	return nil
}

func (s PlatformSpec) validateResources() error {
	if err := s.validateName(); err != nil {
		return err
	}
	registry, path, ok := strings.Cut(s.Image, "/")
	if !ok || !strings.Contains(registry, ".") || !platformDNS(registry) || len(s.Image) > 326 ||
		!imagePath.MatchString(path) || inventoryCredential.MatchString(path) {
		return errors.New("use a fully qualified registry and image pinned by SHA-256, without a tag or credentials")
	}
	if s.Port < 1 || s.Port > 65535 || s.Replicas < 1 || s.Replicas > 100 ||
		s.MaxReplicas != 0 && (s.MaxReplicas <= s.Replicas || s.MaxReplicas > 100) {
		return errors.New("expected port 1-65535 and 1-100 replicas; optional maximum must be higher and at most 100")
	}
	for _, ref := range []string{s.IngressClass, s.TLSSecret, s.PullSecret, s.ObjectSecret, s.DBSecret, s.StorageClass, s.SnapshotClass, s.RestoreFrom} {
		if ref != "" && !platformDNS(ref) {
			return errors.New("use a Kubernetes DNS name for each Secret, class and snapshot reference")
		}
	}
	_, ipErr := netip.ParseAddr(s.Host)
	if (s.Host == "") != (s.IngressClass == "") || s.Host == "" && (s.TLSSecret != "" || s.ExternalDNS) ||
		s.Host != "" && (!platformDNS(s.Host) || !strings.Contains(s.Host, ".") || ipErr == nil) {
		return errors.New("ingress requires a DNS hostname and class; TLS and external DNS require ingress")
	}
	switch s.Database {
	case "":
		if s.DBSecret != "" || s.StorageGiB != 0 || s.StorageClass != "" || s.SnapshotClass != "" || s.RestoreFrom != "" {
			return errors.New("storage, backups and database Secret require a database")
		}
	case "postgres", "mysql", "redis":
		if s.DBSecret == "" || s.StorageGiB < 1 || s.StorageGiB > 1024 || s.RestoreFrom == s.Name+"-backup" && s.SnapshotClass != "" {
			return errors.New("provide a database Secret and 1-1024 GiB; restore into a new name")
		}
	default:
		return errors.New("choose postgres, mysql or redis")
	}
	return nil
}

// Objects builds the exact desired resources without consulting local files,
// the cluster, a registry or a model. The snapshot follows database readiness.
func (s PlatformSpec) Objects() ([]PlatformObject, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	objects := append(platformData(s), platformApp(s)...)
	return append(objects, platformBackup(s)...), nil
}
