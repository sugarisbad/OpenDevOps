package source

import (
	"strings"
	"testing"
)

func TestInfraSelectel(t *testing.T) {
	s := InfraSpec{
		Cloud: "selectel", Account: "0123456789abcdef0123456789abcdef", Region: "ru-9",
		Name: "sel-lab", AdminCIDR: "203.0.113.9/32", Mode: "managed", Workers: 1, Version: "1.34",
	}
	managed := strings.Join(strings.Fields(infraSelectel(s)), " ")
	s.Mode, s.Workers, s.Version = "k3s", 12, "v1.34.3+k3s1"
	k3s := strings.Join(strings.Fields(infraSelectel(s)), " ")
	for mode, tf := range map[string]string{"managed": managed, "k3s": k3s} {
		for _, want := range []string{
			`source = "selectel/selectel" version = "9.10.1"`,
			`source = "terraform-provider-openstack/openstack" version = "3.5.1"`,
			`project_id = "` + s.Account + `" region = "ru-9"`,
			`tenant_id = local.project_id region = local.region`,
			`external_network_id = data.openstack_networking_network_v2.external.id`,
			`router_id = openstack_networking_router_v2.cluster.id subnet_id = openstack_networking_subnet_v2.nodes.id`,
			`depends_on = [openstack_networking_router_interface_v2.nodes]`,
		} {
			if !strings.Contains(tf, want) {
				t.Errorf("%s missing %q", mode, want)
			}
		}
		for _, forbidden := range []string{"0.0.0.0/0", "private_key", "password =", `data "external"`, "selectel_mks_kubeconfig"} {
			if strings.Contains(tf, forbidden) {
				t.Errorf("%s contains %q", mode, forbidden)
			}
		}
	}
	for _, want := range []string{
		`enable_dhcp = false`, `private_kube_api = true`, "VPN ingress only from " + s.AdminCIDR,
		`minor = "1.34"`, `startswith(trimprefix(version, "v"), "${local.minor}.")`,
		`kube_version = local.patches[max(keys(local.patches)...)]`, `length(local.patches) > 0`,
		`workers = 1 `, `enable_autorepair = local.workers > 1`, `enable_patch_version_auto_upgrade = local.workers > 1`,
		`cluster_id = selectel_mks_cluster_v1.cluster.id`, `nodes_count = local.workers`,
	} {
		if !strings.Contains(managed, want) {
			t.Errorf("managed missing %q", want)
		}
	}
	if strings.Contains(managed, "floatingip") || strings.Contains(managed, "ssh_public_key") || strings.Contains(k3s, "selectel_mks_") {
		t.Error("mixed managed and K3s resources")
	}
	for _, want := range []string{
		`workers = 12 `, `node_count = local.workers + 1`, `count = local.node_count name = count.index == 0 ? "${local.name}-server"`,
		`admin_cidr = "` + s.AdminCIDR + `"`, `remote_ip_prefix = local.admin_cidr`,
		`ssh = { port = 22, group = openstack_networking_secgroup_v2.nodes.id }`,
		`api = { port = 6443, group = openstack_networking_secgroup_v2.server.id }`,
		`remote_group_id = openstack_networking_secgroup_v2.nodes.id`, `protocol = "udp", port = 8472`,
		`security_group_ids = count.index == 0 ? [ openstack_networking_secgroup_v2.nodes.id, openstack_networking_secgroup_v2.server.id ] : [openstack_networking_secgroup_v2.nodes.id]`,
		`name = "ubuntu"`, `ssh_authorized_keys = [trimspace(var.ssh_public_key)]`,
		`port = openstack_networking_port_v2.node[count.index].id`, `port_id = openstack_networking_port_v2.node[count.index].id`,
		`output "k3s_nodes"`, `for i, association in selectel_vpc_floatingip_associate_v2.node : { public_ip = association.floating_ip private_ip = one(openstack_networking_port_v2.node[i].all_fixed_ips) }`,
	} {
		if !strings.Contains(k3s, want) {
			t.Errorf("K3s missing %q", want)
		}
	}
}
