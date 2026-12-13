package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

type RolloutState struct {
	UID, Version, Image, SpecHash string
	Generation                    int64
	Ready, Failed                 bool
}

type rolloutPlatform interface {
	Close() error
	Evidence() string
	Recheck(context.Context) error
	command(context.Context, []byte, ...string) ([]byte, error)
}

type RolloutClient struct {
	spec   RolloutSpec
	client rolloutPlatform
}

func OpenRollout(ctx context.Context, s RolloutSpec) (*RolloutClient, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	client, err := OpenPlatform(ctx, PlatformSpec{
		Kubeconfig: s.Kubeconfig, Context: s.Context, Namespace: s.Namespace,
		Name: s.Name, Image: s.To, Port: 8080, Replicas: 1,
	})
	if err != nil {
		return nil, err
	}
	return &RolloutClient{spec: s, client: client}, nil
}

func (c *RolloutClient) Close() error     { return c.client.Close() }
func (c *RolloutClient) Evidence() string { return c.client.Evidence() }

func (c *RolloutClient) Get(ctx context.Context) (RolloutState, error) {
	state, _, err := c.read(ctx)
	return state, err
}

func (c *RolloutClient) read(ctx context.Context) (RolloutState, int, error) {
	if err := c.client.Recheck(ctx); err != nil {
		return RolloutState{}, 0, err
	}
	raw, err := c.client.command(ctx, nil, "get", "deployments.apps", c.spec.Name, "-o", "json")
	if err != nil {
		return RolloutState{}, 0, errors.New("cannot read the selected deployment")
	}
	return c.inspect(raw)
}

func (c *RolloutClient) inspect(raw []byte) (RolloutState, int, error) {
	var obj struct {
		APIVersion, Kind string
		Metadata         struct {
			Name, Namespace, UID, ResourceVersion, DeletionTimestamp string
			Generation                                               int64
		}
		Spec struct {
			Replicas int32
			Paused   bool
		}
		Status struct {
			ObservedGeneration int64
			Conditions         []struct{ Type, Status, Reason string }
		}
	}
	if json.Unmarshal(raw, &obj) != nil {
		return RolloutState{}, 0, errPlatformDrift
	}
	m := obj.Metadata
	if obj.APIVersion != "apps/v1" || obj.Kind != "Deployment" || m.Name != c.spec.Name || m.Namespace != c.spec.Namespace ||
		!bootstrapResourceID.MatchString(m.UID) || !validScaleText(m.ResourceVersion) || m.Generation < 1 ||
		m.DeletionTimestamp != "" || obj.Spec.Paused || obj.Spec.Replicas < 1 {
		return RolloutState{}, 0, errPlatformDrift
	}

	// Preserve every admitted spec field, including integers too large for float64.
	var live struct{ Spec PlatformObject }
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&live) != nil {
		return RolloutState{}, 0, errPlatformDrift
	}
	template, _ := live.Spec["template"].(PlatformObject)
	pod, _ := template["spec"].(PlatformObject)
	containers, _ := pod["containers"].([]any)
	index := -1
	var image string
	for i, item := range containers {
		container, _ := item.(PlatformObject)
		if container["name"] != c.spec.Container {
			continue
		}
		if index != -1 {
			return RolloutState{}, 0, errPlatformDrift
		}
		index = i
		image, _ = container["image"].(string)
		delete(container, "image")
	}
	if index == -1 || !validScaleText(image) {
		return RolloutState{}, 0, errPlatformDrift
	}
	spec, err := json.Marshal(live.Spec)
	if err != nil {
		return RolloutState{}, 0, errPlatformDrift
	}
	ready, err := platformReady("Deployment", raw)
	state := RolloutState{UID: m.UID, Version: m.ResourceVersion, Generation: m.Generation,
		Image: image, SpecHash: platformHash(spec), Ready: ready}
	if err != nil {
		// Malformed status must not trigger recovery as a controller failure.
		if obj.Status.ObservedGeneration == m.Generation {
			for _, cond := range obj.Status.Conditions {
				if cond.Type == "Progressing" && cond.Status == "False" && cond.Reason == "ProgressDeadlineExceeded" ||
					cond.Type == "ReplicaFailure" && cond.Status == "True" {
					state.Failed = true
					return state, index, nil
				}
			}
		}
		return RolloutState{}, 0, errPlatformDrift
	}
	return state, index, nil
}

// Set uses the same server-side preconditions for rollout and recovery.
func (c *RolloutClient) Set(ctx context.Context, before RolloutState, to string) (RolloutState, error) {
	s := c.spec
	if !(before.Image == s.From && to == s.To || before.Image == s.To && to == s.From) {
		return RolloutState{}, errPlatformDrift
	}
	// Resolve the array index from the exact version the caller reviewed.
	live, index, err := c.read(ctx)
	if err != nil {
		return RolloutState{}, err
	}
	if live != before {
		return RolloutState{}, errPlatformDrift
	}
	path := "/spec/template/spec/containers/" + strconv.Itoa(index)
	patch, err := json.Marshal([]struct {
		Op    string `json:"op"`
		Path  string `json:"path"`
		Value string `json:"value"`
	}{
		{"test", "/metadata/uid", before.UID},
		{"test", "/metadata/resourceVersion", before.Version},
		{"test", path + "/name", s.Container},
		{"test", path + "/image", before.Image},
		{"replace", path + "/image", to},
	})
	if err != nil {
		return RolloutState{}, errPlatformDrift
	}
	if err := c.client.Recheck(ctx); err != nil {
		return RolloutState{}, err
	}
	raw, err := c.client.command(ctx, nil, "patch", "deployments.apps", s.Name, "--type=json", "-p", string(patch), "-o", "json")
	if err != nil {
		return RolloutState{}, errors.New("cannot confirm image update; inspect the deployment before another change")
	}
	after, _, err := c.inspect(raw)
	if err != nil || after.UID != before.UID || after.Version == before.Version || after.Generation != before.Generation+1 ||
		after.Image != to || after.SpecHash != before.SpecHash {
		return RolloutState{}, errors.New("unexpected image update result; inspect the deployment before another change")
	}
	return after, nil
}
