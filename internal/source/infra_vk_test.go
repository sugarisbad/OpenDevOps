package source

import (
	"strings"
	"testing"
)

func TestInfraVK(t *testing.T) {
	s := InfraSpec{
		Cloud: "vk", Account: "0123456789abcdef0123456789abcdef", Region: "RegionOne",
		Name: "demo-vk", AdminCIDR: "8.8.4.4/32", Workers: 12,
	}
	for _, mode := range []string{"managed", "k3s"} {
		t.Run(mode, func(t *testing.T) {
			spec := s
			spec.Mode, spec.Version = mode, "1.34"
			if mode == "k3s" {
				spec.Version = "v1.34.3+k3s1"
			}
			tf := infraVK(spec)
			if tf != infraVK(spec) {
				t.Fatal("VK project generation is not deterministic")
			}
			hcl := strings.Join(strings.Fields(tf), " ")
			want := []string{
				`source = "vk-cs/vkcs" version = "0.19.1"`,
				`project_id = "` + s.Account + `" region = "` + s.Region + `"`,
				`name = "demo-vk" admin_cidr = "8.8.4.4/32"`,
				`external_network_id = data.vkcs_networking_network.external.id`,
				`router_id = vkcs_networking_router.cluster.id subnet_id = vkcs_networking_subnet.cluster.id`,
				`depends_on = [vkcs_networking_router_interface.cluster`,
			}
			unwanted := []string{"%!", "0.0.0.0/0", "provisioner", `data "external"`, "private_key", "k8s_config", "password"}
			if mode == "managed" {
				want = append(want,
					`minor = "1.34"`, `startswith(v, "v${local.minor}.")`,
					`version = "v${local.minor}.${max(local.patches...)}"`,
					`public_ip = true loadbalancer_allowed_cidrs = [local.admin_cidr]`,
					`resource "vkcs_kubernetes_node_group_v2"`, `cluster_id = vkcs_kubernetes_cluster_v2.cluster.id`,
					`scale_type = "fixed_scale" fixed_scale_node_count = 12`,
				)
				unwanted = append(unwanted, "ssh_public_key", "k3s_nodes")
			} else {
				want = append(want,
					`variable "ssh_public_key"`, `public_key = trimspace(var.ssh_public_key)`,
					`key_pair = vkcs_compute_keypair.nodes.name`, `uuid = var.ubuntu_image_id`,
					`ssh = { port = 22, group = vkcs_networking_secgroup.nodes.id }`,
					`api = { port = 6443, group = vkcs_networking_secgroup.server.id }`,
					`remote_ip_prefix = local.admin_cidr`, `remote_group_id = vkcs_networking_secgroup.nodes.id`,
					`full_security_groups_control = true`, `count = 13 name = count.index == 0 ? "${local.name}-server"`,
					`port = vkcs_networking_port.node[count.index].id`, `port_id = vkcs_networking_port.node[count.index].id`,
					`output "k3s_nodes"`, `for i, port in vkcs_networking_port.node : { public_ip = vkcs_networking_floatingip.node[i].address private_ip = one(port.all_fixed_ips) }`,
				)
				unwanted = append(unwanted, "vkcs_kubernetes_", "user_data")
			}
			for _, text := range want {
				if !strings.Contains(hcl, text) {
					t.Errorf("missing %q", text)
				}
			}
			for _, text := range unwanted {
				if strings.Contains(hcl, text) {
					t.Errorf("unexpected %q", text)
				}
			}
		})
	}
}
