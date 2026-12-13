package source

import (
	"fmt"
	"strings"
	"testing"
)

func TestInfraGCP(t *testing.T) {
	s := InfraSpec{
		Cloud: "gcp", Account: "lab-project", Region: "europe-west12-b",
		Name: "demo", AdminCIDR: "203.0.113.17/32", Version: "1.35",
	}
	for _, mode := range []string{"managed", "k3s"} {
		s.Mode = mode
		if mode == "k3s" {
			s.Version = "v1.35.1+k3s1"
		}
		for _, workers := range []int{1, 12} {
			s.Workers = workers
			t.Run(fmt.Sprintf("%s/%d", mode, workers), func(t *testing.T) {
				tf := strings.Join(strings.Fields(infraGCP(s)), " ")
				require := func(parts ...string) {
					t.Helper()
					for _, part := range parts {
						if !strings.Contains(tf, part) {
							t.Errorf("missing %q", part)
						}
					}
				}
				require(`source = "hashicorp/google" version = "= 8.12.0"`,
					`project = "lab-project" region = "europe-west12" zone = "europe-west12-b"`,
					`auto_create_subnetworks = false`, `network = google_compute_network.cluster.id`,
					`subnetwork = google_compute_subnetwork.nodes.self_link`)
				for _, bad := range []string{"0.0.0.0/0", "private_key", `data "external"`, "provisioner", "startup-script"} {
					if strings.Contains(tf, bad) {
						t.Errorf("unexpected %q", bad)
					}
				}
				if mode == "managed" {
					require(`location = "europe-west12-b" version_prefix = "1.35."`,
						`location = data.google_container_engine_versions.gke.location`,
						`min_master_version = data.google_container_engine_versions.gke.release_channel_latest_version["REGULAR"]`,
						`allow_external_traffic = false`, `gcp_public_cidrs_access_enabled = false`, `cidr_block = "203.0.113.17/32"`,
						`role = "roles/container.defaultNodeServiceAccount"`, `mode = "GKE_METADATA"`,
						`remove_default_node_pool = true`, `resource "google_container_node_pool"`,
						fmt.Sprintf(`location = google_container_cluster.gke.location node_count = %d `, workers))
					if strings.Count(tf, "service_account = google_service_account.nodes.email") != 2 ||
						strings.Count(tf, `role = "roles/`) != 1 || strings.Contains(tf, `variable "`) || strings.Contains(tf, "node_locations") {
						t.Error("unexpected GKE identities, inputs or additional zones")
					}
					return
				}
				require(`variable "ssh_public_key" { type = string`, `admin_cidr = "203.0.113.17/32"`,
					`source_ranges = [local.admin_cidr] target_tags = [local.node_tag] allow { protocol = "tcp" ports = ["22"]`,
					`source_ranges = [local.admin_cidr] source_tags = [local.node_tag] target_tags = [local.server_tag] allow { protocol = "tcp" ports = ["6443"]`,
					`source_tags = [local.node_tag] target_tags = [local.node_tag] allow { protocol = "tcp" ports = ["10250"] } allow { protocol = "udp" ports = ["8472"]`,
					fmt.Sprintf(`count = %d name = count.index == 0 ? "${local.name}-server"`, workers+1),
					`ubuntu-os-cloud/global/images/family/ubuntu-2404-lts-amd64`, `access_config {}`,
					`block-project-ssh-keys = "TRUE"`, `ssh-keys = "ubuntu:${trimspace(var.ssh_public_key)}"`,
					`output "k3s_nodes" { value = tolist([for node in google_compute_instance.nodes : { public_ip = node.network_interface[0].access_config[0].nat_ip private_ip = node.network_interface[0].network_ip }])`)
				if strings.Count(tf, `variable "`) != 1 || strings.Count(tf, `output "`) != 1 || strings.Contains(tf, "service_account") {
					t.Error("unexpected K3s inputs, outputs or VM identity")
				}
			})
		}
	}
}
