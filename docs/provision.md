# Create a Kubernetes cluster in Yandex Cloud

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [Русский](provision.ru.md) · [Install clients](install-tools.md) · [Connections](connections.md) · [Source: cluster specification](../internal/source/cluster_spec.go)

Start with an empty folder. Choose **`managed`** for Yandex Managed Service for Kubernetes or **`k3s`** to run Kubernetes on VMs you administer. `opendevops provision` previews the stack offline. **`--run` can create billable resources after approval**, even if a later step fails.

## 1. Prepare the account and workstation

1. Sign in to the [Yandex Cloud console](https://console.yandex.cloud/), create or select a cloud linked to an active [billing account](https://yandex.cloud/en/docs/billing/quickstart/), and [create a dedicated folder](https://yandex.cloud/en/docs/resource-manager/operations/folder/create). Copy its **folder ID** (20 lowercase letters or digits), not the cloud ID or display name. You do not need a pre-existing network or cluster.
2. Install `yc` and `kubectl`; for K3s also install OpenSSH (`ssh`). On Windows use native `.exe` clients. Run `opendevops setup --tools` to check discovery. Sign in through `yc` and select the intended cloud and folder. Replace the sample ID below. The second command reads the folder from Yandex Cloud.

```sh
yc init --profile lab
yc resource-manager folder get --id b1g0123456789abcdef0 --profile lab
```

OpenDevOps uses the selected `yc` profile to authenticate requests to the Yandex Cloud API. Keep credentials in the client. To reuse the profile and folder, save `yandex` in `opendevops setup --connections`. Then **replace both** `--profile lab --folder b1g0123456789abcdef0` with `--saved`. All other inputs, including K3s paths, are still required for the chosen mode.

### Permissions to check with the folder administrator

| Who | Access in the target folder |
|---|---|
| Operator, both modes | Create and delete the network, subnets and security groups, and use public addresses. Check [VPC roles](https://yandex.cloud/en/docs/vpc/security/), including `vpc.publicAdmin` for public IPv4. Inventory access (`compute.auditor`) alone is insufficient. |
| K3s operator | Manage VMs and disks, e.g. [`compute.editor`](https://yandex.cloud/en/docs/compute/security/). |
| Managed operator | Manage clusters and node groups (`k8s.editor`), create, use and remove service accounts (`iam.serviceAccounts.user` covers use only), and grant and revoke their folder roles. Folder `admin` is a broad option for an isolated lab. Separately authorize the Kubernetes API checks through RBAC or cluster API roles: list nodes and `kube-system` EndpointSlices, plus pods across namespaces for the manual check. |
| Managed service accounts | The stack creates two accounts and assigns [service roles](https://yandex.cloud/en/docs/managed-kubernetes/security/#required-roles): `k8s.clusters.agent` and `vpc.publicAdmin` for the cluster; `container-registry.images.puller` for the nodes. |

## 2. Choose the topology and estimate costs

The stack creates its own VPC network, subnets and security group. It uses public IPv4; there is no option here to attach an existing VPC or build a private-only cluster. Select `ru-central1-a`, `ru-central1-b` or `ru-central1-d` and 1–12 workers. `--ha` uses all three zones, one control-plane host per zone, and requires 3–12 workers.

| Mode | `--workers 2` | `--workers 3 --ha` |
|---|---|---|
| `managed` | One managed control-plane host + two workers | Three managed control-plane hosts + three workers |
| `k3s` | One server + two agents (3 VMs) | Three servers + three agents (6 VMs) |

Each managed worker or K3s VM uses **2 vCPUs, 4 GiB RAM, a 40 GiB network SSD and one public IPv4 address**. The managed API uses one additional public IPv4 address. Check quotas before running. HA does not replicate applications, back up data or guarantee failover of a single client endpoint.

The [offline estimate](../internal/source/cluster_spec_estimate.go) uses 730 hours and a snapshot of Russian list prices in RUB including VAT for [VMs and disks](https://yandex.cloud/en/docs/compute/pricing), [public IPv4](https://yandex.cloud/en/docs/vpc/pricing) and, for `managed`, the [control plane](https://yandex.cloud/en/docs/managed-kubernetes/pricing) and its API address. Check current rates and allow for traffic, scaling, load balancers, extra storage, backups and logs.

For `--admin-cidr`, supply **one stable public IPv4 address with `/32`**: the source address the cloud sees after NAT or VPN. A local LAN address, IPv6, a wider subnet or `0.0.0.0/0` will not work. The [security group](../internal/source/yc_blueprint.go) allows external admin traffic from that address on TCP 22 and 6443, plus 443 for managed clusters. It also permits cluster communication and outbound IPv4 traffic, including downloads and images.

## 3. Preview one stack

Replace the sample profile, folder, name, `203.0.113.10/32` (documentation only), version and paths. Choose a unique name of 1–24 lowercase Latin letters, digits or hyphens, starting with a letter and ending with a letter or digit. In PowerShell put each command on one line and use absolute Windows paths. Append `--json` for structured output. An offline preview cannot check permissions, capacity, version availability or connectivity.

**Managed:** choose a `1.nn` minor version offered in the [Managed Kubernetes](https://yandex.cloud/en/docs/managed-kubernetes/release-notes) `REGULAR` channel. For HA replace `--workers 2` with `--workers 3 --ha`.

```sh
opendevops provision --mode managed --profile lab --folder b1g0123456789abcdef0 \
  --name lab-mks --zone ru-central1-a --workers 2 \
  --admin-cidr 203.0.113.10/32 --version 1.34
```

**K3s with HA:** choose an exact [K3s release tag](https://github.com/k3s-io/k3s/releases). Omit `--ha` for one server. Both examples illustrate version formats; neither version is guaranteed available.

```sh
opendevops provision --mode k3s --profile lab --folder b1g0123456789abcdef0 \
  --name lab-k3s --zone ru-central1-a --workers 3 --ha \
  --admin-cidr 203.0.113.10/32 --version v1.34.3+k3s1 \
  --public-key "$HOME/.ssh/lab.pub" --identity "$HOME/.ssh/lab" \
  --known-hosts "$HOME/.ssh/lab_known_hosts"
```

Use a dedicated SSH key pair. `--public-key` points to the public key for the VMs; `--identity` points to its private counterpart on your workstation. Load a passphrase-protected key into your agent first. Create a dedicated OpenSSH `known_hosts` file for **VM host keys** before running; it can start empty. Supply absolute paths, never key contents.

## 4. Approve and run

1. Repeat the chosen command with `--run`. Check the profile, folder, topology, addresses and intended operation. Type `yes` to read local state and check Yandex Cloud.
2. Review the stack ID, recorded resources and pending steps. To authorize writes within **five minutes**, type `approve HEX` exactly as shown, using the displayed 64 hexadecimal characters for `HEX`. Approval is bound to this review. If it expires or the target changes, start a new review. `--json` does not grant approval.
3. Keep the command and local state for verification, resume and deletion. An interrupted run may leave billable resources.

In `opendevops chat --provider offline`, you can also ask in English or Russian, e.g. “Create a Kubernetes cluster in Yandex Cloud” or “Создай кластер Kubernetes в Yandex Cloud”. Answer the parameter prompts locally. The provisioning flow does not send the raw request or approvals to a model or accept model-generated commands or approvals. Offline chat still contacts Yandex Cloud for an approved run.

### K3s: pin new hosts and resume

The VM addresses may only become known after creation. If strict SSH verification stops bootstrap, match each public IP to its VM ID in the console. Obtain the VM's SSH host public key or fingerprint through an independent trusted channel, such as authenticated serial console output when available. Put each verified `IP key-type public-key` entry in the file supplied to `--known-hosts`. A network scan alone does not establish trust. Investigate changed keys before replacing entries.

Repeat **the same `--run` command**, including the original paths, and approve the new review. OpenDevOps resumes from local state automatically. Keep strict host verification enabled.

## 5. Verify the cluster

After bootstrap, [verification](../internal/source/cluster_bootstrap_verify.go) waits up to five minutes for the expected nodes to be `Ready` and a ready `kube-dns` endpoint on UDP 53. Look for `verified` and the private kubeconfig path under `opendevops/stacks/<hash>/` in your OS configuration directory (`%AppData%` on Windows, `~/Library/Application Support` on macOS, `$XDG_CONFIG_HOME` or `~/.config` on Linux).

Keep the entire stack directory private and backed up. Substitute the actual file path for `FILE` so you check this stack rather than your default context.

```sh
kubectl --kubeconfig FILE config current-context
kubectl --kubeconfig FILE get nodes -o wide
kubectl --kubeconfig FILE get endpointslices -n kube-system -l kubernetes.io/service-name=kube-dns
kubectl --kubeconfig FILE get pods -A
```

For the examples, expect two `Ready` managed workers or six `Ready` K3s nodes with HA. Check that system pods settle into `Running` or successful completion. Confirm the control-plane status, zones, public addresses and admin access rules in the cloud console. The [K3s kubeconfig](../internal/source/cluster_bootstrap.go) points to the first server, even with HA; the managed kubeconfig uses `yc` and the selected profile to refresh credentials.

## 6. Recover or remove the stack

| Symptom | Next step |
|---|---|
| Authentication error or `Forbidden` | Recheck the named `yc` profile, folder and IAM grants. If only `kubectl` fails, check the exact kubeconfig and Kubernetes permissions. |
| API or SSH timeout | Verify the current public egress IP, VPN route and security group. Restore the original `/32` route before resuming. For K3s, check key permissions, the agent and host pins. |
| Quota, version or startup failure | Inspect the failed operation in the console and check quotas, supported releases and outbound connectivity. Correct external issues and repeat the same `--run` command. Changing arguments is not an in-place upgrade or resume. |
| Create timed out or its outcome is unknown | Check cloud operation history and resource IDs against local state. Resume creation with identical arguments to reconcile the result **before destroy**. If ownership remains uncertain, stop and involve the folder administrator. Never infer ownership from a name. |
| Missing or mismatched state | Check the OS user, config directory and original arguments, including saved values. Restore the exact [stack journal](../internal/change/stack.go) (`state.json`) from a trusted backup. Do not invent IDs or delete state to force a retry. |

To tear down, back up needed workloads and data. Repeat the original command with **`--destroy`** to preview the reverse sequence offline. Then use **`--destroy --run`** with the same stack arguments. Type `yes`, check the actual recorded IDs and complete a **fresh** `approve HEX` review. Creation approval cannot authorize deletion.

[Teardown](../internal/change/provision.go) requires matching local state and works in reverse order on recorded, owned resources only. If interrupted, resolve the failed dependency and repeat the same destroy command with a new review. Successful teardown removes the stack kubeconfig and journal. Check the folder and billing for remaining disks, public addresses, load balancers or other workload-created resources. Removing the local directory does not stop cloud charges.
