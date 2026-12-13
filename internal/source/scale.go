package source

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ScaleTarget identifies one Deployment without relying on kubectl defaults.
type ScaleTarget struct {
	Context   string `json:"context"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

// ScaleState records the desired replica count and its concurrency preconditions.
type ScaleState struct {
	UID             string `json:"uid"`
	ResourceVersion string `json:"resource_version"`
	Replicas        int    `json:"replicas"`
}

// Scaler accesses the deployments.apps scale subresource through kubectl.
type Scaler struct {
	plan *ScalePlan
}

func validScaleText(s string) bool {
	return s != "" && utf8.ValidString(s) && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

// ValidateScaleTarget checks an explicit target without accessing the cluster.
func ValidateScaleTarget(t ScaleTarget) error {
	if !validScaleText(t.Context) || strings.HasPrefix(t.Context, "-") {
		return errors.New("provide an explicit Kubernetes context without leading dashes or control characters")
	}
	if !ValidNamespace(t.Namespace) {
		return errors.New("provide a valid Kubernetes namespace")
	}
	if len(t.Name) > 253 {
		return errors.New("deployment name exceeds 253 characters")
	}
	for label := range strings.SplitSeq(t.Name, ".") {
		if !ValidNamespace(label) {
			return errors.New("deployment name must be a DNS subdomain")
		}
	}
	return nil
}

// Get reads spec.replicas, which can differ from the current status count.
func (s Scaler) Get(ctx context.Context, t ScaleTarget) (ScaleState, error) {
	if s.plan != nil && (t != s.plan.target || !s.plan.client.matches("kubectl")) {
		return ScaleState{}, ErrScaleDrift
	}
	return runScale(ctx, t, nil)
}

// Set sends a single conditional patch. A failed write may have reached the API;
// callers must check the live state before considering another change.
func (s Scaler) Set(ctx context.Context, t ScaleTarget, before ScaleState, replicas int) (ScaleState, error) {
	patch, err := scalePatch(before, replicas)
	if err != nil {
		return ScaleState{}, err
	}
	if p := s.plan; p != nil {
		if t != p.target || !p.client.matches("kubectl") {
			return ScaleState{}, ErrScaleDrift
		}
		switch {
		case before == p.before && replicas == p.to && p.executed:
			patch = p.patch
		case before == p.applied && replicas == p.before.Replicas:
			// Recovery uses a new patch bound to the confirmed response.
		default:
			return ScaleState{}, ErrScaleDrift
		}
	}
	after, err := runScale(ctx, t, patch)
	if err != nil {
		return ScaleState{}, err
	}
	if after.UID != before.UID || after.ResourceVersion == before.ResourceVersion || after.Replicas != replicas {
		return ScaleState{}, errors.New("unexpected scale result; verify the live deployment before another change")
	}
	if p := s.plan; p != nil && before == p.before {
		p.applied = after
	}
	return after, nil
}

func scalePatch(before ScaleState, replicas int) ([]byte, error) {
	if !validScaleText(before.UID) || !validScaleText(before.ResourceVersion) {
		return nil, errors.New("read the deployment scale first to obtain its UID and resource version")
	}
	if before.Replicas < 1 || before.Replicas > 100 || replicas < 1 || replicas > 100 {
		return nil, errors.New("current and requested replica counts must both be between 1 and 100")
	}
	if before.Replicas == replicas {
		return nil, errors.New("choose a replica count different from the current count")
	}

	return json.Marshal([]struct {
		Op    string `json:"op"`
		Path  string `json:"path"`
		Value any    `json:"value"`
	}{
		{"test", "/metadata/uid", before.UID},
		{"test", "/metadata/resourceVersion", before.ResourceVersion},
		{"test", "/spec/replicas", before.Replicas},
		{"replace", "/spec/replicas", replicas},
	})
}

func runScale(ctx context.Context, t ScaleTarget, patch []byte) (ScaleState, error) {
	if err := ValidateScaleTarget(t); err != nil {
		return ScaleState{}, err
	}
	args := []string{"get", "deployments.apps", t.Name, "--subresource=scale"}
	if patch != nil {
		args = []string{"patch", "deployments.apps", t.Name, "--subresource=scale", "--type=json", "-p", string(patch)}
	}
	args = append(args, "-o", "json", "--context="+t.Context, "--namespace="+t.Namespace)
	raw, err := run(ctx, "kubectl", args...)
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return ScaleState{}, context.Canceled
		case errors.Is(err, context.DeadlineExceeded):
			return ScaleState{}, context.DeadlineExceeded
		case patch != nil:
			return ScaleState{}, errors.New("cannot confirm scale update; check the live deployment and patch permissions")
		default:
			return ScaleState{}, errors.New("cannot read deployment scale; check kubectl, the target and read permissions")
		}
	}

	return parseScale(raw, t)
}

// SnapshotScale validates the same object identity as a live read. The
// incident CLI permits this source only for read-only investigations.
func SnapshotScale(dir string, t ScaleTarget) (ScaleState, error) {
	raw, err := ReadSnapshot(dir, "scale.json")
	if err != nil {
		return ScaleState{}, errors.New("cannot read scale.json")
	}
	return parseScale(raw, t)
}

func parseScale(raw string, t ScaleTarget) (ScaleState, error) {
	var scale struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
		Metadata   struct {
			Name            string `json:"name"`
			Namespace       string `json:"namespace"`
			UID             string `json:"uid"`
			ResourceVersion string `json:"resourceVersion"`
		} `json:"metadata"`
		Spec struct {
			Replicas *int32 `json:"replicas"`
		} `json:"spec"`
	}
	if json.Unmarshal([]byte(raw), &scale) != nil ||
		scale.APIVersion != "autoscaling/v1" || scale.Kind != "Scale" ||
		scale.Metadata.Name != t.Name || scale.Metadata.Namespace != t.Namespace ||
		!validScaleText(scale.Metadata.UID) || !validScaleText(scale.Metadata.ResourceVersion) ||
		scale.Spec.Replicas == nil || *scale.Spec.Replicas < 0 {
		return ScaleState{}, errors.New("invalid scale response; verify the live deployment and kubectl subresource support")
	}
	return ScaleState{
		UID:             scale.Metadata.UID,
		ResourceVersion: scale.Metadata.ResourceVersion,
		Replicas:        int(*scale.Spec.Replicas),
	}, nil
}
