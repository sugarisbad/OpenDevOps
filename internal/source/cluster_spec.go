package source

import (
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	clusterZones   = []string{"ru-central1-a", "ru-central1-b", "ru-central1-d"}
	clusterName    = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,22}[a-z0-9])?$`)
	managedVersion = regexp.MustCompile(`^1\.[1-9][0-9]$`)
	k3sVersion     = regexp.MustCompile(`^v1\.[1-9][0-9]\.(0|[1-9][0-9]?)\+k3s[1-9][0-9]?$`)
)

// Validate checks local answers without resolving tools, files or cloud resources.
func (s ClusterSpec) Validate() error {
	scope := CloudScope{Account: s.Profile, Location: s.Folder}
	if err := scope.Validate("yandex"); err != nil {
		return err
	}
	if !clusterName.MatchString(s.Name) || inventoryCredential.MatchString(s.Name) {
		return errors.New("expected a cluster name of 1-24 lowercase letters, digits or hyphens, starting with a letter and ending with a letter or digit")
	}
	if len(s.zones()) == 0 {
		return errors.New("expected zone ru-central1-a, ru-central1-b or ru-central1-d")
	}
	if s.Workers < 1 || s.Workers > 12 || (s.HA && s.Workers < 3) {
		return errors.New("expected 1-12 workers, at least 3 for HA")
	}
	admin, err := netip.ParsePrefix(s.AdminCIDR)
	if err != nil || admin.Bits() != 32 || !bootstrapPublicIP(admin.Addr().String()) ||
		netip.MustParsePrefix("100.64.0.0/10").Contains(admin.Addr()) {
		return errors.New("expected a single public IPv4 admin address with /32")
	}
	switch s.Mode {
	case "managed":
		if !managedVersion.MatchString(s.Version) {
			return errors.New("expected a managed Kubernetes version such as 1.34")
		}
		if s.PublicKey != "" || s.Identity != "" || s.KnownHosts != "" {
			return errors.New("SSH paths are only supported for K3s")
		}
	case "k3s":
		if !k3sVersion.MatchString(s.Version) {
			return errors.New("expected a pinned K3s version such as v1.34.3+k3s1")
		}
		for _, path := range []string{s.PublicKey, s.Identity, s.KnownHosts} {
			if !filepath.IsAbs(path) || !validSSHPath(path) {
				return errors.New("K3s requires absolute local public key, identity and known_hosts file paths")
			}
			for part := range strings.SplitSeq(filepath.ToSlash(path), "/") {
				if inventoryCredential.MatchString(part) {
					return errors.New("expected SSH file paths, not credentials")
				}
			}
		}
	default:
		return errors.New("expected cluster mode managed or k3s")
	}
	return nil
}

// zones defines the subnet index and control plane host order for the stack.
func (s ClusterSpec) zones() []string {
	start := slices.Index(clusterZones, s.Zone)
	if start < 0 {
		return nil
	}
	if !s.HA {
		return []string{s.Zone}
	}
	return slices.Concat(clusterZones[start:], clusterZones[:start])
}

// Steps returns resources in creation order, or no operations for invalid input.
func (s ClusterSpec) Steps() []ClusterStep {
	if s.Validate() != nil {
		return nil
	}
	zones := s.zones()
	var steps []ClusterStep
	add := func(kind string) {
		steps = append(steps, ClusterStep{Key: kind, Kind: kind})
	}
	addZoned := func(kind string, count int) {
		for i := range count {
			zone := zones[i%len(zones)]
			steps = append(steps, ClusterStep{Key: fmt.Sprintf("%s-%d", kind, i), Kind: kind, Zone: zone})
		}
	}
	add("network")
	addZoned("subnet", len(zones))
	add("firewall")
	if s.Mode == "managed" {
		for _, kind := range []string{"cluster-sa", "node-sa", "cluster-role", "public-role", "pull-role", "cluster", "workers"} {
			add(kind)
		}
	} else {
		addZoned("server", len(zones))
		addZoned("agent", s.Workers)
	}
	return steps
}
