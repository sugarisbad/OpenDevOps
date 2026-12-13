package source

import "fmt"

// infraAzure renders a validated spec. AKS uses load balancer egress; K3s
// nodes use their own public IPs, with ingress filtered at the subnet.
func infraAzure(s InfraSpec) string {
	main := fmt.Sprintf(infraAzureNetwork, s.Account, s.Name, s.Region)
	if s.Mode == "managed" {
		return main + fmt.Sprintf(infraAzureAKS, s.Version, s.AdminCIDR, s.Workers)
	}
	return main + fmt.Sprintf(infraAzureK3s, s.Workers, s.AdminCIDR)
}

const infraAzureNetwork = `terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "= 5.16.0"
    }
  }
}

provider "azurerm" {
  features {}
  subscription_id = %q
}

locals {
  name = %q
}

resource "azurerm_resource_group" "cluster" {
  name     = "${local.name}-rg"
  location = %q
}

resource "azurerm_virtual_network" "cluster" {
  name                = "${local.name}-vnet"
  location            = azurerm_resource_group.cluster.location
  resource_group_name = azurerm_resource_group.cluster.name
  address_space       = ["10.128.0.0/16"]
}

resource "azurerm_subnet" "nodes" {
  name                            = "nodes"
  resource_group_name             = azurerm_resource_group.cluster.name
  virtual_network_name            = azurerm_virtual_network.cluster.name
  address_prefixes                = ["10.128.0.0/24"]
  default_outbound_access_enabled = false
}
`

const infraAzureAKS = `
resource "azurerm_user_assigned_identity" "aks" {
  name                = "${local.name}-aks"
  location            = azurerm_resource_group.cluster.location
  resource_group_name = azurerm_resource_group.cluster.name
}

resource "azurerm_role_assignment" "nodes" {
  scope                            = azurerm_subnet.nodes.id
  role_definition_name             = "Network Contributor"
  principal_id                     = azurerm_user_assigned_identity.aks.principal_id
  principal_type                   = "ServicePrincipal"
  skip_service_principal_aad_check = true
}

resource "azurerm_kubernetes_cluster" "cluster" {
  name                = local.name
  location            = azurerm_resource_group.cluster.location
  resource_group_name = azurerm_resource_group.cluster.name
  dns_prefix          = local.name
  kubernetes_version  = %[1]q
  run_command_enabled = false
  depends_on          = [azurerm_role_assignment.nodes]

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.aks.id]
  }

  api_server_access_profile {
    authorized_ip_ranges = [%[2]q]
  }

  node_provisioning_profile {
    mode = "Manual"
  }

  default_node_pool {
    name                 = "system"
    vm_size              = "Standard_D4s_v5"
    node_count           = %[3]d
    auto_scaling_enabled = false
    orchestrator_version = %[1]q
    vnet_subnet_id       = azurerm_subnet.nodes.id
  }

  network_profile {
    network_plugin      = "azure"
    network_plugin_mode = "overlay"
    pod_cidr            = "10.96.0.0/16"
    service_cidr        = "10.112.0.0/16"
    dns_service_ip      = "10.112.0.10"
    load_balancer_sku   = "standard"
    outbound_type       = "loadBalancer"

    load_balancer_profile {
      managed_outbound_ip_count = 1
    }
  }
}
`

const infraAzureK3s = `
variable "ssh_public_key" {
  type     = string
  nullable = false
  validation {
    condition     = can(regex("^ssh-(rsa|ed25519) [A-Za-z0-9+/]+=*( [^\r\n]*)?$", trimspace(var.ssh_public_key)))
    error_message = "Supply one RSA or Ed25519 OpenSSH public key."
  }
}

locals {
  node_names = concat(
    ["${local.name}-server"],
    [for i in range(%d) : "${local.name}-worker-${i + 1}"]
  )
  node_cidr  = azurerm_subnet.nodes.address_prefixes[0]
  admin_cidr = %q
  # Azure reserves the first four subnet addresses.
  node_ips = [for i, name in local.node_names : cidrhost(local.node_cidr, i + 4)]
}

resource "azurerm_network_security_group" "nodes" {
  name                = "${local.name}-nsg"
  location            = azurerm_resource_group.cluster.location
  resource_group_name = azurerm_resource_group.cluster.name

  security_rule {
    name                       = "admin-ssh"
    priority                   = 100
    direction                  = "Inbound"
    access                     = "Allow"
    protocol                   = "Tcp"
    source_port_range          = "*"
    destination_port_range     = "22"
    source_address_prefix      = local.admin_cidr
    destination_address_prefix = local.node_cidr
  }

  security_rule {
    name                       = "server-api"
    priority                   = 110
    direction                  = "Inbound"
    access                     = "Allow"
    protocol                   = "Tcp"
    source_port_range          = "*"
    destination_port_range     = "6443"
    source_address_prefixes    = [local.admin_cidr, local.node_cidr]
    destination_address_prefix = local.node_ips[0]
  }

  security_rule {
    name                       = "kubelet"
    priority                   = 120
    direction                  = "Inbound"
    access                     = "Allow"
    protocol                   = "Tcp"
    source_port_range          = "*"
    destination_port_range     = "10250"
    source_address_prefix      = local.node_cidr
    destination_address_prefix = local.node_cidr
  }

  security_rule {
    name                       = "flannel-vxlan"
    priority                   = 130
    direction                  = "Inbound"
    access                     = "Allow"
    protocol                   = "Udp"
    source_port_range          = "*"
    destination_port_range     = "8472"
    source_address_prefix      = local.node_cidr
    destination_address_prefix = local.node_cidr
  }

  # Override the default AllowVnetInBound rule, including for SSH.
  security_rule {
    name                       = "deny-other-inbound"
    priority                   = 200
    direction                  = "Inbound"
    access                     = "Deny"
    protocol                   = "*"
    source_port_range          = "*"
    destination_port_range     = "*"
    source_address_prefix      = "*"
    destination_address_prefix = "*"
  }
}

resource "azurerm_subnet_network_security_group_association" "nodes" {
  subnet_id                 = azurerm_subnet.nodes.id
  network_security_group_id = azurerm_network_security_group.nodes.id
}

resource "azurerm_public_ip" "node" {
  count               = length(local.node_names)
  name                = "${local.node_names[count.index]}-ip"
  location            = azurerm_resource_group.cluster.location
  resource_group_name = azurerm_resource_group.cluster.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_network_interface" "node" {
  count               = length(local.node_names)
  name                = "${local.node_names[count.index]}-nic"
  location            = azurerm_resource_group.cluster.location
  resource_group_name = azurerm_resource_group.cluster.name
  depends_on          = [azurerm_subnet_network_security_group_association.nodes]

  ip_configuration {
    name                          = "primary"
    subnet_id                     = azurerm_subnet.nodes.id
    private_ip_address_allocation = "Static"
    private_ip_address            = local.node_ips[count.index]
    public_ip_address_id          = azurerm_public_ip.node[count.index].id
  }
}

resource "azurerm_linux_virtual_machine" "node" {
  count                           = length(local.node_names)
  name                            = local.node_names[count.index]
  location                        = azurerm_resource_group.cluster.location
  resource_group_name             = azurerm_resource_group.cluster.name
  size                            = "Standard_D2s_v5"
  network_interface_ids           = [azurerm_network_interface.node[count.index].id]
  admin_username                  = "ubuntu"
  disable_password_authentication = true

  admin_ssh_key {
    username   = "ubuntu"
    public_key = trimspace(var.ssh_public_key)
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }
}

output "k3s_nodes" {
  value = tolist([for node in azurerm_linux_virtual_machine.node : {
    public_ip  = node.public_ip_address
    private_ip = node.private_ip_address
  }])
}
`
