package source

import (
	"fmt"
	"strings"
	"testing"
)

func TestInfraAWS(t *testing.T) {
	s := InfraSpec{
		Cloud: "aws", Account: "012345678901", Region: "us-west-2", Name: "demo",
		AdminCIDR: "203.0.113.17/32", Mode: "managed", Version: "1.35",
	}
	for _, mode := range []string{"managed", "k3s"} {
		s.Mode = mode
		if mode == "k3s" {
			s.Version = "v1.35.1+k3s1"
		}
		for _, workers := range []int{1, 12} {
			s.Workers = workers
			t.Run(fmt.Sprintf("%s/%d", mode, workers), func(t *testing.T) {
				tf := strings.Join(strings.Fields(infraAWS(s)), " ")
				require := func(parts ...string) {
					t.Helper()
					for _, part := range parts {
						if !strings.Contains(tf, part) {
							t.Errorf("missing %q", part)
						}
					}
				}
				require(`source = "hashicorp/aws" version = "= 6.75.0"`,
					`region = "us-west-2" allowed_account_ids = ["012345678901"]`,
					`map_public_ip_on_launch = true`, `cidr_block = "0.0.0.0/0" gateway_id = aws_internet_gateway.cluster.id`)
				if mode == "managed" {
					require(`version = "1.35"`, `version = aws_eks_cluster.cluster.version`,
						`endpoint_private_access = true endpoint_public_access = true public_access_cidrs = ["203.0.113.17/32"]`,
						fmt.Sprintf(`desired_size = %[1]d min_size = %[1]d max_size = %[1]d`, workers),
						`AmazonEKSClusterPolicy`, `AmazonEKSWorkerNodePolicy`, `AmazonEC2ContainerRegistryPullOnly`, `AmazonEKS_CNI_Policy`)
					if strings.Contains(tf, `variable "`) || strings.Contains(tf, `AdministratorAccess`) || strings.Count(tf, "0.0.0.0/0") != 1 {
						t.Error("unexpected EKS input, privileges or public access")
					}
					return
				}
				require(`variable "ssh_public_key"`, `public_key = trimspace(var.ssh_public_key)`,
					`ubuntu-noble-24.04-amd64-server-`, `associate_public_ip_address = true`,
					fmt.Sprintf(`resource "aws_instance" "nodes" { count = %d `, workers+1),
					`from_port = 22 to_port = 22 cidr_blocks = ["203.0.113.17/32"]`,
					`from_port = 6443 to_port = 6443 cidr_blocks = ["203.0.113.17/32"] security_groups = [aws_security_group.nodes.id]`,
					`to_port = 10250 self = true`, `to_port = 8472 self = true`,
					`egress { protocol = "-1" from_port = 0 to_port = 0 cidr_blocks = ["0.0.0.0/0"]`,
					`count.index == 0 ? "${local.name}-server"`, `output "k3s_nodes"`,
					`tolist([for node in aws_instance.nodes : { public_ip = node.public_ip private_ip = node.private_ip }])`)
				if strings.Count(tf, "0.0.0.0/0") != 2 || strings.Count(tf, `variable "`) != 1 || strings.Count(tf, `output "`) != 1 {
					t.Error("unexpected K3s public access, inputs or outputs")
				}
			})
		}
	}
}
