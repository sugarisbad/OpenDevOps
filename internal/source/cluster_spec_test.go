package source

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func offlineClusterSpec(t *testing.T, mode string) ClusterSpec {
	t.Helper()
	s := ClusterSpec{
		Profile: "dev", Folder: "b1g01234567890123456", Name: "demo-1",
		Mode: mode, Zone: "ru-central1-d", Workers: 1, AdminCIDR: "192.0.2.1/32", Version: "1.34",
	}
	if mode == "k3s" {
		dir := t.TempDir()
		s.PublicKey = filepath.Join(dir, "id_ed25519.pub")
		s.Identity = filepath.Join(dir, "id_ed25519")
		s.KnownHosts = filepath.Join(dir, "known_hosts")
		s.Version = "v1.34.3+k3s1"
	}
	return s
}

func TestOfflineClusterValidation(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	managed, k3s := offlineClusterSpec(t, "managed"), offlineClusterSpec(t, "k3s")
	for _, s := range []ClusterSpec{managed, k3s} {
		for i, zone := range []string{"ru-central1-a", "ru-central1-b", "ru-central1-d"} {
			s.Zone, s.Name = zone, []string{"a", "web-2", strings.Repeat("x", 24)}[i]
			s.Workers, s.HA = []int{1, 3, 12}[i], i > 0
			if err := s.Validate(); err != nil {
				t.Fatal("offline validation failed:", err)
			}
		}
	}
	reject := func(s ClusterSpec) {
		t.Helper()
		err := s.Validate()
		if err == nil || strings.Contains(err.Error(), "sensitive") || len(s.Steps()) != 0 || strings.Contains(s.Estimate(), "RUB") {
			t.Errorf("invalid spec produced a plan, quote or unsafe error: %v", err)
		}
	}
	for _, name := range []string{"", "-demo", "1a", "demo-", "aB", "a_b", strings.Repeat("x", 25), "sk-sensitive"} {
		s := managed
		s.Name = name
		reject(s)
	}
	for _, cidr := range []string{"", "0.0.0.0/0", "0.0.0.0/32", "0.1.2.3/32", "192.0.2.1", "192.0.2.1/31",
		"10.0.0.1/32", "100.64.0.1/32", "224.1.1.1/32", "240.0.0.1/32", "255.255.255.255/32", "::1/128", "::ffff:192.0.2.1/32"} {
		s := managed
		s.AdminCIDR = cidr
		reject(s)
	}
	for _, change := range []func(*ClusterSpec){
		func(s *ClusterSpec) { s.Profile = "y0_sensitive" },
		func(s *ClusterSpec) { s.Folder = "short" },
		func(s *ClusterSpec) { s.Zone = "ru-central1-c" },
		func(s *ClusterSpec) { s.Mode = "other" },
		func(s *ClusterSpec) { s.Workers = 0 },
		func(s *ClusterSpec) { s.Workers = 13 },
		func(s *ClusterSpec) { s.HA, s.Workers = true, 2 },
		func(s *ClusterSpec) { s.Version = "1.34.1" },
		func(s *ClusterSpec) { s.Version = "latest" },
	} {
		for _, s := range []ClusterSpec{managed, k3s} {
			change(&s)
			reject(s)
		}
	}
	for _, version := range []string{"1.34", "v1.34.3", "v1.34.3+k3s", "v1.34.3+k3s1\n"} {
		s := k3s
		s.Version = version
		reject(s)
	}
	for _, field := range []func(*ClusterSpec) *string{
		func(s *ClusterSpec) *string { return &s.PublicKey },
		func(s *ClusterSpec) *string { return &s.Identity },
		func(s *ClusterSpec) *string { return &s.KnownHosts },
	} {
		s := managed
		*field(&s) = k3s.Identity
		reject(s)
		s = k3s
		for _, path := range []string{"", "relative", "-----BEGIN PRIVATE KEY-----", k3s.Identity + "%h", filepath.Join(t.TempDir(), "y0_sensitive")} {
			*field(&s) = path
			reject(s)
		}
	}
}

func TestOfflineClusterSteps(t *testing.T) {
	const a, b, d = "ru-central1-a", "ru-central1-b", "ru-central1-d"
	for _, mode := range []string{"managed", "k3s"} {
		s := offlineClusterSpec(t, mode)
		s.Workers = 4
		for _, ha := range []bool{false, true} {
			s.HA = ha
			want := []ClusterStep{{"network", "network", ""}, {"subnet-0", "subnet", d}}
			if ha {
				want = append(want, ClusterStep{"subnet-1", "subnet", a}, ClusterStep{"subnet-2", "subnet", b})
			}
			want = append(want, ClusterStep{"firewall", "firewall", ""})
			switch {
			case mode == "managed":
				for _, key := range strings.Fields("cluster-sa node-sa cluster-role public-role pull-role cluster workers") {
					want = append(want, ClusterStep{key, key, ""})
				}
			case ha:
				want = append(want, ClusterStep{"server-0", "server", d}, ClusterStep{"server-1", "server", a}, ClusterStep{"server-2", "server", b},
					ClusterStep{"agent-0", "agent", d}, ClusterStep{"agent-1", "agent", a}, ClusterStep{"agent-2", "agent", b}, ClusterStep{"agent-3", "agent", d})
			default:
				want = append(want, ClusterStep{"server-0", "server", d}, ClusterStep{"agent-0", "agent", d},
					ClusterStep{"agent-1", "agent", d}, ClusterStep{"agent-2", "agent", d}, ClusterStep{"agent-3", "agent", d})
			}
			if got := s.Steps(); !slices.Equal(got, want) {
				t.Errorf("%s HA=%t: got %v, want %v", mode, ha, got, want)
			}
		}
	}
}

func TestOfflineClusterEstimate(t *testing.T) {
	for _, tc := range []struct {
		mode    string
		workers int
		ha      bool
		total   string
	}{
		{"managed", 1, false, "8995.82"},
		{"managed", 3, true, "26602.72"},
		{"k3s", 1, false, "7094.90"},
		{"k3s", 3, true, "21284.70"},
	} {
		s := offlineClusterSpec(t, tc.mode)
		s.Workers, s.HA = tc.workers, tc.ha
		got := s.Estimate()
		for _, text := range []string{tc.total + " RUB/month", "730h", "2026-12-13", "compute/pricing.md", "vpc/pricing.md", "Excludes"} {
			if !strings.Contains(got, text) {
				t.Errorf("missing %q in %s", text, got)
			}
		}
		if strings.Contains(got, "managed-kubernetes/pricing.md") != (s.Mode == "managed") {
			t.Errorf("incorrect control plane pricing source: %s", got)
		}
		s.Name, s.Zone = "other", "ru-central1-a"
		if got != s.Estimate() || strings.Contains(got, s.Folder) {
			t.Error("estimate depended on cluster identifiers or location within Russia")
		}
	}
}
