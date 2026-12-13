package source

import "fmt"

// infraVK receives a validated spec. Both modes use Sprut, required by Cloud
// Containers v2, and the same external network for routing and floating IPs.
func infraVK(s InfraSpec) string {
	base := fmt.Sprintf(`terraform {
  required_version = ">= 1.3.0"
  required_providers {
    vkcs = {
      source  = "vk-cs/vkcs"
      version = "0.19.1"
    }
  }
}

provider "vkcs" {
  project_id = "%s"
  region     = "%s"
}

locals {
  name       = "%s"
  admin_cidr = "%s"
}

variable "availability_zone" {
  description = "VK Cloud zone in the selected region, e.g. MS1."
  type        = string
}

variable "node_flavor_id" {
  description = "Flavor UUID for nodes in the selected zone."
  type        = string
}

variable "disk_type" {
  description = "Root volume type available in the selected zone."
  type        = string
  default     = "ceph-ssd"
}

variable "external_network_name" {
  description = "External Sprut network with a floating IP pool."
  type        = string
  default     = "internet"
}

data "vkcs_networking_network" "external" {
  name     = var.external_network_name
  external = true
  sdn      = "sprut"
}

resource "vkcs_networking_network" "cluster" {
  name = "${local.name}-network"
  sdn  = "sprut"
}

resource "vkcs_networking_subnet" "cluster" {
  name        = "${local.name}-subnet"
  sdn         = "sprut"
  network_id  = vkcs_networking_network.cluster.id
  cidr        = "10.128.0.0/24"
  enable_dhcp = true
}

resource "vkcs_networking_router" "cluster" {
  name                = "${local.name}-router"
  sdn                 = "sprut"
  external_network_id = data.vkcs_networking_network.external.id
}

resource "vkcs_networking_router_interface" "cluster" {
  sdn       = "sprut"
  router_id = vkcs_networking_router.cluster.id
  subnet_id = vkcs_networking_subnet.cluster.id
}
`, s.Account, s.Region, s.Name, s.AdminCIDR)
	if s.Mode == "managed" {
		return base + fmt.Sprintf(infraVKManaged, s.Version, s.Workers)
	}
	return base + fmt.Sprintf(infraVKK3s, s.Workers+1)
}

const infraVKManaged = `
variable "master_flavor_id" {
  description = "Control plane flavor UUID supported by Cloud Containers v2 in the selected zone."
  type        = string
}

data "vkcs_kubernetes_versions_v2" "available" {}

locals {
  # VK requires a full vX.Y.Z release. Compare patch numbers numerically.
  minor = "%s"
  patches = [
    for v in data.vkcs_kubernetes_versions_v2.available.k8s_versions : tonumber(split(".", v)[2])
    if startswith(v, "v${local.minor}.") && can(regex("^v[0-9]+[.][0-9]+[.][0-9]+$", v))
  ]
}

resource "vkcs_kubernetes_cluster_v2" "cluster" {
  name               = local.name
  version            = "v${local.minor}.${max(local.patches...)}"
  cluster_type       = "standard"
  master_count       = 1
  master_flavor      = var.master_flavor_id
  availability_zones = [var.availability_zone]

  network_id                 = vkcs_networking_network.cluster.id
  subnet_id                  = vkcs_networking_subnet.cluster.id
  loadbalancer_subnet_id     = vkcs_networking_subnet.cluster.id
  network_plugin             = "calico"
  pods_ipv4_cidr             = "10.100.0.0/16"
  external_network_id        = data.vkcs_networking_network.external.id
  public_ip                  = true
  loadbalancer_allowed_cidrs = [local.admin_cidr]
  depends_on                 = [vkcs_networking_router_interface.cluster]

  lifecycle {
    precondition {
      condition     = length(local.patches) > 0
      error_message = "VK Cloud offers no stable Kubernetes ${local.minor} patch in this region."
    }
  }
}

resource "vkcs_kubernetes_node_group_v2" "workers" {
  name                   = "workers"
  cluster_id             = vkcs_kubernetes_cluster_v2.cluster.id
  node_flavor            = var.node_flavor_id
  availability_zone      = var.availability_zone
  scale_type             = "fixed_scale"
  fixed_scale_node_count = %d
  parallel_upgrade_chunk = 40
  disk_type              = var.disk_type
  disk_size              = 40
}
`

const infraVKK3s = `
variable "ubuntu_image_id" {
  description = "UUID of an Ubuntu LTS amd64 cloud image with cloud-init and the default ubuntu SSH login."
  type        = string
}

variable "ssh_public_key" {
  description = "One OpenSSH public key for the ubuntu user on every node."
  type        = string
  nullable    = false
  validation {
    condition     = can(regex("^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(256|384|521)) [A-Za-z0-9+/]+=*( [^\r\n]*)?$", trimspace(var.ssh_public_key)))
    error_message = "Supply a single OpenSSH public key (Ed25519, RSA or ECDSA)."
  }
}

resource "vkcs_compute_keypair" "nodes" {
  name       = "${local.name}-${substr(sha256(trimspace(var.ssh_public_key)), 0, 12)}"
  public_key = trimspace(var.ssh_public_key)
}

resource "vkcs_networking_secgroup" "nodes" {
  name                 = "${local.name}-nodes"
  sdn                  = "sprut"
  delete_default_rules = true
}

resource "vkcs_networking_secgroup" "server" {
  name = "${local.name}-server"
  sdn  = "sprut"
}

resource "vkcs_networking_secgroup_rule" "outbound" {
  sdn               = "sprut"
  direction         = "egress"
  security_group_id = vkcs_networking_secgroup.nodes.id
}

resource "vkcs_networking_secgroup_rule" "admin" {
  for_each = {
    ssh = { port = 22, group = vkcs_networking_secgroup.nodes.id }
    api = { port = 6443, group = vkcs_networking_secgroup.server.id }
  }
  sdn               = "sprut"
  direction         = "ingress"
  security_group_id = each.value.group
  protocol          = "tcp"
  port_range_min    = each.value.port
  port_range_max    = each.value.port
  remote_ip_prefix  = local.admin_cidr
}

resource "vkcs_networking_secgroup_rule" "peers" {
  for_each = {
    api     = { port = 6443, protocol = "tcp", group = vkcs_networking_secgroup.server.id }
    kubelet = { port = 10250, protocol = "tcp", group = vkcs_networking_secgroup.nodes.id }
    flannel = { port = 8472, protocol = "udp", group = vkcs_networking_secgroup.nodes.id }
  }
  sdn               = "sprut"
  direction         = "ingress"
  security_group_id = each.value.group
  protocol          = each.value.protocol
  port_range_min    = each.value.port
  port_range_max    = each.value.port
  remote_group_id   = vkcs_networking_secgroup.nodes.id
}

resource "vkcs_networking_port" "node" {
  count                        = %d
  name                         = count.index == 0 ? "${local.name}-server" : "${local.name}-worker-${count.index}"
  sdn                          = "sprut"
  network_id                   = vkcs_networking_network.cluster.id
  port_security_enabled        = true
  full_security_groups_control = true
  security_group_ids = count.index == 0 ? [
    vkcs_networking_secgroup.nodes.id, vkcs_networking_secgroup.server.id
  ] : [vkcs_networking_secgroup.nodes.id]
  fixed_ip {
    subnet_id = vkcs_networking_subnet.cluster.id
  }
  depends_on = [vkcs_networking_router_interface.cluster, vkcs_networking_secgroup_rule.outbound]
}

resource "vkcs_compute_instance" "node" {
  count             = length(vkcs_networking_port.node)
  name              = vkcs_networking_port.node[count.index].name
  availability_zone = var.availability_zone
  flavor_id         = var.node_flavor_id
  key_pair          = vkcs_compute_keypair.nodes.name

  block_device {
    source_type           = "image"
    uuid                  = var.ubuntu_image_id
    destination_type      = "volume"
    volume_type           = var.disk_type
    volume_size           = 40
    delete_on_termination = true
  }
  network {
    port = vkcs_networking_port.node[count.index].id
  }
}

resource "vkcs_networking_floatingip" "node" {
  count      = length(vkcs_networking_port.node)
  sdn        = "sprut"
  pool       = data.vkcs_networking_network.external.name
  port_id    = vkcs_networking_port.node[count.index].id
  depends_on = [vkcs_compute_instance.node]
}

output "k3s_nodes" {
  description = "Ubuntu SSH targets: server first, followed by workers in index order."
  value = [for i, port in vkcs_networking_port.node : {
    public_ip  = vkcs_networking_floatingip.node[i].address
    private_ip = one(port.all_fixed_ips)
  }]
}
`
