package source

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"time"
)

var (
	errYCChanged = errors.New("Yandex Cloud resource or ownership changed; refusing to proceed")
	errYCAbsent  = errors.New("recorded Yandex Cloud resource is absent")
)

func (d *YCDriver) validStep(step ClusterStep, owner string) bool {
	return ycOwnerSuffix.MatchString(owner) && slices.Contains(d.spec.Steps(), step)
}

// Create uses only the result of the submitted operation, never a name lookup.
// The caller checkpoints the ID before its separate live Check.
func (d *YCDriver) Create(ctx context.Context, step ClusterStep, have ClusterResources, owner, uuid string) (ClusterResource, error) {
	var r ClusterResource
	if d.deleteOnly || !ycUUID.MatchString(uuid) {
		return r, errors.New("invalid Yandex Cloud create step")
	}
	for _, prior := range have {
		if !ycResourceID.MatchString(prior.ID) {
			return r, errors.New("invalid recorded Yandex Cloud resource ID")
		}
	}
	endpoint, body, err := ycCreate(d.spec, step, have, d.imageID, d.publicKey, owner)
	if err != nil {
		return r, err
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	account, role := ycRole(step.Kind)
	if role != "" {
		r.ID = have[account].ID
		if err := d.checkAccount(ctx, account, r.ID, owner); err != nil {
			return ClusterResource{}, err
		}
	}
	op, err := d.submit(ctx, http.MethodPost, endpoint, uuid, body, true)
	if err != nil {
		return ClusterResource{}, err
	}
	if role != "" {
		// A no-op ADD must not turn an existing grant into one we own.
		want := ycDelta{Action: "ADD", AccessBinding: ycGrant(role, r.ID)}
		if !slices.Equal(op.Response.EffectiveDeltas, []ycDelta{want}) {
			return ClusterResource{}, errors.New("Yandex Cloud did not confirm the requested new folder grant")
		}
		return r, nil
	}
	r.ID = op.Response.ID
	if !ycResourceID.MatchString(r.ID) {
		return ClusterResource{}, errors.New("Yandex Cloud did not return a valid resource ID")
	}
	if step.Kind == "server" || step.Kind == "agent" {
		return d.inspect(ctx, step, r.ID, owner)
	}
	return r, nil
}

type ycObject struct {
	ID, Name, FolderID, ZoneID, ClusterID string
	Labels                                map[string]string
	NetworkInterfaces                     []struct {
		PrimaryV4Address struct {
			Address     string
			OneToOneNat struct{ Address string }
		}
	}
	SecondaryDisks []struct{}
}

// inspect returns a direct 404 only for the target ID, never its parent.
func (d *YCDriver) inspect(ctx context.Context, step ClusterStep, id, owner string) (ClusterResource, error) {
	var r ClusterResource
	collection := ycCollection(step.Kind)
	if collection == "" || !ycResourceID.MatchString(id) {
		return r, errYCChanged
	}
	var obj ycObject
	if err := d.get(ctx, collection+"/"+id, &obj); err != nil {
		return r, err
	}
	if obj.ID != id || obj.Name != d.spec.Name+"-"+step.Key+"-"+owner ||
		obj.Labels["opendevops"] != owner || step.Zone != "" && obj.ZoneID != step.Zone {
		return r, errYCChanged
	}
	if step.Kind == "workers" {
		// Node groups expose clusterId, not folderId.
		parent := ClusterStep{Kind: "cluster", Key: "cluster"}
		if _, err := d.inspect(ctx, parent, obj.ClusterID, owner); err != nil {
			return r, errors.New("cannot verify the owned parent cluster of the node group")
		}
	} else if obj.FolderID != d.spec.Folder {
		return r, errYCChanged
	}
	if step.Kind == "server" || step.Kind == "agent" {
		if len(obj.NetworkInterfaces) != 1 || len(obj.SecondaryDisks) != 0 {
			return r, errYCChanged
		}
		addr := obj.NetworkInterfaces[0].PrimaryV4Address
		private, _ := netip.ParseAddr(addr.Address)
		if !private.Is4() || !private.IsPrivate() || !bootstrapPublicIP(addr.OneToOneNat.Address) {
			return r, errors.New("cannot verify instance IPv4 addresses")
		}
		r.PrivateIP, r.PublicIP = private.String(), addr.OneToOneNat.Address
	}
	r.ID = id
	return r, nil
}

// Check verifies the saved identity, scope, ownership and any SSH addresses.
func (d *YCDriver) Check(ctx context.Context, step ClusterStep, r ClusterResource, owner string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if !d.validStep(step, owner) || !ycResourceID.MatchString(r.ID) {
		return errYCChanged
	}
	if account, role := ycRole(step.Kind); role != "" {
		found, err := d.hasGrant(ctx, ycGrant(role, r.ID))
		if err != nil {
			return err
		}
		if !found {
			return errYCAbsent
		}
		return d.checkAccount(ctx, account, r.ID, owner)
	}
	current, err := d.inspect(ctx, step, r.ID, owner)
	if err == ycStatus(404) {
		return errYCAbsent
	}
	if err != nil {
		return err
	}
	if current != r {
		return errYCChanged
	}
	return nil
}

// Delete re-reads the immutable target immediately before submission. A retry
// may find the target already gone, including after a lost operation response.
func (d *YCDriver) Delete(ctx context.Context, step ClusterStep, r ClusterResource, owner, uuid string) error {
	if !ycUUID.MatchString(uuid) {
		return errors.New("invalid Yandex Cloud delete key")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	if err := d.Check(ctx, step, r, owner); err != nil {
		if err == errYCAbsent {
			return nil
		}
		return err
	}
	if _, role := ycRole(step.Kind); role != "" {
		delta := ycDelta{Action: "REMOVE", AccessBinding: ycGrant(role, r.ID)}
		endpoint := ycFolders + d.spec.Folder + ":updateAccessBindings"
		body := map[string]any{"accessBindingDeltas": []ycDelta{delta}}
		op, err := d.submit(ctx, http.MethodPost, endpoint, uuid, body, false)
		if err != nil {
			return err
		}
		if !slices.Equal(op.Response.EffectiveDeltas, []ycDelta{delta}) {
			return errors.New("Yandex Cloud did not confirm removal of the requested folder grant")
		}
		return nil
	}
	_, err := d.submit(ctx, http.MethodDelete, ycCollection(step.Kind)+"/"+r.ID, uuid, nil, false)
	return err
}

func ycRole(kind string) (account, role string) {
	switch kind {
	case "cluster-role":
		return "cluster-sa", "k8s.clusters.agent"
	case "public-role":
		return "cluster-sa", "vpc.publicAdmin"
	case "pull-role":
		return "node-sa", "container-registry.images.puller"
	}
	return "", ""
}

func (d *YCDriver) checkAccount(ctx context.Context, account, id, owner string) error {
	_, err := d.inspect(ctx, ClusterStep{Kind: account, Key: account}, id, owner)
	return err
}

type ycBinding struct {
	RoleID  string `json:"roleId"`
	Subject struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"subject"`
	CELExpression string `json:"celExpression,omitempty"`
}

type ycDelta struct {
	Action        string    `json:"action"`
	AccessBinding ycBinding `json:"accessBinding"`
}

func ycGrant(role, id string) ycBinding {
	b := ycBinding{RoleID: role}
	b.Subject.Type, b.Subject.ID = "serviceAccount", id
	return b
}

func (d *YCDriver) hasGrant(ctx context.Context, want ycBinding) (bool, error) {
	base := ycFolders + d.spec.Folder + ":listAccessBindings?pageSize=1000"
	endpoint := base
	for range 100 {
		var page struct {
			AccessBindings []ycBinding
			NextPageToken  string
		}
		if err := d.get(ctx, endpoint, &page); err != nil {
			return false, err
		}
		for _, grant := range page.AccessBindings {
			if grant == want {
				return true, nil
			}
			if grant.RoleID == want.RoleID && grant.Subject == want.Subject {
				return false, errYCChanged // Never remove a conditional grant.
			}
		}
		if page.NextPageToken == "" {
			return false, nil
		}
		if len(page.NextPageToken) > 2000 {
			break
		}
		endpoint = base + "&pageToken=" + url.QueryEscape(page.NextPageToken)
	}
	return false, errors.New("cannot verify all folder access bindings within the paging limit")
}
