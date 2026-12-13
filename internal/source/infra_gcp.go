package source

import (
	"fmt"
	"strings"
)

// InfraSpec.Region is a validated zone for GCP. The subnet belongs to its
// parent region, but GKE and Compute Engine must stay in the selected zone.
func infraGCP(s InfraSpec) string {
	region := s.Region[:strings.LastIndexByte(s.Region, '-')]
	base := fmt.Sprintf(infraGCPNetwork, s.Account, region, s.Region, s.Name)
	if s.Mode == "managed" {
		return base + fmt.Sprintf(infraGCPManaged, s.Region, s.Version+".", s.Account, s.AdminCIDR, s.Workers)
	}
	return base + fmt.Sprintf(infraGCPK3s, s.AdminCIDR, s.Workers+1)
}

const infraGCPNetwork = `terraform {
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "= 8.12.0"
    }
  }
}

provider "google" {
  project = %q
  region  = %q
  zone    = %q
}

locals {
  name = %q
}

resource "google_compute_network" "cluster" {
  name                    = "${local.name}-vpc"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "nodes" {
  name          = "${local.name}-nodes"
  network       = google_compute_network.cluster.id
  ip_cidr_range = "10.128.0.0/24"
}
`

const infraGCPManaged = `
data "google_container_engine_versions" "gke" {
  location       = %q
  version_prefix = %q
}

resource "google_service_account" "nodes" {
  account_id = "${local.name}-nodes"
}

resource "google_project_iam_member" "nodes" {
  project = %q
  role    = "roles/container.defaultNodeServiceAccount"
  member  = "serviceAccount:${google_service_account.nodes.email}"
}

resource "google_container_cluster" "gke" {
  name                = local.name
  location            = data.google_container_engine_versions.gke.location
  network             = google_compute_network.cluster.self_link
  subnetwork          = google_compute_subnetwork.nodes.self_link
  deletion_protection = false

  release_channel {
    channel = "REGULAR"
  }
  min_master_version = data.google_container_engine_versions.gke.release_channel_latest_version["REGULAR"]

  ip_allocation_policy {
    cluster_ipv4_cidr_block  = "10.96.0.0/16"
    services_ipv4_cidr_block = "10.112.0.0/20"
  }

  control_plane_endpoints_config {
    dns_endpoint_config {
      allow_external_traffic = false
    }
    ip_endpoints_config {
      enabled = true
    }
  }

  master_authorized_networks_config {
    gcp_public_cidrs_access_enabled = false
    cidr_blocks {
      display_name = "admin"
      cidr_block   = %q
    }
  }

  workload_identity_config {
    workload_pool = "${google_service_account.nodes.project}.svc.id.goog"
  }

  # Older GKE versions require a temporary pool. Use the same restricted identity.
  initial_node_count       = 1
  remove_default_node_pool = true
  node_config {
    service_account = google_service_account.nodes.email
  }
  depends_on = [google_project_iam_member.nodes]
}

resource "google_container_node_pool" "workers" {
  name       = "workers"
  cluster    = google_container_cluster.gke.name
  location   = google_container_cluster.gke.location
  node_count = %d
  version    = google_container_cluster.gke.master_version

  # Start at the control plane patch, then let GKE manage channel upgrades.
  lifecycle {
    ignore_changes = [version]
  }

  node_config {
    machine_type    = "e2-standard-2"
    service_account = google_service_account.nodes.email
    workload_metadata_config {
      mode = "GKE_METADATA"
    }
  }
}
`

const infraGCPK3s = `
variable "ssh_public_key" {
  type     = string
  nullable = false
  validation {
    condition     = can(regex("^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(256|384|521)) +[A-Za-z0-9+/]+=*( [^\\r\\n]*)?$", trimspace(var.ssh_public_key)))
    error_message = "Provide one OpenSSH public key."
  }
}

locals {
  admin_cidr = %q
  node_tag   = "${local.name}-node"
  server_tag = "${local.name}-server"
}

resource "google_compute_firewall" "ssh" {
  name          = "${local.name}-ssh"
  network       = google_compute_network.cluster.id
  source_ranges = [local.admin_cidr]
  target_tags   = [local.node_tag]
  allow {
    protocol = "tcp"
    ports    = ["22"]
  }
}

# GCE matches either the admin address or a tagged node's internal address.
resource "google_compute_firewall" "api" {
  name          = "${local.name}-api"
  network       = google_compute_network.cluster.id
  source_ranges = [local.admin_cidr]
  source_tags   = [local.node_tag]
  target_tags   = [local.server_tag]
  allow {
    protocol = "tcp"
    ports    = ["6443"]
  }
}

resource "google_compute_firewall" "peers" {
  name        = "${local.name}-peers"
  network     = google_compute_network.cluster.id
  source_tags = [local.node_tag]
  target_tags = [local.node_tag]
  allow {
    protocol = "tcp"
    ports    = ["10250"]
  }
  allow {
    protocol = "udp"
    ports    = ["8472"]
  }
}

resource "google_compute_instance" "nodes" {
  count        = %d
  name         = count.index == 0 ? "${local.name}-server" : "${local.name}-worker-${count.index}"
  tags         = count.index == 0 ? [local.node_tag, local.server_tag] : [local.node_tag]
  machine_type = "e2-standard-2"

  boot_disk {
    initialize_params {
      image = "projects/ubuntu-os-cloud/global/images/family/ubuntu-2404-lts-amd64"
      size  = 40
    }
  }

  network_interface {
    subnetwork = google_compute_subnetwork.nodes.self_link
    access_config {}
  }

  metadata = {
    block-project-ssh-keys = "TRUE"
    ssh-keys               = "ubuntu:${trimspace(var.ssh_public_key)}"
  }
}

output "k3s_nodes" {
  value = tolist([for node in google_compute_instance.nodes : {
    public_ip  = node.network_interface[0].access_config[0].nat_ip
    private_ip = node.network_interface[0].network_ip
  }])
}
`
