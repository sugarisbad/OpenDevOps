package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// VerifyCluster waits for the exact topology and ready backends of the DNS
// service. Both checks are read-only and use only the stack kubeconfig.
func VerifyCluster(ctx context.Context, s ClusterSpec, kubeconfig string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	data, err := stackConfig(kubeconfig)
	if err != nil || !strings.HasPrefix(data, "# opendevops-") {
		return errStackConfig
	}
	if _, err := bootstrapTool("kubectl"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	for {
		err := verifyClusterOnce(ctx, s, kubeconfig)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%v: %w", err, ctx.Err())
		case <-time.After(5 * time.Second):
		}
	}
}

func verifyClusterOnce(ctx context.Context, s ClusterSpec, kubeconfig string) error {
	get := func(resource string, args ...string) ([]byte, error) {
		cmd := []string{"--kubeconfig", kubeconfig, "--request-timeout=12s", "get", resource, "-o", "json"}
		return bootstrapRun(ctx, 20*time.Second, "kubectl", nil, append(cmd, args...)...)
	}
	nodes, err := get("nodes")
	if err != nil {
		return errors.New("cannot list cluster nodes; check API connectivity and access")
	}
	if !bootstrapNodesReady(s, nodes) {
		return fmt.Errorf("waiting for %d Ready servers and %d Ready workers", bootstrapServers(s), s.Workers)
	}
	dns, err := get("endpointslices.discovery.k8s.io", "--namespace=kube-system", "--selector=kubernetes.io/service-name=kube-dns")
	if err != nil || !bootstrapDNSReady(dns) {
		return errors.New("waiting for a Ready kube-dns endpoint on UDP port 53; check DNS and EndpointSlice access")
	}
	return nil
}

func bootstrapNodesReady(s ClusterSpec, raw []byte) bool {
	return clusterTopologyReady(bootstrapServers(s), s.Workers, raw)
}

func clusterTopologyReady(wantServers, workers int, raw []byte) bool {
	var list struct {
		Items []struct {
			Metadata struct {
				Name              string
				Labels            map[string]string
				DeletionTimestamp string
			}
			Status struct {
				Conditions []struct{ Type, Status string }
			}
		}
	}
	if json.Unmarshal(raw, &list) != nil || len(list.Items) != wantServers+workers {
		return false
	}
	seen := map[string]bool{}
	servers := 0
	for _, node := range list.Items {
		name := node.Metadata.Name
		if name == "" || seen[name] || node.Metadata.DeletionTimestamp != "" {
			return false
		}
		seen[name] = true
		if _, ok := node.Metadata.Labels["node-role.kubernetes.io/control-plane"]; ok {
			servers++
		}
		ready := false
		for _, cond := range node.Status.Conditions {
			if cond.Type == "Ready" {
				if ready || cond.Status != "True" {
					return false
				}
				ready = true
			}
		}
		if !ready {
			return false
		}
	}
	return servers == wantServers
}

func bootstrapDNSReady(raw []byte) bool {
	var list struct {
		Items []struct {
			Ports []struct {
				Port     int
				Protocol string
			}
			Endpoints []struct {
				Addresses  []string
				Conditions struct{ Ready, Terminating bool }
			}
		}
	}
	if json.Unmarshal(raw, &list) != nil {
		return false
	}
	for _, slice := range list.Items {
		for _, port := range slice.Ports {
			if port.Port != 53 || port.Protocol != "UDP" {
				continue
			}
			for _, ep := range slice.Endpoints {
				if ep.Conditions.Ready && !ep.Conditions.Terminating && len(ep.Addresses) > 0 && ep.Addresses[0] != "" {
					return true
				}
			}
		}
	}
	return false
}
