package main

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func (r platformReport) description() string {
	var b strings.Builder
	s := r.Spec
	fmt.Fprintf(&b, "Offline preview | Kubernetes platform | create or resume\nKubeconfig: %s\nContext %q | namespace %s | application %s\n",
		s.Kubeconfig, s.Context, s.Namespace, s.Name)
	fmt.Fprintln(&b, "Create missing resources and verify readiness in the selected namespace:")
	for i, obj := range r.Objects {
		meta := obj["metadata"].(source.PlatformObject)
		fmt.Fprintf(&b, "  %d. %s/%s\n", i+1, obj["kind"], meta["name"])
		if obj["kind"] == "StatefulSet" || obj["kind"] == "Deployment" {
			template := obj["spec"].(source.PlatformObject)["template"].(source.PlatformObject)
			containers := template["spec"].(source.PlatformObject)["containers"].([]source.PlatformObject)
			for _, container := range containers {
				fmt.Fprintln(&b, "     Image:", container["image"])
			}
		}
	}
	fmt.Fprintf(&b, "ClusterIP and TCP readiness on port %d | replicas: %d | requests per app pod: 100m CPU, 128Mi memory\n", s.Port, s.Replicas)
	if s.MaxReplicas > 0 {
		fmt.Fprintf(&b, "Autoscaling: %d–%d replicas at 70%% CPU utilization; requires resource metrics.\n", s.Replicas, s.MaxReplicas)
	}
	if s.PullSecret != "" {
		fmt.Fprintln(&b, "Registry pull Secret:", s.PullSecret)
	}
	if s.ObjectSecret != "" {
		fmt.Fprintf(&b, "Expose existing S3 bucket credentials to the app from Secret %s; storage, requests and transfer may incur charges.\n", s.ObjectSecret)
	}
	if s.Database != "" {
		fmt.Fprintln(&b, "Database requests: 250m CPU, 512Mi memory; limits: 1 CPU, 1Gi memory.")
		fmt.Fprintf(&b, "Database: %s (single instance) | app and database use Secret %s | PVC: %d GiB, class %s\n",
			s.Database, s.DBSecret, s.StorageGiB, cmp.Or(s.StorageClass, "cluster default"))
		if s.RestoreFrom != "" {
			fmt.Fprintf(&b, "Restore the new PVC from ready VolumeSnapshot %s in this namespace; requires compatible storage and credentials.\n", s.RestoreFrom)
		}
		if s.SnapshotClass != "" {
			fmt.Fprintf(&b, "Take one live PVC snapshot after readiness using CSI snapshot class %s; no database quiescing or recurring backups.\n", s.SnapshotClass)
		}
		fmt.Fprintln(&b, "Provisioned volumes and retained snapshots can continue to incur storage charges after pods stop.")
	}
	if s.Host != "" {
		fmt.Fprintf(&b, "Ingress: %s/ → %s:%d | class %s | TLS Secret: %s\n", s.Host, s.Name, s.Port, s.IngressClass, cmp.Or(s.TLSSecret, "none"))
		if s.ExternalDNS {
			fmt.Fprintf(&b, "Request DNS publication of %s via the existing ExternalDNS controller.\n", s.Host)
		} else {
			fmt.Fprintln(&b, "No ExternalDNS annotation; review DNS separately.")
		}
		fmt.Fprintln(&b, "The ingress controller may expose the app publicly. Load balancer, DNS and traffic charges may apply.")
	}
	fmt.Fprintln(&b, "Assumptions: existing namespace, referenced Secrets, controllers and sufficient quota.")
	fmt.Fprintln(&b, "Cost: workloads consume cluster capacity and may require more nodes. Rates depend on your provider. Created resources remain on failure.")
	return b.String()
}
