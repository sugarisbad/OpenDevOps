package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// PlatformClient never accepts manifests or kubectl arguments from callers.
// Each operation selects a member of the same validated, ordered blueprint.
type PlatformClient struct {
	spec                   PlatformSpec
	objects                []PlatformObject
	client                 scaleTool
	dir, configHash, scope string
}

type PlatformRecord struct {
	UID      string `json:"uid"`
	SpecHash string `json:"spec_hash"`
}

const platformMarker = "opendevops.io/creation"

var errPlatformDrift = errors.New("platform scope, ownership or resource changed; inspect the namespace before resuming")

func platformHash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Pin an isolated view of the explicitly selected context. The source file
// may refer to other credential files; flatten those before asking for approval.
func OpenPlatform(ctx context.Context, s PlatformSpec) (*PlatformClient, error) {
	objects, err := s.Objects()
	if err != nil {
		return nil, err
	}
	return openPlatformClient(ctx, s, objects)
}

func openPlatformClient(ctx context.Context, s PlatformSpec, objects []PlatformObject) (*PlatformClient, error) {
	if err := s.validateContext(); err != nil {
		return nil, err
	}
	client, err := identifyTool("kubectl")
	if err != nil {
		return nil, errors.New("cannot identify kubectl")
	}
	raw, err := bootstrapRun(ctx, 20*time.Second, "kubectl", nil, "--kubeconfig", s.Kubeconfig, "--context", s.Context, "config", "view", "--minify", "--flatten", "--raw", "-o", "yaml")
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "opendevops-platform-*")
	if err != nil {
		return nil, errors.New("cannot stage private kubeconfig")
	}
	c := &PlatformClient{spec: s, objects: objects, client: client, dir: dir, configHash: platformHash(raw)}
	if os.WriteFile(c.path(), raw, 0600) != nil {
		c.Close()
		return nil, errors.New("cannot stage private kubeconfig")
	}
	if err := c.checkContext(ctx); err != nil {
		c.Close()
		return nil, err
	}
	c.scope, err = c.readScope(ctx)
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *PlatformClient) checkContext(ctx context.Context) error {
	raw, err := bootstrapRun(ctx, 20*time.Second, "kubectl", nil, "--kubeconfig", c.path(), "config", "view", "-o", "json")
	if err != nil {
		return err
	}
	var view struct {
		Current  string `json:"current-context"`
		Clusters []struct {
			Cluster struct {
				Server   string
				Insecure bool `json:"insecure-skip-tls-verify"`
			}
		}
	}
	if json.Unmarshal(raw, &view) != nil || view.Current != c.spec.Context || len(view.Clusters) != 1 || view.Clusters[0].Cluster.Insecure {
		return errors.New("expected a single TLS-verified Kubernetes context")
	}
	server, err := url.Parse(view.Clusters[0].Cluster.Server)
	if err != nil || server.Scheme != "https" || server.Hostname() == "" || server.User != nil || server.RawQuery != "" || server.Fragment != "" {
		return errors.New("expected an HTTPS Kubernetes endpoint")
	}
	return nil
}

func (c *PlatformClient) path() string  { return filepath.Join(c.dir, "config") }
func (c *PlatformClient) Close() error  { return os.RemoveAll(c.dir) }
func (c *PlatformClient) Scope() string { return c.scope }
func (c *PlatformClient) Evidence() string {
	return platformHash([]byte(c.scope + c.configHash + c.client.SHA256))
}

func (c *PlatformClient) command(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	config, err := stackConfig(c.path())
	if err != nil || platformHash([]byte(config)) != c.configHash {
		return nil, errPlatformDrift
	}
	base := []string{"--kubeconfig", c.path(), "--context", c.spec.Context, "--namespace", c.spec.Namespace, "--request-timeout=20s"}
	return bootstrapRun(ctx, 30*time.Second, "kubectl", input, append(base, args...)...)
}

type platformIdentity struct {
	Kind     string
	Metadata struct {
		Name, Namespace, UID, DeletionTimestamp string
	}
}

func (c *PlatformClient) readScope(ctx context.Context) (string, error) {
	if !c.client.matches("kubectl") {
		return "", errPlatformDrift
	}
	raw, err := c.command(ctx, nil, "get", "namespace", c.spec.Namespace, "-o", "json")
	if err != nil {
		return "", errors.New("cannot read the selected namespace")
	}
	var ns platformIdentity
	if json.Unmarshal(raw, &ns) != nil || ns.Kind != "Namespace" || ns.Metadata.Name != c.spec.Namespace || !bootstrapResourceID.MatchString(ns.Metadata.UID) || ns.Metadata.DeletionTimestamp != "" {
		return "", errPlatformDrift
	}
	scope := ns.Metadata.UID
	if c.spec.RestoreFrom != "" {
		raw, err = c.command(ctx, nil, "get", "volumesnapshots.snapshot.storage.k8s.io", c.spec.RestoreFrom, "-o", "json")
		var snapshot platformIdentity
		ready, checkErr := platformReady("VolumeSnapshot", raw)
		if err != nil || checkErr != nil || !ready || json.Unmarshal(raw, &snapshot) != nil || snapshot.Kind != "VolumeSnapshot" ||
			snapshot.Metadata.Name != c.spec.RestoreFrom || snapshot.Metadata.Namespace != c.spec.Namespace ||
			!bootstrapResourceID.MatchString(snapshot.Metadata.UID) || snapshot.Metadata.DeletionTimestamp != "" {
			return "", errors.New("cannot verify a ready restore snapshot in this namespace")
		}
		scope += ":" + snapshot.Metadata.UID
	}
	return scope, nil
}

func (c *PlatformClient) Recheck(ctx context.Context) error {
	if scope, err := c.readScope(ctx); err != nil || scope != c.scope {
		return errPlatformDrift
	}
	return nil
}

// Fully qualified resources avoid ambiguity with similarly named extensions.
var platformResources = map[string]string{
	"ConfigMap":             "configmaps",
	"PersistentVolumeClaim": "persistentvolumeclaims", "Service": "services",
	"Deployment": "deployments.apps", "StatefulSet": "statefulsets.apps",
	"Ingress": "ingresses.networking.k8s.io", "HorizontalPodAutoscaler": "horizontalpodautoscalers.autoscaling",
	"VolumeSnapshot": "volumesnapshots.snapshot.storage.k8s.io",
}

func (c *PlatformClient) manifest(index int, owner string) ([]byte, error) {
	if index < 0 || index >= len(c.objects) || !ycOwnerSuffix.MatchString(owner) {
		return nil, errPlatformDrift
	}
	// Copy through JSON to detach nested metadata and normalize typed maps.
	b, _ := json.Marshal(c.objects[index])
	var obj PlatformObject
	if json.Unmarshal(b, &obj) != nil {
		return nil, errPlatformDrift
	}
	meta := obj["metadata"].(PlatformObject)
	annotations, _ := meta["annotations"].(PlatformObject)
	if annotations == nil {
		annotations = PlatformObject{}
		meta["annotations"] = annotations
	}
	annotations[platformMarker] = platformHash(append([]byte(owner), b...))
	return json.Marshal(obj)
}

func (c *PlatformClient) Create(ctx context.Context, index int, owner string) (PlatformRecord, error) {
	body, err := c.manifest(index, owner)
	if err != nil {
		return PlatformRecord{}, err
	}
	if err := c.Recheck(ctx); err != nil {
		return PlatformRecord{}, err
	}
	// POST to a fixed name is an atomic absent-only precondition. Do not
	// substitute apply, patch, replace or a client-side get-then-upsert.
	raw, err := c.command(ctx, body, "create", "-f", "-", "-o", "json")
	if err != nil {
		return PlatformRecord{}, errors.New("create outcome uncertain; inspect the namespace and resume with the same inputs")
	}
	return c.inspect(body, raw)
}

func (c *PlatformClient) read(ctx context.Context, index int, owner string) (PlatformRecord, []byte, error) {
	body, err := c.manifest(index, owner)
	if err != nil {
		return PlatformRecord{}, nil, err
	}
	obj := c.objects[index]
	resource := platformResources[obj["kind"].(string)]
	name := obj["metadata"].(PlatformObject)["name"].(string)
	raw, err := c.command(ctx, nil, "get", resource, name, "--ignore-not-found", "-o", "json")
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return PlatformRecord{}, nil, err
	}
	r, err := c.inspect(body, raw)
	return r, raw, err
}

func (c *PlatformClient) Read(ctx context.Context, index int, owner string) (PlatformRecord, error) {
	r, _, err := c.read(ctx, index, owner)
	return r, err
}

func (c *PlatformClient) inspect(body, raw []byte) (PlatformRecord, error) {
	var id platformIdentity
	var want, got PlatformObject
	if json.Unmarshal(raw, &id) != nil || !bootstrapResourceID.MatchString(id.Metadata.UID) || id.Metadata.DeletionTimestamp != "" ||
		json.Unmarshal(body, &want) != nil || json.Unmarshal(raw, &got) != nil {
		return PlatformRecord{}, errPlatformDrift
	}
	if id.Kind == "ConfigMap" {
		// The complete immutable payload is part of the approval. Unlike
		// spec fields, data keys cannot be added by server defaulting.
		data, ok := got["data"].(PlatformObject)
		expected, _ := want["data"].(PlatformObject)
		if !ok || len(data) == 0 || len(data) != len(expected) || got["immutable"] != true || got["binaryData"] != nil || !platformContains(got, want) {
			return PlatformRecord{}, errPlatformDrift
		}
		b, _ := json.Marshal(data)
		return PlatformRecord{UID: id.Metadata.UID, SpecHash: platformHash(b)}, nil
	}
	spec, ok := got["spec"].(PlatformObject)
	if !ok {
		return PlatformRecord{}, errPlatformDrift
	}
	if id.Kind == "Deployment" && c.spec.MaxReplicas > 0 {
		// Once the HPA is active it owns the replica field.
		count, ok := spec["replicas"].(float64)
		if !ok || count < float64(c.spec.Replicas) || count > float64(c.spec.MaxReplicas) {
			return PlatformRecord{}, errPlatformDrift
		}
		delete(want["spec"].(PlatformObject), "replicas")
		delete(spec, "replicas")
	}
	if !platformContains(got, want) {
		return PlatformRecord{}, errPlatformDrift
	}
	if id.Kind == "PersistentVolumeClaim" {
		// Assigned by the volume binder, possibly after first scheduling.
		delete(spec, "volumeName")
	}
	b, _ := json.Marshal(spec)
	return PlatformRecord{UID: id.Metadata.UID, SpecHash: platformHash(b)}, nil
}

// API defaults may add fields but cannot replace requested values or change
// list membership. A separate digest pins the admitted spec for future reads.
func platformContains(got, want any) bool {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range w {
			if !platformContains(g[k], v) {
				return false
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i, v := range w {
			if !platformContains(g[i], v) {
				return false
			}
		}
	default:
		return got == want
	}
	return true
}

func (c *PlatformClient) Wait(ctx context.Context, index int, owner string, want PlatformRecord) error {
	for {
		got, raw, err := c.read(ctx, index, owner)
		if err != nil {
			return err
		}
		if got != want || got.UID == "" {
			return errPlatformDrift
		}
		kind := c.objects[index]["kind"].(string)
		if kind == "ConfigMap" {
			// No asynchronous controller. read already verified the full payload.
			return nil
		}
		ready, err := platformReady(kind, raw)
		if err != nil {
			return err
		}
		if ready && kind == "Service" {
			name := c.objects[index]["metadata"].(PlatformObject)["name"].(string)
			ready, err = c.endpoints(ctx, name, got.UID)
			if err != nil {
				return err
			}
		}
		if ready {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(4 * time.Second):
		}
	}
}

func (c *PlatformClient) endpoints(ctx context.Context, name, uid string) (bool, error) {
	raw, err := c.command(ctx, nil, "get", "endpointslices.discovery.k8s.io", "--selector=kubernetes.io/service-name="+name, "-o", "json")
	if err != nil {
		return false, err
	}
	var list struct {
		Items []struct {
			Metadata  struct{ OwnerReferences []struct{ Kind, UID string } }
			Endpoints []struct {
				Addresses  []string
				Conditions struct{ Ready, Terminating bool }
			}
		}
	}
	if json.Unmarshal(raw, &list) != nil {
		return false, errPlatformDrift
	}
	for _, item := range list.Items {
		for _, ref := range item.Metadata.OwnerReferences {
			if ref.Kind != "Service" || ref.UID != uid {
				continue
			}
			for _, ep := range item.Endpoints {
				if len(ep.Addresses) > 0 && ep.Conditions.Ready && !ep.Conditions.Terminating {
					return true, nil
				}
			}
		}
	}
	return false, nil
}
