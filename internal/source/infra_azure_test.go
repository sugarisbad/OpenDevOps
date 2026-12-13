package source

import (
	"fmt"
	"strings"
	"testing"
)

func TestInfraAzure(t *testing.T) {
	s := InfraSpec{
		Cloud: "azure", Account: "00000000-0000-0000-0000-000000000123", Region: "eastus2",
		Name: "lab", AdminCIDR: "203.0.113.7/32", Version: "1.35",
	}
	for _, mode := range []string{"managed", "k3s"} {
		s.Mode = mode
		if mode == "k3s" {
			s.Version = "v1.35.1+k3s1"
		}
		for _, workers := range []int{1, 12} {
			s.Workers = workers
			t.Run(fmt.Sprintf("%s/%d", mode, workers), func(t *testing.T) {
				tf := strings.Join(strings.Fields(infraAzure(s)), " ")
				require := func(parts ...string) {
					t.Helper()
					for _, part := range parts {
						if !strings.Contains(tf, part) {
							t.Errorf("missing %q", part)
						}
					}
				}
				require(`source = "hashicorp/azurerm" version = "= 5.16.0"`,
					`subscription_id = "`+s.Account+`"`, `location = "eastus2"`,
					`virtual_network_name = azurerm_virtual_network.cluster.name`)
				for _, bad := range []string{"0.0.0.0/0", "private_key", "kube_config", `data "external"`, "provisioner", "custom_data"} {
					if strings.Contains(tf, bad) {
						t.Errorf("unexpected %q", bad)
					}
				}
				if mode == "managed" {
					require(`scope = azurerm_subnet.nodes.id role_definition_name = "Network Contributor"`,
						`depends_on = [azurerm_role_assignment.nodes]`,
						`identity_ids = [azurerm_user_assigned_identity.aks.id]`,
						`authorized_ip_ranges = ["203.0.113.7/32"]`,
						`kubernetes_version = "1.35"`, `orchestrator_version = "1.35"`,
						fmt.Sprintf(`node_count = %d auto_scaling_enabled = false`, workers),
						`vnet_subnet_id = azurerm_subnet.nodes.id`,
						`outbound_type = "loadBalancer"`, `managed_outbound_ip_count = 1`)
					if strings.Contains(tf, `variable "`) || strings.Count(tf, `resource "azurerm_role_assignment"`) != 1 {
						t.Error("unexpected AKS input or role assignment")
					}
					return
				}
				require(`variable "ssh_public_key" { type = string nullable = false validation {`,
					`admin_username = "ubuntu" disable_password_authentication = true`,
					`public_key = trimspace(var.ssh_public_key)`, `offer = "ubuntu-24_04-lts" sku = "server"`,
					`admin_cidr = "203.0.113.7/32"`,
					`destination_port_range = "22" source_address_prefix = local.admin_cidr`,
					`destination_port_range = "6443" source_address_prefixes = [local.admin_cidr, local.node_cidr] destination_address_prefix = local.node_ips[0]`,
					`destination_port_range = "10250" source_address_prefix = local.node_cidr`,
					`destination_port_range = "8472" source_address_prefix = local.node_cidr`,
					`direction = "Inbound" access = "Deny" protocol = "*"`,
					`depends_on = [azurerm_subnet_network_security_group_association.nodes]`,
					`public_ip_address_id = azurerm_public_ip.node[count.index].id`,
					fmt.Sprintf(`node_names = concat( ["${local.name}-server"], [for i in range(%d) : "${local.name}-worker-${i + 1}"] )`, workers),
					`output "k3s_nodes" { value = tolist([for node in azurerm_linux_virtual_machine.node : { public_ip = node.public_ip_address private_ip = node.private_ip_address }]) }`)
				if strings.Count(tf, `access = "Allow"`) != 4 || strings.Count(tf, `count = length(local.node_names)`) != 3 ||
					strings.Count(tf, `variable "`) != 1 || strings.Count(tf, `output "`) != 1 {
					t.Error("unexpected K3s ingress, resource counts, inputs or outputs")
				}
			})
		}
	}
}
