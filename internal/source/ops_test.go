package source

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const opsTestVersion = `{"serverVersion":{"major":"1","minor":"32+","gitVersion":"v1.32.4-private-build"}}`
const opsTestWorker = `{"apiVersion":"v1","kind":"Node",
	"metadata":{"name":"private-worker","uid":"private-uid","labels":{"extra":"private-label"}},
	"spec":{},"status":{"allocatable":{"cpu":"1750m","memory":"1536Ki"},
	"conditions":[{"type":"Ready","status":"True"}],"nodeInfo":{"kubeletVersion":"v1.32.4+k3s1"}}}`

func opsTestNodes(first string, others ...string) string {
	items := []string{first}
	for i, other := range others {
		items = append(items, strings.Replace(other, "private-worker", "private-"+strconv.Itoa(i), 1))
	}
	return `{"apiVersion":"v1","kind":"List","items":[` + strings.Join(items, ",") + `]}`
}

type opsStub struct {
	version, nodes, dns string
	failAt              int
	calls               []string
}

func (c *opsStub) command(_ context.Context, input []byte, args ...string) ([]byte, error) {
	c.calls = append(c.calls, strings.Join(args, " "))
	if input != nil || c.failAt == len(c.calls) {
		return nil, errors.New("private-diagnostics")
	}
	if args[0] == "version" {
		return []byte(c.version), nil
	}
	if args[1] == "endpointslices.discovery.k8s.io" {
		return []byte(c.dns), nil
	}
	return []byte(c.nodes), nil
}

func TestOpsClusterCheck(t *testing.T) {
	const readyDNS = `{"items":[{"ports":[{"port":53,"protocol":"UDP"}],"endpoints":[{"addresses":["10.1.1.1"],"conditions":{"ready":true}}]}]}`
	server := strings.Replace(opsTestWorker, `"extra"`, `"node-role.kubernetes.io/control-plane"`, 1)
	k3s := strings.Replace(opsTestVersion, "-private-build", "+k3s1", 1)
	for _, tt := range []struct {
		version, expected, nodes, dns, want string
	}{
		{opsTestVersion, "1.32", opsTestNodes(opsTestWorker), readyDNS, "verified"},
		{opsTestVersion, "1.32", opsTestNodes(opsTestWorker), "{}", "not_ready"},
		{opsTestVersion, "1.33", opsTestNodes(opsTestWorker), readyDNS, "not_ready"},
		{k3s, "v1.32.4+k3s1", opsTestNodes(server, opsTestWorker), readyDNS, "verified"},
		{k3s, "v1.32.5+k3s1", opsTestNodes(server, opsTestWorker), readyDNS, "not_ready"},
		{k3s, "v1.32.4+k3s1", opsTestNodes(opsTestWorker, opsTestWorker), readyDNS, "not_ready"},
	} {
		c := &opsStub{version: tt.version, nodes: tt.nodes, dns: tt.dns}
		report, err := inspectOps(t.Context(), OpsSpec{ExpectWorkers: 1, ExpectVersion: tt.expected}, c)
		if err != nil || report.ClusterCheck != tt.want || !slices.Equal(c.calls, []string{"version -o json", "get nodes -o json", "get endpointslices.discovery.k8s.io --selector=kubernetes.io/service-name=kube-dns -o json", "recheck"}) {
			t.Errorf("expected %s, got %s (%v): %q", tt.want, report.ClusterCheck, err, c.calls)
		}
	}
}

func TestOpsClusterControlPlaneRoles(t *testing.T) {
	for _, role := range []string{"control-plane", "master"} {
		key := "node-role.kubernetes.io/" + role
		for marker, server := range map[string]string{
			"label": strings.Replace(opsTestWorker, `"extra"`, `"`+key+`"`, 1),
			"taint": strings.Replace(opsTestWorker, `"spec":{}`, `"spec":{"taints":[{"key":"`+key+`","effect":"NoSchedule"}]}`, 1),
		} {
			t.Run(role+"/"+marker, func(t *testing.T) {
				if clusterTopologyReady(0, 1, []byte(opsTestNodes(server))) {
					t.Fatal("control plane counted as a managed worker")
				}
				if !clusterTopologyReady(1, 1, []byte(opsTestNodes(server, opsTestWorker))) {
					t.Fatal("control plane not recognized in K3s topology")
				}
			})
		}
	}
}

func TestOpsEmptyNodeList(t *testing.T) {
	s := OpsSpec{ExpectWorkers: 1, ExpectVersion: "1.32"}
	for _, kind := range []string{"NodeList", "List"} {
		nodes := `{"apiVersion":"v1","kind":"` + kind + `","items":[]}`
		c := &opsStub{version: opsTestVersion, nodes: nodes, dns: fixtureDNS}
		r, err := inspectOps(t.Context(), s, c)
		if err != nil || r.ClusterCheck != "not_ready" || r.ServerVersion != "1.32" ||
			r.Nodes != 0 || r.Ready != 0 || r.Schedulable != 0 || !strings.Contains(strings.Join(r.Warnings, " "), "No nodes") {
			t.Fatalf("empty %s: %+v, %v", kind, r, err)
		}
		if _, err := opsSummary(OpsSpec{}, "1.32", []byte(nodes)); err == nil {
			t.Fatalf("ordinary ops accepted empty %s", kind)
		}
	}
	for _, nodes := range []string{
		`{"apiVersion":"v1","kind":"NodeList"}`,
		`{"apiVersion":"v1","kind":"NodeList","items":null}`,
		`{"apiVersion":"v1","kind":"NodeList","items":{}}`,
		`{"apiVersion":"v1","kind":"NodeList","metadata":{"continue":"private-page"},"items":[]}`,
		`{"apiVersion":"v1","kind":"PodList","items":[]}`,
		`{"apiVersion":"v2","kind":"NodeList","items":[]}`,
	} {
		c := &opsStub{version: opsTestVersion, nodes: nodes, dns: fixtureDNS}
		r, err := inspectOps(t.Context(), s, c)
		if err == nil || strings.Contains(err.Error(), "private-") || r.ClusterCheck != "" {
			t.Fatalf("expected sanitized read failure for %s: %+v, %v", nodes, r, err)
		}
	}
}

func (c *opsStub) Recheck(context.Context) error {
	c.calls = append(c.calls, "recheck")
	if c.failAt == len(c.calls) {
		return errPlatformDrift
	}
	return nil
}

func TestOpsReadOnlyAggregates(t *testing.T) {
	cordoned := strings.NewReplacer(`"spec":{}`, `"spec":{"unschedulable":true}`, "1750m", "2", "1536Ki", "1.5Gi").Replace(opsTestWorker)
	unknown := strings.NewReplacer(`"True"`, `"Unknown"`, "1750m", "0.5", "1536Ki", "1048576").Replace(opsTestWorker)
	c := &opsStub{version: opsTestVersion, nodes: opsTestNodes(opsTestWorker, opsTestWorker, cordoned, unknown)}
	s := OpsSpec{Node: "private-worker", Context: "private-context", NodeHourlyCents: 21, TargetVersion: "1.33"}
	r, err := inspectOps(t.Context(), s, c)
	if err != nil || !slices.Equal(c.calls, []string{"version -o json", "get nodes -o json", "recheck"}) {
		t.Fatalf("reads %q: %v", c.calls, err)
	}
	if r.Nodes != 4 || r.Ready != 3 || r.Schedulable != 2 || r.CPUMilli != 6000 || r.MemoryMiB != 1540 ||
		r.SchedulableCPUMilli != 3500 || r.SchedulableMemoryMiB != 3 || r.MonthlyCostCents != 61320 ||
		r.ServerVersion != "1.32" || r.Upgrade != "blocked" || r.Maintenance != "blocked" {
		t.Fatalf("unexpected report: %+v", r)
	}
	raw, err := json.Marshal(r)
	lines := strings.Join(r.Lines(), "\n")
	if err != nil || strings.Contains(string(raw)+lines, "private-") || !strings.Contains(lines, "USD 613.20") ||
		!strings.Contains(lines, "PDB") || !strings.Contains(lines, "eviction") {
		t.Fatalf("unsafe or incomplete report: %s\n%s", raw, lines)
	}
}

func TestOpsPreviews(t *testing.T) {
	s := OpsSpec{Node: "private-worker", TargetVersion: "1.33"}
	for _, tc := range []struct {
		name, from, to, warning string
	}{
		{"healthy", "", "", ""},
		{"cordon", `"spec":{}`, `"spec":{"unschedulable":true}`, "cordoned"},
		{"control", `"extra"`, `"node-role.kubernetes.io/control-plane"`, "control plane"},
		{"legacy", `"extra"`, `"node-role.kubernetes.io/master"`, "control plane"},
		{"notReady", `"True"`, `"False"`, "unhealthy"},
		{"pressure", `"conditions":[`, `"conditions":[{"type":"DiskPressure","status":"True"},`, "unhealthy"},
		{"absent", `"private-worker"`, `"other"`, "absent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := strings.Replace(opsTestWorker, tc.from, tc.to, 1)
			r, err := opsSummary(s, "1.32", []byte(opsTestNodes(node, opsTestWorker)))
			if err != nil || tc.warning == "" && (r.Maintenance != "review" || r.Upgrade != "review") ||
				tc.warning != "" && (r.Maintenance != "blocked" || !strings.Contains(strings.Join(r.Warnings, " "), tc.warning)) {
				t.Fatalf("%+v, %v", r, err)
			}
		})
	}
	tainted := strings.Replace(opsTestWorker, `"spec":{}`, `"spec":{"taints":[{"key":"dedicated","effect":"NoSchedule"}]}`, 1)
	r, err := opsSummary(s, "1.32", []byte(opsTestNodes(opsTestWorker, tainted)))
	if err != nil || r.Schedulable != 1 || r.Maintenance != "blocked" || !strings.Contains(strings.Join(r.Warnings, " "), "No spare") {
		t.Fatalf("tainted worker counted as spare: %+v, %v", r, err)
	}
}

func TestOpsUpgradeSkew(t *testing.T) {
	for _, tc := range []struct{ server, target, kubelet, want string }{
		{"1.32", "1.32", "v1.32.1", "blocked"},
		{"1.32", "1.31", "v1.32.1", "blocked"},
		{"1.32", "1.34", "v1.32.1", "blocked"},
		{"1.32", "1.33", "v1.30.0", "review"},
		{"1.32", "1.33", "v1.29.2", "blocked"},
		{"1.32", "1.33", "v1.33.0", "blocked"},
		{"1.26", "1.27", "v1.24.0", "blocked"},
		{"1.32", "1.33", "", "blocked"},
		{"1.32", "1.33", "v1.32.1 private-data", "blocked"},
	} {
		node := strings.Replace(opsTestWorker, "v1.32.4+k3s1", tc.kubelet, 1)
		r, err := opsSummary(OpsSpec{TargetVersion: tc.target}, tc.server, []byte(opsTestNodes(node)))
		if err != nil || r.Upgrade != tc.want {
			t.Errorf("%+v: %+v, %v", tc, r, err)
		}
	}
}

func TestOpsRejectsUnverifiedResults(t *testing.T) {
	nodes := opsTestNodes(opsTestWorker)
	for _, c := range []opsStub{
		{version: opsTestVersion, nodes: nodes, failAt: 1},
		{version: opsTestVersion, nodes: nodes, failAt: 2},
		{version: opsTestVersion, nodes: nodes, failAt: 3},
		{version: `{"clientVersion":{"major":"1","minor":"32"}}`, nodes: nodes},
		{version: strings.Replace(opsTestVersion, "32+", "31", 1), nodes: nodes},
		{version: opsTestVersion, nodes: `{}`},
		{version: opsTestVersion, nodes: strings.Replace(nodes, `"items"`, `"metadata":{"continue":"private-page"},"items"`, 1)},
		{version: opsTestVersion, nodes: strings.Replace(nodes, `"conditions":[`, `"conditions":[{"type":"Ready","status":"False"},`, 1)},
		{version: opsTestVersion, nodes: strings.Replace(opsTestNodes(opsTestWorker, opsTestWorker), "private-0", "private-worker", 1)},
		{version: opsTestVersion, nodes: strings.Replace(nodes, "1750m", "0.0001", 1)},
		{version: opsTestVersion, nodes: strings.Replace(nodes, "1750m", "-10m", 1)},
		{version: opsTestVersion, nodes: strings.Replace(nodes, "1536Ki", "1GB", 1)},
		{version: opsTestVersion, nodes: strings.Replace(nodes, "1536Ki", "8Ei", 1)},
		{version: opsTestVersion, nodes: strings.ReplaceAll(opsTestNodes(opsTestWorker, opsTestWorker), "1536Ki", "4Ei")},
	} {
		r, err := inspectOps(t.Context(), OpsSpec{}, &c)
		if err == nil || strings.Contains(err.Error(), "private-") || r.Nodes != 0 || r.ServerVersion != "" {
			t.Fatalf("expected sanitized failure with no partial report: %+v, %v", r, err)
		}
	}
}
