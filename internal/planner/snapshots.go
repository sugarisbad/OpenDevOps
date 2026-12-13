package planner

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

// RunSnapshots is a separate, local-only collector for delegated requests.
// Never fall through to Plan.collect: missing files are not permission to
// query a live account, invoke a subprocess or read from the protocol stream.
func (p Plan) RunSnapshots(ctx context.Context) (Result, error) {
	return p.execute(ctx, func(_ context.Context, k Kind) (string, error) {
		switch k {
		case Pods, Events, Releases, ArgoCD, Flux, HelmRelease, Prometheus, Loki, Grafana:
			return source.ReadSnapshot(p.opts.Snapshots, string(k)+".json")
		case AWS, GCP, Azure, Yandex, Selectel, VK:
			return source.ReadSnapshot(p.opts.CloudSnapshots, string(k)+".json")
		case Service, Disk, Pressure:
			return source.ReadSnapshot(p.opts.LinuxSnapshots, string(k)+".txt")
		case Terraform, OpenTofu, Ansible:
			path := p.opts.file(k)
			return source.ReadSnapshot(filepath.Dir(path), filepath.Base(path))
		default:
			return "", errors.New("check unavailable for replay")
		}
	})
}
