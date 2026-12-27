# Cloud VM inventory

Cloud resources can incur charges. No hosted account was exercised for the 3.1.0 platform. See [regional evidence limits](regional.md#self-hosted-contract-review).


[Knowledge base](README.md) · [Облачные ВМ на русском](how-to.ru.md#облачные-вм)

OpenDevOps summarizes VM lifecycle states for one scope per provider. Inventory is **read-only**. A running VM can still have an unhealthy application.

For a new environment see [provisioning in Yandex Cloud](provision.md). It uses a separate command, write permissions and an explicit plan approval.

## Try it offline

From a checkout, run this example without cloud CLIs, credentials or a model:

```sh
opendevops plan --cloud-snapshots examples/cloud --run "Check AWS, GCP, Azure, Yandex Cloud, Selectel and VK Cloud"
```

Review the six checks and type `yes`. Expect `CLOUD001` for AWS, Azure, Yandex Cloud and Selectel, and `CLOUD002` for VK Cloud. GCP's stopped and provisioning VMs raise no findings. Omit `--run` to preview without opening files.

`--cloud-snapshots DIR` reads only the selected providers' JSON files. Use the filenames below and follow the [example formats](../examples/cloud). When combining cloud checks with `--snapshots` for a rollout, supply both snapshot directories. Live cloud scopes cannot be mixed with snapshot mode.

| Provider | File | Live scope flags | Provider CLI operation |
|---|---|---|---|
| AWS | `aws.json` | `--aws-profile PROFILE --aws-region REGION` | [aws ec2 describe-instance-status --include-all-instances](https://docs.aws.amazon.com/cli/latest/reference/ec2/describe-instance-status.html) |
| Google Cloud (GCP) | `gcp.json` | `--gcp-project PROJECT --gcp-zone ZONE` | [gcloud compute instances list](https://docs.cloud.google.com/sdk/gcloud/reference/compute/instances/list) |
| Azure | `azure.json` | `--azure-subscription UUID --azure-group GROUP` | [az vm list --show-details](https://learn.microsoft.com/en-us/cli/azure/vm?view=azure-cli-latest#az-vm-list) |
| Yandex Cloud | `yandex.json` | `--yandex-profile PROFILE --yandex-folder ID` | [yc compute instance list](https://docs.yandex.cloud/int/en/cli/cli-ref/compute/cli-ref/instance/list.md) |
| Selectel | `selectel.json` | `--selectel-cloud PROFILE --selectel-region REGION` | [openstack server list -f json -c Status](https://docs.openstack.org/python-openstackclient/latest/cli/command-objects/server.html#server-list) |
| VK Cloud | `vk.json` | `--vk-cloud PROFILE --vk-region REGION` | [openstack server list -f json -c Status](https://docs.openstack.org/python-openstackclient/latest/cli/command-objects/server.html#server-list) |

## Live access and permissions

To reuse a scope, run [`opendevops setup --connections`](connections.md), select your providers and enter both fields for each. Preview `opendevops plan --saved "Check VMs"` to see all configured VM scopes, or name just one provider. An explicit provider flag replaces its entire pair.

Install the selected CLI, check its [resolved path](tools.md) and sign in through that CLI. Replace `--cloud-snapshots` and its directory with both scope flags for each requested provider. For example, with an AWS profile named `inventory`:

```sh
opendevops plan --aws-profile inventory --aws-region us-east-1 --run "Check AWS"
```

Check the account and scope before confirming. Flags select what to query; the provider's access policy controls what the identity can read.

- **AWS:** In AWS CLI v2, configure [IAM Identity Center](https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-sso.html) for the intended account with `aws configure sso --profile inventory`. Refresh with `aws sso login --profile inventory`. Allow [`ec2:DescribeInstanceStatus`](https://docs.aws.amazon.com/service-authorization/latest/reference/list_amazonec2.html#list_ec2-action-DescribeInstanceStatus) on `*`, restricted to the intended `ec2:Region`.
- **GCP:** Run [`gcloud auth login`](https://docs.cloud.google.com/sdk/gcloud/reference/auth/login) with the intended account. Grant [`compute.instances.list`](https://docs.cloud.google.com/compute/docs/reference/rest/v1/instances/list) on the project. The zone narrows the query; the permission applies to the project.
- **Azure:** Use [`az login --tenant TENANT_ID`](https://learn.microsoft.com/en-us/cli/azure/authenticate-azure-cli-interactively). Supply the subscription UUID and resource group name. Allow VM and instance-view reads in that group, plus reads of associated network interfaces and public IPs for `--show-details`. [Reader](https://learn.microsoft.com/en-us/azure/role-based-access-control/built-in-roles/general#reader) at group scope covers resources in that group. Scope any additional network access to the linked resources.
- **Yandex Cloud:** Use [`yc init`](https://docs.yandex.cloud/int/en/cli/cli-ref/init.md) to sign in and create a named profile. Grant [`compute.auditor`](https://yandex.cloud/en/docs/compute/security/#compute-auditor) on the target folder. Supply the folder ID (20 lowercase letters or digits), not its display name.

### Selectel and VK Cloud

Use [OpenStackClient 10.1 or later](https://docs.openstack.org/releasenotes/python-openstackclient/2026.2.html) with `server list --max-items` support. Create **distinct project-scoped profiles** under `clouds:` in your [OpenStack user configuration](https://docs.openstack.org/openstacksdk/latest/user/config/configuration.html) (`clouds.yaml`), for example `selectel-read` and `vk-read`. Configure each with its own authentication endpoint, user domain, project ID and region from the provider's RC file.

Keep secrets in the client's protected `secure.yaml` or equivalent private configuration. OpenDevOps runs `openstack` from your home directory and filters out `OS_*` variables, including credentials. Verify that each named profile authenticates without prompting.

- **Selectel:** Get the [service user's RC file](https://docs.selectel.ru/en/cloud-servers/tools/openstack-cli/configure-openstack-cli/) for the target project and location. Use the project's [`compute.server.viewer`](https://docs.selectel.ru/en/cloud-servers/about/manage-access/) role for server reads. Pass the pool name as `--selectel-region`.
- **VK Cloud:** Get [OpenRC v3](https://cloud.vk.ru/docs/en/tools-for-using-services/cli/openstack-cli) from the project's **API access** tab. Use a project identity with the [`nova_view` permission](https://cloud.vk.ru/docs/en/access/iam/concepts/permissions-reference) to list instances and see their status. Pass the region from that file as `--vk-region`.

OpenDevOps uses `--no-name-lookup` to avoid extra image and flavor requests. For example, replace these sample profiles and regions with your own:

```sh
opendevops chat --provider offline --selectel-cloud selectel-read --selectel-region ru-3 \
  --vk-cloud vk-read --vk-region RegionOne "Check Selectel and VK Cloud"
```

For Yandex Cloud, use `opendevops chat --provider offline --yandex-profile lab --yandex-folder b1g0123456789abcdef0 "Check Yandex Cloud"`, substituting your own profile and folder ID.

## Read the report

Each successful provider check reports **total, running, stopped, transitional, failed and unknown** counts (`inventory` in `plan --run --json`). Each VM counts once. In the example, an impaired EC2 system check and failed Azure provisioning both override a running power state.

Each input is limited to **2 MiB** and each live CLI call to **30 seconds**. More than **100 VMs per provider** fails that check; narrow the scope and retry. A failed collection is not an empty inventory.

| Finding | When it appears | What to check |
|---|---|---|
| `CLOUD001` | Once per provider with any failed VMs | Inspect instance details and provider events in that scope. |
| `CLOUD002` | Once per provider with any unknown states | Check status visibility and pending checks, then collect again. |

Both rules can fire for one provider. Stopped or transitional VMs alone do not trigger `--fail-on-finding`. A confirmed plan with that flag exits `1` for findings; collection errors take precedence and return `2`.

## Chat, agent and rerun

```sh
opendevops chat --provider offline --cloud-snapshots examples/cloud
```

Ask `Check Selectel and VK Cloud`, confirm with `yes`, then type `/rerun` and confirm again. The comparison counts **rule matches**, so a change from three failed VMs to one in the same provider still gives `CLOUD001: 1 -> 1`. Compare the inventory totals for VM counts. After [resuming a session](sessions.md), supply the snapshot directory or live scope flags again.

With a tool-capable model, use `/agent Check AWS and GCP` in chat or `chat --agent` with the same scope flags. Each batch needs confirmation. Keep identifiers and secrets out of questions: the [model](chat.md#multi-step-investigations) receives the question, check names and rule counts, while the CLI supplies targets locally.

## Why VM writes are deferred

Every write would need an approved target, an atomic server-side check of the reviewed state and version, a durable audit record, and recovery conditional on the exact result. A second read alone leaves time for another actor to intervene. The following cases all remain **deferred**.

| Provider and action | Precondition gap | Audit and recovery gap |
|---|---|---|
| [AWS stop](https://docs.aws.amazon.com/AWSEC2/latest/APIReference/API_StopInstances.html) | The instance ID does not bind the operation to a reviewed version. | A request ID identifies the call; restarting cannot restore lost in-memory work. |
| [GCP stop](https://docs.cloud.google.com/compute/docs/reference/rest/v1/instances/stop) | `requestId` deduplicates retries but does not compare VM versions. | An operation record cannot rule out a later independent stop before recovery. |
| [Azure deallocate](https://learn.microsoft.com/en-us/rest/api/compute/virtual-machines/deallocate) | The power state shown in instance view is not a condition on deallocation. | Tracking the asynchronous request cannot guarantee the original capacity on restart. |
| [Yandex Cloud stop](https://docs.yandex.cloud/int/en/compute/api-ref/Instance/stop.md) | The request identifies the instance without a reviewed revision. | The operation ID tracks completion; it cannot protect a reverse action from intervening changes. |
| [Selectel stop](https://docs.openstack.org/api-ref/compute/#stop-server-os-stop-action) | Nova checks eligible states, not the revision reviewed by the operator. | An accepted request (`202`) does not establish completion or a version for conditional restart. |
| [VK Cloud stop](https://docs.openstack.org/api-ref/compute/#stop-server-os-stop-action) | A server can return to `ACTIVE` after another operator's change and still qualify for stop. | A later `SHUTOFF` observation cannot identify which request caused it. Starting could override another operator's intent. |

For supported changes outside VM inventory, see [Deployment scaling](changes.md) and [draft pull requests](fixes.md).
