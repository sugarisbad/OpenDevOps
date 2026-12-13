package source

import (
	"context"
	"errors"
	"slices"
)

// CheckVersion checks the same release channel selected by the blueprint.
// In particular do not create IAM grants for an unavailable cluster version.
func (d *YCDriver) CheckVersion(ctx context.Context) error {
	if d.spec.Mode != "managed" || d.deleteOnly {
		return nil
	}
	var versions struct {
		AvailableVersions []struct {
			ReleaseChannel string
			Versions       []string
		}
	}
	if err := d.get(ctx, "https://mks.api.cloud.yandex.net/managed-kubernetes/v1/versions", &versions); err != nil {
		return err
	}
	for _, channel := range versions.AvailableVersions {
		if channel.ReleaseChannel == "REGULAR" && slices.Contains(channel.Versions, d.spec.Version) {
			return nil
		}
	}
	return errors.New("requested version is not available in the Yandex Cloud REGULAR channel; see yc managed-kubernetes list-versions")
}
