package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// OpsReport contains only aggregates, normalized minor versions and local text.
// Optional previews are "blocked" or "review"; neither authorizes a change.
type OpsReport struct {
	ServerVersion        string   `json:"server_version"`
	Nodes                int      `json:"nodes"`
	Ready                int      `json:"ready"`
	Schedulable          int      `json:"schedulable"`
	CPUMilli             int64    `json:"cpu_milli"`
	MemoryMiB            int64    `json:"memory_mib"`
	SchedulableCPUMilli  int64    `json:"schedulable_cpu_milli"`
	SchedulableMemoryMiB int64    `json:"schedulable_memory_mib"`
	MonthlyCostCents     int64    `json:"monthly_cost_cents,omitempty"`
	TargetVersion        string   `json:"target_version,omitempty"`
	Upgrade              string   `json:"upgrade,omitempty"`
	Maintenance          string   `json:"maintenance,omitempty"`
	Warnings             []string `json:"warnings,omitempty"`
	Recommendations      []string `json:"recommendations"`
	ClusterCheck         string   `json:"cluster_check,omitempty"`
}

func (r OpsReport) Lines() []string {
	lines := []string{
		fmt.Sprintf("Kubernetes %s: %d nodes, %d Ready, %d schedulable for ordinary pods.", r.ServerVersion, r.Nodes, r.Ready, r.Schedulable),
		fmt.Sprintf("Allocatable: %dm CPU, %d MiB memory total; %dm CPU, %d MiB memory on schedulable nodes.", r.CPUMilli, r.MemoryMiB, r.SchedulableCPUMilli, r.SchedulableMemoryMiB),
	}
	if r.MonthlyCostCents > 0 {
		lines = append(lines, fmt.Sprintf("Estimated all-node cost (730 hours): USD %d.%02d/month.", r.MonthlyCostCents/100, r.MonthlyCostCents%100))
	}
	if r.Upgrade != "" {
		lines = append(lines, fmt.Sprintf("Upgrade preview to %s: %s.", r.TargetVersion, r.Upgrade))
	}
	if r.ClusterCheck != "" {
		lines = append(lines, "Cluster version, Ready node topology and kube-dns endpoint: "+r.ClusterCheck+".")
	}
	if r.Maintenance != "" {
		lines = append(lines, "Node maintenance preview: "+r.Maintenance+".")
	}
	for _, w := range r.Warnings {
		lines = append(lines, "Warning: "+w)
	}
	for _, step := range r.Recommendations {
		lines = append(lines, "Next: "+step)
	}
	return lines
}

func InspectOps(ctx context.Context, s OpsSpec) (report OpsReport, err error) {
	if err := s.Validate(); err != nil {
		return OpsReport{}, err
	}
	namespace := "default"
	if s.ExpectWorkers != 0 {
		namespace = "kube-system"
	}
	c, err := openPlatformClient(ctx, PlatformSpec{Kubeconfig: s.Kubeconfig, Context: s.Context, Namespace: namespace, Name: "ops"}, nil)
	if err != nil {
		return OpsReport{}, err
	}
	defer func() { err = errors.Join(err, c.Close()) }()
	return inspectOps(ctx, s, c)
}

type opsReader interface {
	command(context.Context, []byte, ...string) ([]byte, error)
	Recheck(context.Context) error
}

func inspectOps(ctx context.Context, s OpsSpec, c opsReader) (OpsReport, error) {
	raw, err := c.command(ctx, nil, "version", "-o", "json")
	if err != nil {
		return OpsReport{}, errors.New("cannot read Kubernetes server version")
	}
	var version struct {
		ServerVersion struct{ Major, Minor, GitVersion string }
	}
	if json.Unmarshal(raw, &version) != nil {
		return OpsReport{}, errPlatformDrift
	}
	v := version.ServerVersion
	server := v.Major + "." + strings.TrimSuffix(v.Minor, "+")
	if !opsVersion.MatchString(server) || v.GitVersion != "" && opsMinor(v.GitVersion) != server {
		return OpsReport{}, errors.New("cannot verify Kubernetes server minor version")
	}
	raw, err = c.command(ctx, nil, "get", "nodes", "-o", "json")
	if err != nil {
		return OpsReport{}, errors.New("cannot list Kubernetes nodes")
	}
	report, err := opsSummary(s, server, raw)
	if err != nil {
		return OpsReport{}, err
	}
	if s.ExpectWorkers != 0 {
		dns, err := c.command(ctx, nil, "get", "endpointslices.discovery.k8s.io", "--selector=kubernetes.io/service-name=kube-dns", "-o", "json")
		if err != nil {
			return OpsReport{}, errors.New("cannot read kube-dns EndpointSlices in kube-system")
		}
		servers, version := 0, server
		if k3sVersion.MatchString(s.ExpectVersion) {
			servers, version = 1, v.GitVersion
		}
		report.ClusterCheck = "verified"
		if version != s.ExpectVersion || !clusterTopologyReady(servers, s.ExpectWorkers, raw) || !bootstrapDNSReady(dns) {
			report.ClusterCheck = "not_ready"
			report.Warnings = append(report.Warnings, "Check the API server version, number and roles of Ready nodes, and kube-dns UDP 53 endpoints.")
		}
	}
	if err := c.Recheck(ctx); err != nil {
		return OpsReport{}, err
	}
	return report, nil
}

var opsRelease = regexp.MustCompile(`^v(1\.[1-9][0-9])\.[0-9]+(?:-[a-zA-Z0-9.-]+)?(?:\+[a-zA-Z0-9.-]+)?$`)

func opsMinor(version string) string {
	if m := opsRelease.FindStringSubmatch(version); m != nil {
		return m[1]
	}
	return ""
}

var (
	opsNumber = regexp.MustCompile(`^([0-9]{1,19}(?:\.[0-9]{1,9})?)([a-zA-Z]{0,2})$`)
	opsCPU    = map[string]int64{"": 1000, "m": 1}
	opsMemory = map[string]int64{
		"": 1, "Ki": 1 << 10, "Mi": 1 << 20, "Gi": 1 << 30, "Ti": 1 << 40, "Pi": 1 << 50, "Ei": 1 << 60,
		"k": 1e3, "M": 1e6, "G": 1e9, "T": 1e12, "P": 1e15, "E": 1e18,
	}
)

// Accept only exact, positive whole millicores or bytes. Unsupported quantity
// spellings must not silently turn into zero, round up or wrap.
func opsQuantity(text string, units map[string]int64) (int64, bool) {
	m := opsNumber.FindStringSubmatch(text)
	if m == nil || units[m[2]] == 0 {
		return 0, false
	}
	q, ok := new(big.Rat).SetString(m[1])
	if !ok {
		return 0, false
	}
	q.Mul(q, new(big.Rat).SetInt64(units[m[2]]))
	if !q.IsInt() || !q.Num().IsInt64() || q.Sign() <= 0 {
		return 0, false
	}
	return q.Num().Int64(), true
}

type opsNodeList struct {
	APIVersion, Kind string
	Metadata         struct{ Continue string }
	Items            []opsNode
}

type opsNode struct {
	APIVersion, Kind string
	Metadata         struct {
		Name, DeletionTimestamp string
		Labels                  map[string]string
	}
	Spec *struct {
		Unschedulable bool
		Taints        []struct{ Key, Effect string }
	}
	Status struct {
		Conditions  []struct{ Type, Status string }
		Allocatable struct{ CPU, Memory string }
		NodeInfo    struct{ KubeletVersion string }
	}
}

type opsState struct {
	ready, healthy, cordoned, tainted, controlPlane bool
}

func (n *opsNode) isControlPlane() bool {
	const control, master = "node-role.kubernetes.io/control-plane", "node-role.kubernetes.io/master"
	_, cp := n.Metadata.Labels[control]
	_, legacy := n.Metadata.Labels[master]
	if cp || legacy {
		return true
	}
	if n.Spec != nil {
		for _, t := range n.Spec.Taints {
			if t.Key == control || t.Key == master {
				return true
			}
		}
	}
	return false
}

func (n *opsNode) state() (opsState, error) {
	if n.Kind != "Node" || n.APIVersion != "v1" || !platformDNS(n.Metadata.Name) || n.Spec == nil {
		return opsState{}, errPlatformDrift
	}
	st := opsState{cordoned: n.Spec.Unschedulable, controlPlane: n.isControlPlane()}
	for _, t := range n.Spec.Taints {
		switch t.Effect {
		case "NoSchedule", "NoExecute":
			st.tainted = true
		case "PreferNoSchedule":
		default:
			return opsState{}, errPlatformDrift
		}
	}
	seen := map[string]bool{}
	unhealthy := n.Metadata.DeletionTimestamp != ""
	for _, c := range n.Status.Conditions {
		if c.Type == "" || seen[c.Type] || c.Status != "True" && c.Status != "False" && c.Status != "Unknown" {
			return opsState{}, errPlatformDrift
		}
		seen[c.Type] = true
		switch c.Type {
		case "Ready":
			st.ready = c.Status == "True"
		case "MemoryPressure", "DiskPressure", "PIDPressure", "NetworkUnavailable":
			unhealthy = unhealthy || c.Status != "False"
		}
	}
	st.healthy = st.ready && !unhealthy
	return st, nil
}

func opsSummary(s OpsSpec, server string, raw []byte) (OpsReport, error) {
	var list opsNodeList
	if json.Unmarshal(raw, &list) != nil || list.APIVersion != "v1" || list.Kind != "List" && list.Kind != "NodeList" ||
		list.Metadata.Continue != "" || list.Items == nil {
		return OpsReport{}, errors.New("expected a complete Kubernetes node list with an items array")
	}
	if len(list.Items) == 0 && s.ExpectWorkers == 0 {
		return OpsReport{}, errors.New("expected a complete, nonempty Kubernetes node list")
	}
	r := OpsReport{ServerVersion: server, Nodes: len(list.Items), TargetVersion: s.TargetVersion}
	r.MonthlyCostCents = int64(r.Nodes) * int64(s.NodeHourlyCents) * 730
	current, _ := strconv.Atoi(server[2:])
	var selected *opsState
	var spare, unhealthy, skew bool
	seen := map[string]bool{}
	var totalBytes, schedBytes int64
	for i := range list.Items {
		n := &list.Items[i]
		st, err := n.state()
		if err != nil || seen[n.Metadata.Name] {
			return OpsReport{}, errPlatformDrift
		}
		seen[n.Metadata.Name] = true
		cpu, cpuOK := opsQuantity(n.Status.Allocatable.CPU, opsCPU)
		mem, memOK := opsQuantity(n.Status.Allocatable.Memory, opsMemory)
		if !cpuOK || !memOK || cpu > math.MaxInt64-r.CPUMilli || mem > math.MaxInt64-totalBytes {
			return OpsReport{}, errors.New("cannot verify allocatable CPU or memory on every node")
		}
		r.CPUMilli += cpu
		totalBytes += mem
		if st.ready {
			r.Ready++
		}
		unhealthy = unhealthy || !st.healthy
		if st.healthy && !st.cordoned && !st.tainted {
			r.Schedulable++
			r.SchedulableCPUMilli += cpu
			schedBytes += mem
			if n.Metadata.Name != s.Node && !st.controlPlane {
				spare = true
			}
		}
		if n.Metadata.Name == s.Node {
			selected = &st
		}
		if s.TargetVersion != "" {
			// A kubelet must not lead the current API server or trail the
			// next minor by over three releases (two before kubelet 1.25).
			v := opsMinor(n.Status.NodeInfo.KubeletVersion)
			minor, _ := strconv.Atoi(strings.TrimPrefix(v, "1."))
			gap := current + 1 - minor
			skew = skew || v == "" || minor > current || gap > 3 || minor < 25 && gap > 2
		}
	}
	// Round down only after summing, since node memory commonly uses Ki.
	r.MemoryMiB, r.SchedulableMemoryMiB = totalBytes>>20, schedBytes>>20
	r.Recommendations = []string{"Compare pod requests and usage with allocatable capacity; it does not measure free resources."}
	if unhealthy {
		r.Warnings = append(r.Warnings, "Restore node health before changes: check Ready, pressure, network and terminating nodes.")
	}
	if r.Nodes == 0 {
		r.Warnings = append(r.Warnings, "No nodes are registered; check the cluster context and node registration.")
	} else if r.Schedulable == 0 {
		r.Warnings = append(r.Warnings, "No schedulable nodes for ordinary pods; check health, cordons and taints.")
	}
	if s.TargetVersion != "" {
		r.Upgrade = "review"
		if s.TargetVersion != fmt.Sprintf("1.%d", current+1) {
			r.Warnings = append(r.Warnings, "Only the next Kubernetes minor is supported; do not skip, repeat or downgrade.")
			r.Upgrade = "blocked"
		}
		if skew {
			r.Warnings = append(r.Warnings, "Verify or reconcile kubelet versions: missing, invalid or outside the supported skew for the next minor.")
		}
		if skew || unhealthy || r.Schedulable == 0 {
			r.Upgrade = "blocked"
		}
		r.Recommendations = append(r.Recommendations, "Check provider support, deprecated APIs, add-ons and backups before upgrading the control plane, then workers in stages.")
	}
	if s.Node != "" {
		r.maintenancePreview(selected, spare, unhealthy)
	}
	return r, nil
}

func (r *OpsReport) maintenancePreview(node *opsState, spare, unhealthy bool) {
	r.Maintenance = "blocked"
	if node == nil {
		r.Warnings = append(r.Warnings, "Selected node is absent; verify the selection and context.")
	} else {
		if node.cordoned {
			r.Warnings = append(r.Warnings, "Selected node is already cordoned; review ongoing maintenance.")
		}
		if node.controlPlane {
			r.Warnings = append(r.Warnings, "Selected node is a control plane member; verify quorum and use a dedicated procedure.")
		}
		if !node.healthy || node.tainted {
			r.Warnings = append(r.Warnings, "Selected node is unhealthy or has a hard scheduling taint; investigate first.")
		}
		if !spare {
			r.Warnings = append(r.Warnings, "No spare schedulable worker was found; arrange replacement capacity first.")
		}
		if !node.cordoned && !node.controlPlane && !node.tainted && !unhealthy && spare {
			r.Maintenance = "review"
		}
	}
	r.Recommendations = append(r.Recommendations, "Check pod disruption budgets (PDBs), replicas, placement and local storage. This preview cannot verify eviction safety or spare capacity.")
}
