# Export a Kubernetes project for AWS, GCP, Azure, Selectel or VK Cloud

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [Русский](infra.ru.md) · [Project specification](../internal/source/infra.go) · [Direct provisioning in Yandex Cloud](provision.md)

`opendevops infra` previews one Terraform project locally. **Even with `--run`, approval authorizes only an export to a new local directory.** You decide separately whether to apply the Terraform plan, configure K3s and later destroy the resources. For Yandex Cloud, use the separate `opendevops provision` workflow linked above.

## 1. Preview a project

For a guided dialog, start `opendevops chat --provider offline` and ask **Create cloud infrastructure** or **Разверни инфраструктуру в облаке**. Alternatively, choose one CLI example below. The preview validates the inputs and renders the project in memory without file, subprocess or network I/O. It cannot confirm permissions, quota, version availability or current prices.

Replace the sample identifiers, version, rates and `203.0.113.10/32` with your own. Use the **single public IPv4 address** the cloud sees after NAT or VPN, with `/32`. Choose a unique name of 3–24 lowercase Latin letters, digits or hyphens, starting with a letter and ending with a letter or digit. Give `--output` an absolute path to a **new** directory under an existing private local parent. These examples use a POSIX shell; in PowerShell use one line and an absolute Windows path. Add `--json` to inspect the generated file contents in the preview.

```sh
# AWS: 12-digit account number and region
opendevops infra --cloud aws --account 123456789012 --region us-east-1 \
  --name lab-eks --mode managed --workers 2 --admin-cidr 203.0.113.10/32 \
  --version 1.34 --node-hourly-cents 5 --control-hourly-cents 10 --output "$HOME/lab-eks"

# GCP: project ID and zone (including the last letter)
opendevops infra --cloud gcp --account example-lab-123 --region us-central1-a \
  --name lab-gke --mode managed --workers 2 --admin-cidr 203.0.113.10/32 \
  --version 1.34 --node-hourly-cents 5 --control-hourly-cents 10 --output "$HOME/lab-gke"

# Azure: subscription UUID and location
opendevops infra --cloud azure --account 11111111-2222-3333-4444-555555555555 --region westeurope \
  --name lab-aks --mode managed --workers 2 --admin-cidr 203.0.113.10/32 \
  --version 1.34 --node-hourly-cents 5 --output "$HOME/lab-aks"

# Selectel: 32 lowercase hex digits for the project ID and a pool
opendevops infra --cloud selectel --account 0123456789abcdef0123456789abcdef --region ru-3 \
  --name lab-sel --mode k3s --workers 2 --admin-cidr 203.0.113.10/32 \
  --version v1.34.3+k3s1 --node-hourly-cents 5 --output "$HOME/lab-sel"

# VK Cloud: 32 lowercase hex digits for the project ID and the API region
opendevops infra --cloud vk --account fedcba9876543210fedcba9876543210 --region RegionOne \
  --name lab-vk --mode k3s --workers 2 --admin-cidr 203.0.113.10/32 \
  --version v1.34.3+k3s1 --node-hourly-cents 5 --output "$HOME/lab-vk"
```

Each generator offers two modes and **1–12 workers**:

| Mode | `--version` | What the estimate counts |
|---|---|---|
| `managed` | Kubernetes minor version offered at the destination, e.g. `1.34` | Workers plus an optional hourly fee for the whole control plane (default zero) |
| `k3s` | Exact [K3s release](https://github.com/k3s-io/k3s/releases), e.g. `v1.34.3+k3s1` | One server VM plus one VM per worker. Omit `--control-hourly-cents`. |

Supply whole US cents per hour: 1–1,000,000 per node, 0–1,000,000 for the control plane. The [estimate](../internal/source/infra.go) uses `730 × (nodes × node rate + control plane rate)` cents per month. At the example rates, two workers cost **$146/month** with a 10¢/hour control plane, or **$109.50/month** with a third VM for K3s. Check actual provider prices, including disks, IP addresses, egress, load balancers and taxes excluded from this calculation.

## 2. Approve the local export

Repeat the chosen command with `--run` or continue in the guided dialog. Check the destination and inputs. Type `yes` to check the local path. Review the estimate and file contents, then type **`approve ID`** exactly as displayed within five minutes, substituting the current review ID. `--json` does not grant approval. An existing output directory, even an empty one, is rejected.

OpenDevOps writes `main.tf` with exact Terraform provider versions and a `.gitignore`. K3s also gets `bootstrap.yml`, an Ansible playbook for Ubuntu amd64 VMs. Keep the directory private: Terraform state, saved plans, `nodes.json` and kubeconfigs can expose access material or infrastructure details. A `.gitignore` only affects Git. Preserve a secure backup of state and keep the provider lock file `.terraform.lock.hcl` after initialization.

## 3. Prepare the provider and permissions

Read `main.tf` before initializing Terraform. Supply its inputs locally and configure short-lived, scoped credentials **directly with the provider** outside OpenDevOps. Keep secrets and private SSH keys out of chat, CLI arguments and project files. Confirm the authenticated identity and target separately. Allow reads for planning and the create, update and delete operations required by the reviewed resources. Kubernetes access also needs authorization inside the cluster.

Use `TF_VAR_` followed by the Terraform variable name or a private `terraform.tfvars` for non-secret inputs. For K3s in every cloud, supply `ssh_public_key` as the **contents** of one OpenSSH public key for `ubuntu`, for example:

```sh
export TF_VAR_ssh_public_key="$(cat "$HOME/.ssh/lab.pub")"
```

### AWS, GCP and Azure

These three projects need no other Terraform variables. Their managed variants require none.

- **[AWS](../internal/source/infra_aws.go):** Use a scoped role or profile. Match `aws sts get-caller-identity` to `--account`. Check VPC, gateway, route, subnet and EC2 permissions in a region with two eligible zones. EKS creates cluster and worker roles: allow their lifecycle, policy attachments and `iam:PassRole` on those roles. Review private API access for nodes and public access from your `/32`. Both modes use `t3.medium`. K3s imports a key pair and looks up a Canonical AMI in the commercial AWS partition only.
- **[GCP](../internal/source/infra_gcp.go):** Use Application Default Credentials. Check Compute Engine, network and firewall access. GKE also needs the Kubernetes Engine and IAM APIs, cluster and pool management, node service account creation and use (`iam.serviceAccounts.actAs`), and project IAM policy access to grant and revoke `roles/container.defaultNodeServiceAccount`. Verify the minor version in the zone's `REGULAR` channel. Both modes use `e2-standard-2`; K3s needs instance metadata SSH keys to be effective.
- **[Azure](../internal/source/infra_azure.go):** Check the tenant and subscription with `az account show`, provider registration and permission to create and delete `NAME-rg`, network and compute resources. AKS uses `Standard_D4s_v5`. Allow managed cluster operations, user-assigned identity management and role assignment creation and deletion for `Network Contributor` on the subnet. Contributor alone cannot grant roles. K3s uses `Standard_D2s_v5` with static public IPs.

### Regional settings for Selectel and VK Cloud

Enter the zone in chat to collect the corresponding non-secret inputs in `terraform.tfvars.json`. Leave the zone blank to supply them directly to Terraform. On the CLI add **all** flags in the matching row or omit the group. VK managed names cannot contain consecutive hyphens.

| Project | Regional flags |
|---|---|
| Selectel managed | `--availability-zone ru-7a --volume-type fast.ru-7a` (example for `ru-7`) |
| Selectel or VK K3s | `--availability-zone ZONE --node-flavor ID --ubuntu-image ID` |
| VK managed | `--availability-zone ZONE --node-flavor ID --master-flavor ID` |

### [Selectel](../internal/source/infra_selectel.go)

Use the same service user for `selectel/selectel` and `terraform-provider-openstack/openstack`. Supply `OS_DOMAIN_NAME`, `OS_USERNAME` and `OS_PASSWORD` through a protected provider environment. Verify the project and pool, access to `external-network`, and permissions for networks, subnets and routers. Set `availability_zone` to a segment of that pool.

- **Managed:** Allow Managed Kubernetes cluster and node group operations. Set `volume_type` to a network disk type in the segment. Budget for an HA control plane and workers with 2 vCPUs, 4 GiB RAM and a 32 GiB disk each. **The API is private.** Arrange your own VPN to the project network, restrict VPN ingress to your `/32` and route `10.222.0.0/16` over it. Terraform does not set up that VPN.
- **K3s:** Allow VM, port, security group and floating IP management and image and flavor reads. Set `ubuntu_image_id` to a regional Ubuntu 24.04 LTS amd64 image supporting cloud-init and config drive. Set `flavor_id` to an x86_64 flavor with at least 2 vCPUs, 4 GiB RAM and a 32 GiB local boot disk. Allow one floating IP per VM.

### [VK Cloud](../internal/source/infra_vk.go)

Configure `vk-cs/vkcs` for the project's API endpoint, domain and region. Check Sprut network, subnet and router permissions. Supply `availability_zone` and `node_flavor_id` (a flavor UUID in that zone). Check the defaults `disk_type = "ceph-ssd"` and `external_network_name = "internet"` against available disk types and the external Sprut network with a floating IP pool.

- **Managed:** Allow Cloud Containers v2 cluster and node group management and load balancer access. Set `master_flavor_id` to a supported control plane flavor UUID. Check the single master, fixed worker count and public API load balancer allowlist (`/32`).
- **K3s:** Allow instance, volume, key pair, port, security group and floating IP operations. Supply `ubuntu_image_id` for an Ubuntu LTS amd64 cloud image with cloud-init and the `ubuntu` login. Budget for a 40 GiB boot volume and one floating IP per VM.

## 4. Review and apply separately

In the exported directory, use a Terraform version compatible with `main.tf`. Check provider sources and versions, inspect the lock file and protect plan output. Terraform can contact external services.

```sh
umask 077
terraform init
terraform validate
terraform plan -out=create.tfplan
terraform show create.tfplan
```

Compare the plan with the intended account, region or zone, network, public endpoints, firewall rules, identities, images, node sizes and counts. Check the effective API and SSH restrictions against your `/32`, including rules on existing networks. Confirm quotas and price the full plan with the provider. If anything changes, regenerate and review the plan. **Applying a saved plan starts billable changes without another Terraform confirmation.** Only after review, run separately:

```sh
terraform apply create.tfplan
```

## 5. Configure access and verify

**Managed:** get a user kubeconfig through the cloud's authenticated client or console. Use a new private file, for example `$PWD/lab.kubeconfig` with owner-only permissions. Do not merge it into your default context.

| Cloud | Check in the target account and get managed access | Check after teardown |
|---|---|---|
| AWS | Verify EKS cluster and node group status `ACTIVE` and endpoint access. Use `aws eks update-kubeconfig --region REGION --name NAME --kubeconfig FILE`. | Check EKS groups, EC2 instances, EBS volumes, load balancers, network interfaces and public IPs. |
| GCP | Verify the zonal GKE cluster and pool are `RUNNING`. Use `KUBECONFIG=FILE gcloud container clusters get-credentials NAME --project PROJECT --zone ZONE`. | Check GKE pools, Compute Engine groups, disks, forwarding rules and reserved addresses. |
| Azure | Verify AKS and its node pool show `Succeeded`. Use `az aks get-credentials --resource-group GROUP --name NAME --file FILE`. | Check the AKS node resource group, scale sets, disks, load balancers and public IPs. |
| Selectel | Check cluster and node group health in the selected pool. Download the kubeconfig from the console and connect over the VPN. | Check clusters, servers, volumes, load balancers, routers, ports, floating IPs and the separate VPN. |
| VK Cloud | In the selected region, check Cloud Containers cluster and node group health. Save the kubeconfig from the cluster's access page. | Check clusters, instances, disks, load balancers, routers, ports and floating IPs in that project. |

**K3s, all five clouds:** use a POSIX controller with `ansible-core` 2.16 or later, OpenSSH and an SSH agent. The [one-time playbook](../internal/source/infra_k3s.yml) requires fresh Ubuntu amd64 VMs with Python 3, systemd and passwordless sudo for `ubuntu`. Check outbound access to GitHub releases and container registries. After Terraform apply, run the following in a project directory you own (mode `0700`, no existing `kubeconfig`):

```sh
umask 077
terraform output -json k3s_nodes > nodes.json
```

Match the public and private IP pairs in `nodes.json` to the console, server first. Check that the firewall allows your `/32` to reach SSH (TCP 22) on the VMs and the future API (TCP 6443) on the server. The API starts during bootstrap. Verify **each SSH host key independently**, for example via the authenticated VM serial console. Pin the verified keys for the public addresses in `~/.ssh/known_hosts`. A scan alone does not establish trust. Keep host key checking enabled. Load the private key matching the deployed public key into your SSH agent, check `ssh-add -l`, review `bootstrap.yml` and run:

```sh
ansible-playbook -i localhost, bootstrap.yml
```

The playbook checks the pinned binary's SHA-256, joins agents over the private network and waits for all expected nodes to be `Ready` before writing **`./kubeconfig`** (mode `0600`). Keep this admin file private. If installation stops partway through, inspect the VMs and state and back up needed data. The playbook cannot resume a partial installation. Review a replacement plan for the entire disposable fleet, then regenerate `nodes.json` and verify the new host keys before bootstrapping fresh VMs.

**Both modes:** substitute the actual kubeconfig path for `FILE`. Check the expected context, `Ready` status for all workers plus the server for K3s, healthy system pods and ready DNS endpoints.

```sh
kubectl --kubeconfig FILE config current-context
kubectl --kubeconfig FILE get nodes -o wide
kubectl --kubeconfig FILE get pods -A
kubectl --kubeconfig FILE get endpointslices -n kube-system -l kubernetes.io/service-name=kube-dns
```

Ask **Verify cluster readiness** in chat or type `/do verify-cluster`. Supply the absolute kubeconfig path, verified context, worker count and version. For example, the equivalent CLI check for two managed workers is:

```sh
opendevops ops --kubeconfig "$PWD/lab.kubeconfig" --context CONTEXT \
  --expect-workers 2 --expect-version 1.34 --run --json
```

For K3s use `--kubeconfig "$PWD/kubeconfig" --context k3s` and the exact `--expect-version v1.34.3+k3s1`. After `yes`, `ops` reads the `kube-system` namespace, server version, nodes and kube-dns EndpointSlices. `report.cluster_check` is `verified` only for the expected API version, exact Ready topology and a ready UDP 53 backend. A mismatch returns `not_ready` and a nonzero exit code. This check does not query DNS or verify cloud billing.

## 6. Review a separate destroy plan

In chat, `Destroy a cluster in AWS` shows the review commands without contacting a provider. `/do destroy` is for Yandex Cloud stacks only. Terraform projects always require a separate operator-run plan.

Back up data and remove workload-created load balancers and storage you no longer need while the cluster controllers are running. For Selectel, disconnect separately managed VPN attachments before deleting their network. Use the original directory, Terraform state, workspace, inputs and cloud scope. After a partial apply, reconcile state with actual resource IDs before proceeding.

```sh
terraform plan -destroy -out=destroy.tfplan
terraform show destroy.tfplan
```

Check every deletion, especially shared dependencies. Only after a separate review, run:

```sh
terraform apply destroy.tfplan
```

Check the provider-specific leftovers above and billing. Preserve shared resources. Removing the project directory does not stop charges. Retire temporary credentials and private access files once cleanup is confirmed.
