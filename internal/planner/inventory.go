package planner

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const (
	AWS      Kind = "aws"
	GCP      Kind = "gcp"
	Azure    Kind = "azure"
	Yandex   Kind = "yandex"
	Selectel Kind = "selectel"
	VK       Kind = "vk"
)

var cloudKinds = []Kind{AWS, GCP, Azure, Yandex, Selectel, VK}
var vmTerms = words(`vms?|virtual machines?|cloud inventory|вм|виртуал(ки|ок|ку)|виртуальн(ые машины|ых машин|ую машину)|облака|облаках`)

// Keep scopes by value: a confirmed plan must use the exact flags previewed.
type CloudOptions struct {
	CloudSnapshots                        string
	AWS, GCP, Azure, Yandex, Selectel, VK source.CloudScope
}

func (o CloudOptions) scope(k Kind) (source.CloudScope, string, string) {
	switch k {
	case AWS:
		return o.AWS, "profile", "region"
	case GCP:
		return o.GCP, "project", "zone"
	case Azure:
		return o.Azure, "subscription", "group"
	case Yandex:
		return o.Yandex, "profile", "folder"
	case Selectel:
		return o.Selectel, "cloud", "region"
	case VK:
		return o.VK, "cloud", "region"
	}
	return source.CloudScope{}, "", ""
}

func (o Options) HasCloud(k Kind) bool {
	s, _, _ := o.scope(k)
	return o.CloudSnapshots != "" || (o.Snapshots == "" && o.LinuxSnapshots == "" && s.Validate(string(k)) == nil)
}

func (o Options) validateCloud(wanted map[Kind]bool) error {
	if o.Selectel.Account != "" && o.Selectel.Account == o.VK.Account {
		return errors.New("use distinct project profiles for --selectel-cloud and --vk-cloud")
	}
	for _, k := range cloudKinds {
		s, account, location := o.scope(k)
		if o.CloudSnapshots != "" && (s.Account != "" || s.Location != "") {
			return errors.New("choose --cloud-snapshots or live cloud scopes")
		}
		if !wanted[k] || o.CloudSnapshots != "" {
			continue
		}
		if o.Snapshots != "" || o.LinuxSnapshots != "" {
			return errors.New("use --cloud-snapshots DIR for cloud checks alongside other snapshots")
		}
		if s.Account == "" || s.Location == "" {
			return fmt.Errorf("supply --%s-%s and --%s-%s or --cloud-snapshots DIR", k, account, k, location)
		}
		if err := s.Validate(string(k)); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	return nil
}

func (o Options) cloudTarget(k Kind) string {
	if o.CloudSnapshots != "" {
		return filepath.Join(o.CloudSnapshots, string(k)+".json")
	}
	s, account, location := o.scope(k)
	return fmt.Sprintf("VM inventory (%s: %s, %s: %s, max: 100)", account, s.Account, location, s.Location)
}
