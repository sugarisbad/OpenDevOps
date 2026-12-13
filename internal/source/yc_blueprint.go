package source

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	ycPodCIDR     = "10.96.0.0/16"
	ycServiceCIDR = "10.112.0.0/16"
	ycDiskBytes   = "42949672960" // 40 GiB; REST encodes int64 fields as strings.
)

var ycOwnerSuffix = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ycCollection is also used to address individual resources after creation.
// Folder IAM updates are actions, not independently addressable resources.
func ycCollection(kind string) string {
	switch kind {
	case "network":
		return "https://vpc.api.cloud.yandex.net/vpc/v1/networks"
	case "subnet":
		return "https://vpc.api.cloud.yandex.net/vpc/v1/subnets"
	case "firewall":
		return "https://vpc.api.cloud.yandex.net/vpc/v1/securityGroups"
	case "cluster-sa", "node-sa":
		return "https://iam.api.cloud.yandex.net/iam/v1/serviceAccounts"
	case "cluster":
		return "https://mks.api.cloud.yandex.net/managed-kubernetes/v1/clusters"
	case "workers":
		return "https://mks.api.cloud.yandex.net/managed-kubernetes/v1/nodeGroups"
	case "server", "agent":
		return "https://compute.api.cloud.yandex.net/compute/v1/instances"
	default:
		return ""
	}
}

// ycCreate constructs a single request using only IDs from completed steps.
func ycCreate(s ClusterSpec, step ClusterStep, have ClusterResources, imageID, publicKey, owner string) (string, map[string]any, error) {
	if !ycOwnerSuffix.MatchString(owner) || !slices.Contains(s.Steps(), step) {
		return "", nil, errors.New("invalid Yandex Cloud stack or step")
	}
	if account, role := ycRole(step.Kind); role != "" {
		id := have[account].ID
		if id == "" || have["cluster-sa"].ID == have["node-sa"].ID {
			return "", nil, errors.New("missing distinct managed Kubernetes service account")
		}
		delta := ycDelta{Action: "ADD", AccessBinding: ycGrant(role, id)}
		endpoint := ycFolders + s.Folder + ":updateAccessBindings"
		return endpoint, map[string]any{"accessBindingDeltas": []ycDelta{delta}}, nil
	}
	labels := map[string]string{"opendevops": owner}
	body := map[string]any{
		"name":   s.Name + "-" + step.Key + "-" + owner,
		"labels": labels,
	}
	// Node groups belong to a cluster rather than directly to a folder.
	if step.Kind != "workers" {
		body["folderId"] = s.Folder
	}
	switch step.Kind {
	case "network", "cluster-sa", "node-sa":
		// Common fields only.
	case "subnet", "firewall":
		if have["network"].ID == "" {
			return "", nil, errors.New("missing Yandex Cloud network")
		}
		body["networkId"] = have["network"].ID
		if step.Kind == "subnet" {
			body["zoneId"] = step.Zone
			body["v4CidrBlocks"] = []string{fmt.Sprintf("10.128.%d.0/24", slices.Index(s.zones(), step.Zone))}
		} else {
			body["ruleSpecs"] = ycFirewallRules(s, labels)
		}
	case "cluster", "workers":
		if err := ycManagedSpec(body, s, step.Kind, have); err != nil {
			return "", nil, err
		}
	case "server", "agent":
		localSubnet := have[fmt.Sprintf("subnet-%d", slices.Index(s.zones(), step.Zone))].ID
		if localSubnet == "" || have["firewall"].ID == "" {
			return "", nil, errors.New("missing K3s subnet or firewall")
		}
		publicKey = strings.TrimSpace(publicKey)
		if imageID == "" || publicKey == "" || strings.ContainsAny(publicKey, "\r\n") {
			return "", nil, errors.New("expected an Ubuntu image and one SSH public key")
		}
		nic := ycPublicInterface(have["firewall"].ID)
		nic.SubnetID = localSubnet
		body["zoneId"] = step.Zone
		body["platformId"] = "standard-v3"
		body["resourcesSpec"] = ycNodeResources()
		body["metadata"] = map[string]string{"ssh-keys": "ubuntu:" + publicKey}
		body["bootDiskSpec"] = map[string]any{
			"autoDelete": true,
			"diskSpec":   map[string]string{"typeId": "network-ssd", "size": ycDiskBytes, "imageId": imageID},
		}
		body["networkInterfaceSpecs"] = []ycNetworkInterface{nic}
	default:
		return "", nil, errors.New("unsupported Yandex Cloud step")
	}
	return ycCollection(step.Kind), body, nil
}

func ycManagedSpec(body map[string]any, s ClusterSpec, kind string, have ClusterResources) error {
	firewall := have["firewall"].ID
	if firewall == "" {
		return errors.New("missing managed Kubernetes firewall")
	}
	var ids []string
	var locations []map[string]string
	for i, zone := range s.zones() {
		id := have[fmt.Sprintf("subnet-%d", i)].ID
		if id == "" {
			return errors.New("missing managed Kubernetes subnet")
		}
		ids = append(ids, id)
		location := map[string]string{"zoneId": zone}
		// Workers specify subnets on their network interface instead.
		if kind == "cluster" {
			location["subnetId"] = id
		}
		locations = append(locations, location)
	}
	if kind == "cluster" {
		clusterSA, nodeSA := have["cluster-sa"].ID, have["node-sa"].ID
		if have["network"].ID == "" || clusterSA == "" || nodeSA == "" || nodeSA == clusterSA {
			return errors.New("missing network or distinct managed Kubernetes service accounts")
		}
		body["networkId"] = have["network"].ID
		body["serviceAccountId"] = clusterSA
		body["nodeServiceAccountId"] = nodeSA
		body["releaseChannel"] = "REGULAR"
		body["masterSpec"] = map[string]any{
			"version":               s.Version,
			"locations":             locations,
			"etcdClusterSize":       strconv.Itoa(len(locations)),
			"externalV4AddressSpec": map[string]any{},
			"securityGroupIds":      []string{firewall},
		}
		body["ipAllocationPolicy"] = map[string]any{
			"clusterIpv4CidrBlocks": []string{ycPodCIDR},
			"serviceIpv4CidrBlock":  ycServiceCIDR,
		}
		return nil
	}
	if have["cluster"].ID == "" {
		return errors.New("missing managed Kubernetes cluster")
	}
	body["clusterId"] = have["cluster"].ID
	body["version"] = s.Version
	body["allocationPolicy"] = map[string]any{"locations": locations}
	body["scalePolicy"] = map[string]any{"fixedScale": map[string]string{"size": strconv.Itoa(s.Workers)}}
	body["nodeLabels"] = body["labels"]
	nic := ycPublicInterface(firewall)
	nic.SubnetIDs = ids
	body["nodeTemplate"] = map[string]any{
		"labels":                body["labels"],
		"platformId":            "standard-v3",
		"resourcesSpec":         ycNodeResources(),
		"bootDiskSpec":          map[string]string{"diskTypeId": "network-ssd", "diskSize": ycDiskBytes},
		"networkInterfaceSpecs": []ycNetworkInterface{nic},
	}
	return nil
}

func ycNodeResources() map[string]string {
	return map[string]string{"cores": "2", "memory": "4294967296", "coreFraction": "100"}
}

// Compute instances use a single subnet, while MKS node templates list one
// subnet per allocation zone. The two APIs otherwise use the same NAT spec.
type ycNetworkInterface struct {
	SubnetID             string                       `json:"subnetId,omitempty"`
	SubnetIDs            []string                     `json:"subnetIds,omitempty"`
	SecurityGroupIDs     []string                     `json:"securityGroupIds"`
	PrimaryV4AddressSpec map[string]map[string]string `json:"primaryV4AddressSpec"`
}

func ycPublicInterface(firewall string) ycNetworkInterface {
	return ycNetworkInterface{
		SecurityGroupIDs:     []string{firewall},
		PrimaryV4AddressSpec: map[string]map[string]string{"oneToOneNatSpec": {"ipVersion": "IPV4"}},
	}
}

type ycFirewallRule struct {
	Direction        string              `json:"direction"`
	Labels           map[string]string   `json:"labels"`
	ProtocolName     string              `json:"protocolName,omitempty"`
	Ports            map[string]string   `json:"ports,omitempty"`
	PredefinedTarget string              `json:"predefinedTarget,omitempty"`
	CIDRBlocks       map[string][]string `json:"cidrBlocks,omitempty"`
}

func ycFirewallRules(s ClusterSpec, labels map[string]string) []ycFirewallRule {
	cidrs := func(blocks ...string) map[string][]string {
		return map[string][]string{"v4CidrBlocks": blocks}
	}
	ports := func(from, to string) map[string]string {
		return map[string]string{"fromPort": from, "toPort": to}
	}
	admin := func(port string) ycFirewallRule {
		return ycFirewallRule{Direction: "INGRESS", ProtocolName: "TCP", Ports: ports(port, port), CIDRBlocks: cidrs(s.AdminCIDR)}
	}
	// Unspecified protocol and ports mean any protocol and any port in VPC.
	rules := []ycFirewallRule{
		{Direction: "EGRESS", CIDRBlocks: cidrs("0.0.0.0/0")},
		admin("22"), admin("6443"),
	}
	if s.Mode == "managed" {
		rules = append(rules, admin("443"),
			ycFirewallRule{Direction: "INGRESS", PredefinedTarget: "self_security_group"},
			ycFirewallRule{Direction: "INGRESS", PredefinedTarget: "loadbalancer_healthchecks", ProtocolName: "TCP", Ports: ports("0", "65535")},
			ycFirewallRule{Direction: "INGRESS", ProtocolName: "ICMP", CIDRBlocks: cidrs("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")},
			ycFirewallRule{Direction: "INGRESS", CIDRBlocks: cidrs(ycPodCIDR, ycServiceCIDR)},
		)
	} else {
		// K3s supervisor, kubelet metrics, Flannel VXLAN and (HA only) etcd.
		peer := func(protocol, from, to string) ycFirewallRule {
			return ycFirewallRule{Direction: "INGRESS", PredefinedTarget: "self_security_group", ProtocolName: protocol, Ports: ports(from, to)}
		}
		rules = append(rules, peer("TCP", "6443", "6443"), peer("TCP", "10250", "10250"), peer("UDP", "8472", "8472"))
		if s.HA {
			rules = append(rules, peer("TCP", "2379", "2380"))
		}
	}
	for i := range rules {
		rules[i].Labels = labels
	}
	return rules
}
