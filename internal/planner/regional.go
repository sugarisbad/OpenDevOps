package planner

import "github.com/sugarisbad/OpenDevOps/v2/internal/analysis"

// Regional checks only expose already collected snapshot states. Keep them out
// of the live plan catalog and reject mixed batches at the decoder boundary.
const (
	ReleaseCluster  Kind = "release_cluster"
	ReleaseWorkload Kind = "release_workload"
	ReleasePipeline Kind = "release_pipeline"
)

func RegionalBatch(kinds []Kind) bool {
	if len(kinds) == 0 || len(kinds) > 3 {
		return false
	}
	seen := map[Kind]bool{}
	for _, k := range kinds {
		if seen[k] || k != ReleaseCluster && k != ReleaseWorkload && k != ReleasePipeline {
			return false
		}
		seen[k] = true
	}
	return true
}
func ReleaseSection(check analysis.RegionalCheck) Kind {
	switch check.Source {
	case "yandex", "selectel", "yandex.cluster", "yandex.groups", "selectel.cluster", "selectel.groups":
		return ReleaseCluster
	case "kubectl", "deployment.image", "pods.container", "pods.image":
		return ReleaseWorkload
	case "gitflic.pipeline":
		return ReleasePipeline
	}
	return ""
}
