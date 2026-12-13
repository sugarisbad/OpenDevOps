package source

import "fmt"

func infraSelectel(s InfraSpec) string {
	main := fmt.Sprintf(infraSelectelNetwork, s.Account, s.Region, s.Name, s.Workers, s.Mode == "k3s")
	if s.Mode == "managed" {
		return main + fmt.Sprintf(infraSelectelManaged, s.Version, s.AdminCIDR)
	}
	return main + fmt.Sprintf(infraSelectelK3s, s.AdminCIDR)
}

const infraSelectelNetwork = `terraform {
  required_version = ">= 1.3.0"
  required_providers {
    selectel = {
      source  = "selectel/selectel"
      version = "9.10.1"
    }
    openstack = {
      source  = "terraform-provider-openstack/openstack"
      version = "3.5.1"
    }
  }
}

locals {
  project_id = %q
  region     = %q
  name       = %q
  workers    = %d
  auth_url   = "https://cloud.api.selcloud.ru/identity/v3/"
}

# Set OS_DOMAIN_NAME, OS_USERNAME and OS_PASSWORD even for terraform validate.
provider "selectel" {
  auth_url    = local.auth_url
  auth_region = local.region
}

provider "openstack" {
  auth_url  = local.auth_url
  tenant_id = local.project_id
  region    = local.region
}

variable "availability_zone" {
  type        = string
  description = "Selectel pool segment in the chosen region, e.g. ru-7a in ru-7."
}

data "openstack_networking_network_v2" "external" {
  name     = "external-network"
  external = true
}

resource "openstack_networking_network_v2" "cluster" {
  name                  = local.name
  port_security_enabled = true
}

resource "openstack_networking_subnet_v2" "nodes" {
  name        = local.name
  network_id  = openstack_networking_network_v2.cluster.id
  cidr        = "10.222.0.0/16"
  ip_version  = 4
  enable_dhcp = %t
}

resource "openstack_networking_router_v2" "cluster" {
  name                = local.name
  external_network_id = data.openstack_networking_network_v2.external.id
}

resource "openstack_networking_router_interface_v2" "nodes" {
  router_id = openstack_networking_router_v2.cluster.id
  subnet_id = openstack_networking_subnet_v2.nodes.id
}
`

const infraSelectelManaged = `
variable "volume_type" {
  type        = string
  description = "Network disk type available in the worker pool segment, e.g. fast.ru-7a."
}

data "selectel_mks_kube_versions_v1" "supported" {
  project_id = local.project_id
  region     = local.region
}

locals {
  minor = %q
  # The API needs a full release. Compare patch numbers, not version strings.
  patches = {
    for version in data.selectel_mks_kube_versions_v1.supported.versions :
    split(".", version)[2] => version if startswith(trimprefix(version, "v"), "${local.minor}.")
  }
}

# The pinned provider has no API allowlist. Connect an operator-managed VPN to
# this network, allow VPN ingress only from %s and route 10.222.0.0/16
# over it before using the kubeconfig downloaded from the Selectel console.
resource "selectel_mks_cluster_v1" "cluster" {
  depends_on                        = [openstack_networking_router_interface_v2.nodes]
  name                              = local.name
  project_id                        = local.project_id
  region                            = local.region
  cluster_type                      = "HIGH_AVAILABILITY"
  kube_version                      = local.patches[max(keys(local.patches)...)]
  network_id                        = openstack_networking_network_v2.cluster.id
  subnet_id                         = openstack_networking_subnet_v2.nodes.id
  private_kube_api                  = true
  enable_autorepair                 = local.workers > 1
  enable_patch_version_auto_upgrade = local.workers > 1

  lifecycle {
    precondition {
      condition     = length(local.patches) > 0
      error_message = "Kubernetes ${local.minor} is unavailable in ${local.region}."
    }
  }
}

resource "selectel_mks_nodegroup_v1" "workers" {
  cluster_id                   = selectel_mks_cluster_v1.cluster.id
  project_id                   = local.project_id
  region                       = local.region
  availability_zone            = var.availability_zone
  nodes_count                  = local.workers
  cpus                         = 2
  ram_mb                       = 4096
  volume_gb                    = 32
  volume_type                  = var.volume_type
  install_nvidia_device_plugin = false
}
`

const infraSelectelK3s = `
variable "ubuntu_image_id" {
  type        = string
  description = "Regional Ubuntu 24.04 LTS amd64 cloud image ID with cloud-init and config drive support."
}

variable "flavor_id" {
  type        = string
  description = "Regional x86_64 flavor ID with at least 2 vCPUs, 4 GiB RAM and a 32 GiB local boot disk."
}

variable "ssh_public_key" {
  type        = string
  nullable    = false
  description = "One OpenSSH public key for the ubuntu login on all nodes."
  validation {
    condition     = can(regex("^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(256|384|521)) [A-Za-z0-9+/]+=*( [^\r\n]*)?$", trimspace(var.ssh_public_key)))
    error_message = "Supply a single OpenSSH public key."
  }
}

locals {
  admin_cidr = %q
  node_count = local.workers + 1
}

# New Selectel groups allow outbound traffic. Do not attach the project's
# default group: it would also allow unrestricted inbound traffic.
resource "openstack_networking_secgroup_v2" "nodes" {
  name = "${local.name}-nodes"
}

resource "openstack_networking_secgroup_v2" "server" {
  name = "${local.name}-server"
}

resource "openstack_networking_secgroup_rule_v2" "admin" {
  for_each = {
    ssh = { port = 22, group = openstack_networking_secgroup_v2.nodes.id }
    api = { port = 6443, group = openstack_networking_secgroup_v2.server.id }
  }
  security_group_id = each.value.group
  direction         = "ingress"
  ethertype         = "IPv4"
  protocol          = "tcp"
  port_range_min    = each.value.port
  port_range_max    = each.value.port
  remote_ip_prefix  = local.admin_cidr
}

resource "openstack_networking_secgroup_rule_v2" "internal" {
  for_each = {
    api     = { protocol = "tcp", port = 6443, group = openstack_networking_secgroup_v2.server.id }
    kubelet = { protocol = "tcp", port = 10250, group = openstack_networking_secgroup_v2.nodes.id }
    vxlan   = { protocol = "udp", port = 8472, group = openstack_networking_secgroup_v2.nodes.id }
  }
  security_group_id = each.value.group
  direction         = "ingress"
  ethertype         = "IPv4"
  protocol          = each.value.protocol
  port_range_min    = each.value.port
  port_range_max    = each.value.port
  remote_group_id   = openstack_networking_secgroup_v2.nodes.id
}

resource "openstack_networking_port_v2" "node" {
  count                 = local.node_count
  network_id            = openstack_networking_network_v2.cluster.id
  port_security_enabled = true
  security_group_ids = count.index == 0 ? [
    openstack_networking_secgroup_v2.nodes.id,
    openstack_networking_secgroup_v2.server.id
  ] : [openstack_networking_secgroup_v2.nodes.id]

  fixed_ip {
    subnet_id = openstack_networking_subnet_v2.nodes.id
  }

  lifecycle {
    postcondition {
      condition     = toset(self.all_security_group_ids) == toset(self.security_group_ids)
      error_message = "The effective port security groups differ from the requested groups."
    }
  }
}

resource "openstack_compute_instance_v2" "node" {
  depends_on        = [openstack_networking_router_interface_v2.nodes]
  count             = local.node_count
  name              = count.index == 0 ? "${local.name}-server" : "${local.name}-worker-${count.index}"
  availability_zone = var.availability_zone
  image_id          = var.ubuntu_image_id
  flavor_id         = var.flavor_id
  config_drive      = true
  user_data = "#cloud-config\n${yamlencode({
    ssh_pwauth   = false
    disable_root = true
    users = [{
      name                = "ubuntu"
      shell               = "/bin/bash"
      lock_passwd         = true
      sudo                = "ALL=(ALL) NOPASSWD:ALL"
      ssh_authorized_keys = [trimspace(var.ssh_public_key)]
    }]
  })}"

  network {
    port = openstack_networking_port_v2.node[count.index].id
  }
}

resource "selectel_vpc_floatingip_v2" "node" {
  count      = local.node_count
  project_id = local.project_id
  region     = local.region
}

resource "selectel_vpc_floatingip_associate_v2" "node" {
  depends_on  = [openstack_compute_instance_v2.node]
  count       = local.node_count
  project_id  = local.project_id
  region      = local.region
  floating_ip = selectel_vpc_floatingip_v2.node[count.index].floating_ip_address
  port_id     = openstack_networking_port_v2.node[count.index].id
}

output "k3s_nodes" {
  description = "SSH as ubuntu. Index zero is the server; workers follow in numeric order."
  value = [for i, association in selectel_vpc_floatingip_associate_v2.node : {
    public_ip  = association.floating_ip
    private_ip = one(openstack_networking_port_v2.node[i].all_fixed_ips)
  }]
}
`
