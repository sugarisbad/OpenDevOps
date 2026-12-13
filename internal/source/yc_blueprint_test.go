package source

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const blueprintOwner = "abcdef0123456789"

func blueprintSpec(t *testing.T, mode string, ha bool) ClusterSpec {
	t.Helper()
	s := ClusterSpec{
		Profile: "default", Folder: testFolder, Name: "demo", Mode: mode, Workers: 5, HA: ha,
		Zone: "ru-central1-d", Version: "1.34", AdminCIDR: "203.0.113.7/32",
	}
	if mode == "k3s" {
		s.Version = "v1.34.3+k3s1"
		dir := filepath.VolumeName(t.TempDir()) + filepath.FromSlash("/home/operator/")
		s.Identity, s.PublicKey, s.KnownHosts = dir+"id", dir+"id.pub", dir+"known_hosts"
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	return s
}

// Inspect the JSON that the transport sends, with unique IDs available only
// after their create steps. In particular, a subnet ID must match its zone.
func blueprintBodies(t *testing.T, s ClusterSpec) map[string]map[string]any {
	t.Helper()
	have := ClusterResources{}
	bodies := map[string]map[string]any{}
	for _, step := range s.Steps() {
		endpoint, body, err := ycCreate(s, step, have, "image-id", "ssh-ed25519 AAAA\n", blueprintOwner)
		if err != nil {
			t.Fatalf("%s: %v", step.Key, err)
		}
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var wire map[string]any
		if err := json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		bodies[step.Key] = wire
		if strings.HasSuffix(step.Kind, "-role") {
			if ycCollection(step.Kind) != "" || endpoint != "https://resource-manager.api.cloud.yandex.net/resource-manager/v1/folders/"+s.Folder+":updateAccessBindings" {
				t.Fatalf("unexpected IAM endpoint %s", endpoint)
			}
			continue
		}
		if endpoint != ycCollection(step.Kind) || !strings.HasPrefix(endpoint, "https://") || strings.HasSuffix(endpoint, "/") {
			t.Fatalf("%s: invalid collection %s", step.Kind, endpoint)
		}
		if wire["name"] != "demo-"+step.Key+"-"+blueprintOwner || wire["labels"].(map[string]any)["opendevops"] != blueprintOwner {
			t.Fatalf("%s: missing stack ownership", step.Key)
		}
		if step.Kind != "workers" && wire["folderId"] != s.Folder {
			t.Fatalf("%s: missing folder", step.Key)
		}
		have[step.Key] = ClusterResource{ID: step.Key + "-id"}
	}
	return bodies
}

func TestYCBlueprintManaged(t *testing.T) {
	for _, n := range []int{1, 3} {
		s := blueprintSpec(t, "managed", n == 3)
		bodies := blueprintBodies(t, s)
		cluster, group := bodies["cluster"], bodies["workers"]
		master := cluster["masterSpec"].(map[string]any)
		if cluster["serviceAccountId"] != "cluster-sa-id" || cluster["nodeServiceAccountId"] != "node-sa-id" ||
			cluster["networkId"] != "network-id" || master["version"] != s.Version || master["etcdClusterSize"] != strconv.Itoa(n) ||
			master["externalV4AddressSpec"] == nil || !reflect.DeepEqual(master["securityGroupIds"], []any{"firewall-id"}) {
			t.Fatal("incorrect control plane configuration")
		}
		fixed := group["scalePolicy"].(map[string]any)["fixedScale"].(map[string]any)
		if group["clusterId"] != "cluster-id" || group["folderId"] != nil || group["version"] != s.Version || fixed["size"] != "5" {
			t.Fatal("worker count should be the total across all zones of the new cluster")
		}
		node := group["nodeTemplate"].(map[string]any)
		nic := checkBlueprintNode(t, node)
		disk := node["bootDiskSpec"].(map[string]any)
		if disk["diskTypeId"] != "network-ssd" || disk["diskSize"] != "42949672960" || nic["subnetId"] != nil {
			t.Fatal("incorrect MKS node template")
		}
		subnets := nic["subnetIds"].([]any)
		masters := master["locations"].([]any)
		workers := group["allocationPolicy"].(map[string]any)["locations"].([]any)
		if len(masters) != n || len(workers) != n || len(subnets) != n {
			t.Fatal("wrong number of zones")
		}
		var ranges []netip.Prefix
		for i, zone := range []string{"ru-central1-d", "ru-central1-a", "ru-central1-b"}[:n] {
			key := fmt.Sprintf("subnet-%d", i)
			subnet := bodies[key]
			m := masters[i].(map[string]any)
			if subnet["networkId"] != "network-id" || subnet["zoneId"] != zone || m["zoneId"] != zone || m["subnetId"] != key+"-id" ||
				workers[i].(map[string]any)["zoneId"] != zone || subnets[i] != key+"-id" {
				t.Fatalf("wrong subnet or placement in %s", zone)
			}
			block := netip.MustParsePrefix(subnet["v4CidrBlocks"].([]any)[0].(string))
			for _, other := range ranges {
				if other.Overlaps(block) {
					t.Fatal("overlapping subnets")
				}
			}
			ranges = append(ranges, block)
		}
	}
}

func checkBlueprintNode(t *testing.T, node map[string]any) map[string]any {
	t.Helper()
	resources := node["resourcesSpec"].(map[string]any)
	nic := node["networkInterfaceSpecs"].([]any)[0].(map[string]any)
	nat := nic["primaryV4AddressSpec"].(map[string]any)["oneToOneNatSpec"].(map[string]any)
	if resources["cores"] != "2" || resources["memory"] != "4294967296" || nat["ipVersion"] != "IPV4" ||
		!reflect.DeepEqual(nic["securityGroupIds"], []any{"firewall-id"}) {
		t.Fatal("incorrect sizing, NAT or security group")
	}
	return nic
}

func TestYCBlueprintK3s(t *testing.T) {
	s := blueprintSpec(t, "k3s", true)
	bodies := blueprintBodies(t, s)
	for _, step := range s.Steps() {
		if step.Kind != "server" && step.Kind != "agent" {
			continue
		}
		vm := bodies[step.Key]
		nic := checkBlueprintNode(t, vm)
		subnet := strings.TrimSuffix(nic["subnetId"].(string), "-id")
		boot := vm["bootDiskSpec"].(map[string]any)
		disk := boot["diskSpec"].(map[string]any)
		if nic["subnetIds"] != nil || bodies[subnet]["zoneId"] != step.Zone || vm["zoneId"] != step.Zone ||
			boot["autoDelete"] != true || disk["imageId"] != "image-id" || disk["typeId"] != "network-ssd" || disk["size"] != "42949672960" ||
			!reflect.DeepEqual(vm["metadata"], map[string]any{"ssh-keys": "ubuntu:ssh-ed25519 AAAA"}) {
			t.Fatalf("invalid Ubuntu VM request for %s", step.Key)
		}
	}
}

func TestYCBlueprintAdditiveGrants(t *testing.T) {
	bodies := blueprintBodies(t, blueprintSpec(t, "managed", false))
	for _, tc := range []struct{ key, role, account string }{
		{"cluster-role", "k8s.clusters.agent", "cluster-sa-id"},
		{"public-role", "vpc.publicAdmin", "cluster-sa-id"},
		{"pull-role", "container-registry.images.puller", "node-sa-id"},
	} {
		body := bodies[tc.key]
		deltas := body["accessBindingDeltas"].([]any)
		if len(body) != 1 || len(deltas) != 1 {
			t.Fatal("expected exactly one IAM delta")
		}
		delta := deltas[0].(map[string]any)
		binding := delta["accessBinding"].(map[string]any)
		subject := binding["subject"].(map[string]any)
		if delta["action"] != "ADD" || binding["roleId"] != tc.role || subject["type"] != "serviceAccount" || subject["id"] != tc.account {
			t.Fatalf("incorrect grant for %s", tc.key)
		}
	}
}

func TestYCBlueprintFirewall(t *testing.T) {
	for _, mode := range []string{"managed", "k3s"} {
		s := blueprintSpec(t, mode, true)
		firewall := blueprintBodies(t, s)["firewall"]
		admin, health, peers, egress := map[string]bool{}, false, false, false
		for _, raw := range firewall["ruleSpecs"].([]any) {
			r := raw.(map[string]any)
			if r["predefinedTarget"] != nil {
				health = health || r["predefinedTarget"] == "loadbalancer_healthchecks"
				peers = peers || r["predefinedTarget"] == "self_security_group"
				continue
			}
			blocks := r["cidrBlocks"].(map[string]any)["v4CidrBlocks"].([]any)
			if r["direction"] == "EGRESS" {
				egress = reflect.DeepEqual(blocks, []any{"0.0.0.0/0"})
				continue
			}
			for _, block := range blocks {
				if block == s.AdminCIDR {
					ports := r["ports"].(map[string]any)
					if r["protocolName"] != "TCP" || ports["fromPort"] != ports["toPort"] {
						t.Fatal("admin ingress must be individual TCP ports")
					}
					admin[ports["fromPort"].(string)] = true
				} else if !netip.MustParsePrefix(block.(string)).Addr().IsPrivate() {
					t.Fatal("unexpected external ingress")
				}
			}
		}
		if !egress || !peers || !admin["22"] || !admin["6443"] || health != (mode == "managed") || admin["443"] != (mode == "managed") {
			t.Fatalf("incorrect firewall rules for %s", mode)
		}
	}
}

func TestYCBlueprintRejectsInvalidRequests(t *testing.T) {
	s := blueprintSpec(t, "managed", false)
	for _, kind := range []string{"unknown", "cluster-role", "pull-role", "firewall", "workers", "cluster"} {
		if endpoint, body, err := ycCreate(s, ClusterStep{Kind: kind, Key: kind}, nil, "", "", blueprintOwner); err == nil || endpoint != "" || body != nil {
			t.Fatalf("built %s without prerequisites", kind)
		}
	}
	s = blueprintSpec(t, "k3s", false)
	have := ClusterResources{"subnet-0": {ID: "subnet"}, "firewall": {ID: "firewall"}}
	vm := ClusterStep{Key: "server-0", Kind: "server", Zone: s.Zone}
	for _, tc := range []struct{ image, key string }{{"", "ssh-ed25519 AAAA"}, {"image", ""}, {"image", "ssh-ed25519 AAAA\nother:ssh-ed25519 AAAA"}} {
		if _, _, err := ycCreate(s, vm, have, tc.image, tc.key, blueprintOwner); err == nil {
			t.Fatal("accepted missing image or unsafe SSH metadata")
		}
	}
}
