package source

import "fmt"

// infraAWS renders a validated spec. Both modes use public IPv4 for egress;
// EKS workers reach the control plane over its private endpoint.
func infraAWS(s InfraSpec) string {
	network := fmt.Sprintf(infraAWSNetwork, s.Region, s.Account, s.Name)
	if s.Mode == "managed" {
		return network + fmt.Sprintf(infraAWSEKS, s.Version, s.AdminCIDR, s.Workers)
	}
	return network + fmt.Sprintf(infraAWSK3s, s.AdminCIDR, s.Workers+1)
}

const infraAWSNetwork = `terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "= 6.75.0"
    }
  }
}

provider "aws" {
  region              = %q
  allowed_account_ids = [%q]
}

locals {
  name = %q
}

data "aws_availability_zones" "regional" {
  state = "available"
  # Exclude zones unsupported by the EKS control plane.
  exclude_zone_ids = ["use1-az3", "usw1-az2", "cac1-az3"]

  filter {
    name   = "zone-type"
    values = ["availability-zone"]
  }
}

resource "aws_vpc" "cluster" {
  cidr_block           = "10.80.0.0/16"
  enable_dns_support   = true
  enable_dns_hostnames = true
  tags                 = { Name = local.name }
}

resource "aws_subnet" "public" {
  count                   = 2
  vpc_id                  = aws_vpc.cluster.id
  availability_zone       = sort(data.aws_availability_zones.regional.names)[count.index]
  cidr_block              = cidrsubnet(aws_vpc.cluster.cidr_block, 4, count.index)
  map_public_ip_on_launch = true
  tags                    = { "kubernetes.io/role/elb" = "1" }
}

resource "aws_internet_gateway" "cluster" {
  vpc_id = aws_vpc.cluster.id
}

resource "aws_route_table" "public" {
  vpc_id = aws_vpc.cluster.id

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.cluster.id
  }
}

resource "aws_route_table_association" "public" {
  count          = length(aws_subnet.public)
  subnet_id      = aws_subnet.public[count.index].id
  route_table_id = aws_route_table.public.id
}
`

const infraAWSEKS = `
data "aws_partition" "current" {}

resource "aws_iam_role" "cluster" {
  name_prefix = "${local.name}-eks-"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "eks.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })
}

resource "aws_iam_role_policy_attachment" "cluster" {
  role       = aws_iam_role.cluster.name
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonEKSClusterPolicy"
}

resource "aws_iam_role" "workers" {
  name_prefix = "${local.name}-workers-"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "ec2.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })
}

resource "aws_iam_role_policy_attachment" "workers" {
  for_each = toset([
    "AmazonEKSWorkerNodePolicy",
    "AmazonEC2ContainerRegistryPullOnly",
    "AmazonEKS_CNI_Policy",
  ])
  role       = aws_iam_role.workers.name
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/${each.key}"
}

resource "aws_eks_cluster" "cluster" {
  name     = local.name
  version  = %q
  role_arn = aws_iam_role.cluster.arn

  vpc_config {
    subnet_ids              = aws_subnet.public[*].id
    endpoint_private_access = true
    endpoint_public_access  = true
    public_access_cidrs     = [%q]
  }

  depends_on = [aws_iam_role_policy_attachment.cluster]
}

resource "aws_eks_node_group" "workers" {
  cluster_name    = aws_eks_cluster.cluster.name
  version         = aws_eks_cluster.cluster.version
  node_group_name = "workers"
  node_role_arn   = aws_iam_role.workers.arn
  subnet_ids      = aws_subnet.public[*].id
  instance_types  = ["t3.medium"]

  scaling_config {
    desired_size = %[3]d
    min_size     = %[3]d
    max_size     = %[3]d
  }

  depends_on = [aws_iam_role_policy_attachment.workers, aws_route_table_association.public]
}
`

const infraAWSK3s = `
variable "ssh_public_key" {
  description = "OpenSSH public key for the ubuntu user on each node"
  type        = string
  nullable    = false

  validation {
    condition     = can(regex("^ssh-(rsa|ed25519) [A-Za-z0-9+/]+=*( [^\r\n]*)?$", trimspace(var.ssh_public_key)))
    error_message = "Supply one RSA or Ed25519 OpenSSH public key."
  }
}

resource "aws_key_pair" "nodes" {
  key_name_prefix = "${local.name}-"
  public_key      = trimspace(var.ssh_public_key)
}

data "aws_ami" "ubuntu" {
  most_recent = true
  owners      = ["099720109477"] # Canonical

  filter {
    name   = "name"
    values = ["ubuntu/images/hvm-ssd-gp3/ubuntu-noble-24.04-amd64-server-*"]
  }

  filter {
    name   = "architecture"
    values = ["x86_64"]
  }
}

resource "aws_security_group" "nodes" {
  vpc_id = aws_vpc.cluster.id

  ingress {
    description = "Admin SSH"
    protocol    = "tcp"
    from_port   = 22
    to_port     = 22
    cidr_blocks = [%[1]q]
  }

  ingress {
    description = "Kubelet"
    protocol    = "tcp"
    from_port   = 10250
    to_port     = 10250
    self        = true
  }

  ingress {
    description = "Flannel VXLAN"
    protocol    = "udp"
    from_port   = 8472
    to_port     = 8472
    self        = true
  }

  egress {
    protocol    = "-1"
    from_port   = 0
    to_port     = 0
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_security_group" "server" {
  vpc_id = aws_vpc.cluster.id

  ingress {
    description     = "K3s API and supervisor"
    protocol        = "tcp"
    from_port       = 6443
    to_port         = 6443
    cidr_blocks     = [%[1]q]
    security_groups = [aws_security_group.nodes.id]
  }
}

resource "aws_instance" "nodes" {
  count                       = %[2]d
  ami                         = data.aws_ami.ubuntu.id
  instance_type               = "t3.medium"
  subnet_id                   = element(aws_subnet.public[*].id, count.index)
  associate_public_ip_address = true
  key_name                    = aws_key_pair.nodes.key_name
  vpc_security_group_ids = count.index == 0 ? [
    aws_security_group.nodes.id, aws_security_group.server.id
  ] : [aws_security_group.nodes.id]

  tags = {
    Name = count.index == 0 ? "${local.name}-server" : "${local.name}-worker-${count.index}"
  }

  metadata_options {
    http_tokens = "required"
  }

  root_block_device {
    volume_type = "gp3"
    volume_size = 40
    encrypted   = true
  }

  # A new upstream Ubuntu image must not replace the live K3s server.
  lifecycle {
    ignore_changes = [ami]
  }

  depends_on = [aws_route_table_association.public]
}

output "k3s_nodes" {
  description = "Ubuntu SSH targets in count order: server first, then workers"
  value = tolist([for node in aws_instance.nodes : {
    public_ip  = node.public_ip
    private_ip = node.private_ip
  }])
}
`
