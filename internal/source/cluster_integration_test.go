package source

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This opt-in test only targets the two-node, loopback-only CI fixture.
func TestDisposableK3sReadiness(t *testing.T) {
	path := os.Getenv("OPENDEVOPS_K3S_TEST_CONFIG")
	if path == "" {
		t.Skip("requires the disposable K3s workflow")
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "server: https://127.0.0.1:6443") {
		t.Fatal("expected disposable loopback kubeconfig")
	}
	dir := t.TempDir()
	cfg := filepath.Join(dir, "kubeconfig")
	if err := os.WriteFile(cfg, append([]byte("# opendevops-test\n"), raw...), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", filepath.Join(dir, "wrong-default"))
	s := ClusterSpec{Name: "test", Mode: "k3s", Workers: 1, Profile: "lab", Folder: "b1g0123456789abcdef0",
		Zone: "ru-central1-a", Version: "v1.34.3+k3s1", AdminCIDR: "203.0.113.8/32",
		Identity: filepath.Join(dir, "id"), PublicKey: filepath.Join(dir, "id.pub"), KnownHosts: filepath.Join(dir, "known_hosts")}
	if err := VerifyCluster(t.Context(), s, cfg); err != nil {
		t.Fatal(err)
	}
	ops := OpsSpec{Kubeconfig: cfg, Context: "default", ExpectWorkers: 1, ExpectVersion: s.Version}
	for _, want := range []string{"verified", "not_ready"} {
		report, err := InspectOps(t.Context(), ops)
		if err != nil || report.ClusterCheck != want {
			t.Fatalf("ops: expected %s, got %s (%v)", want, report.ClusterCheck, err)
		}
		ops.ExpectWorkers++
	}
	s.Workers++
	if err := verifyClusterOnce(t.Context(), s, cfg); err == nil {
		t.Fatal("reported success despite a missing worker")
	}
	t.Log("Verified K3s server, worker and kube-dns EndpointSlice; rejected a missing worker")
}
