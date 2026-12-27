# Deploy an application to an existing Kubernetes cluster

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [База знаний](README.ru.md) · [По-русски](platform.ru.md) · [Provision a cluster](provision.md)

`opendevops platform` previews a Deployment and an internal ClusterIP Service offline. Chat and `platform --run` ask separately for live reads and writes. **After approval, resources can incur charges even if the run fails.** This is a create-or-resume workflow: it has no in-place upgrade, automatic rollback or destroy command.

## 1. Prepare access and a budget

1. Install `opendevops` and `kubectl`. Use a trusted local kubeconfig with an HTTPS API endpoint and TLS verification enabled. Supply its **absolute path**, an explicit context and an existing application namespace. A saved connection or the default context alone is insufficient.
2. Coming from [provision](provision.md)? Wait for `verified`, take the private kubeconfig path from that stack's output and check the context locally as below. Keep the selected `yc` profile available for managed Kubernetes. For K3s, the file points to the first server. Protect the file and use a suitably scoped identity.
3. Ask the administrator to prepare a dedicated namespace such as `platform-test` (no `kube-` prefix), quota, registry access and any required Secrets **before** the run. Supply Secret **names only**, never credentials or file contents. The CLI does not create the namespace or read Secret values to validate them.

```sh
kubectl --kubeconfig /absolute/path/to/kubeconfig config current-context
```

### Minimum Kubernetes access for the operator

Allow normal `kubectl` API discovery. Scope these permissions to the selected namespace except for the Namespace lookup. Grant optional rows only for features used.

| Resource | Verbs |
|---|---|
| `namespaces` (cluster-scoped, selected name) | `get` |
| `services`, `deployments.apps` | `get`, `create` |
| `endpointslices.discovery.k8s.io` | `list` |
| Ingress: `ingresses.networking.k8s.io` | `get`, `create` |
| Autoscaling: `horizontalpodautoscalers.autoscaling` | `get`, `create` |
| Database: `persistentvolumeclaims`, `statefulsets.apps` | `get`, `create` |
| `volumesnapshots.snapshot.storage.k8s.io` | `get` for restore; `get`, `create` for a new snapshot |

No direct Secret read, `patch`, `update` or `delete` grant is needed. Workload creators can still give containers access to namespace Secrets. Use trusted images, narrowly scoped credentials and appropriate namespace/network policies.

**Budget before approval.** Each app replica requests 100m CPU and 128Mi memory, with limits of 1 CPU and 512Mi. At five replicas that is 500m CPU and 640Mi requested, plus any database. Extra nodes, load balancers, public addresses, DNS, traffic, disks, snapshots and object storage requests can all cost money. Check provider rates, quotas, storage retention and who will remove resources. Stopping pods or deleting local state does not stop storage billing.

## 2. Choose chat or the CLI

Both routes use the same local fields and approval flow. Use a unique app name of 1–24 lowercase Latin letters, digits or hyphens, starting with a letter and ending with a letter or digit; `kubernetes` is reserved.

### Chat in English or Russian

1. Start `opendevops chat --provider offline` without snapshot replay. Enter `/do platform`, `Deploy an application` or `Разверни приложение`.
2. Enter the absolute path, context and namespace when asked. Check any context or namespace already set in chat. The request opens the dialog; enter deployment settings in the prompts, not in the request.
3. For the example enter `httpbin`, the full image reference below, `8080` and `1`. Press Enter to skip optional autoscaling, hostname, registry Secret, object storage Secret and database. A blank required field cancels. If you enter a hostname, the ExternalDNS question accepts `yes`/`no` or `да`/`нет`.
4. Review the preview. Answer `no` to stop there or continue to step 3. Offline chat keeps dialog answers local; consenting to live reads still contacts Kubernetes.

### CLI: preview first

The [integration example](../scripts/test-platform.py) uses go-httpbin 2.26.0 for **Linux/amd64**. Use compatible nodes. Replace `CFG`, `CTX` and `NS` with your own values. These are POSIX shell commands; in PowerShell use `$CFG = '…'` style assignments, an absolute Windows path and single-line commands without `\`.

```sh
CFG='/absolute/path/to/kubeconfig'
CTX='kind-opendevops-platform'
NS='platform-test'
IMAGE='docker.io/mccutchen/go-httpbin@sha256:7a433ce3142cab584c4d8fbff7714e31add90648455dacee7a9fd115649bcc6f'

opendevops platform --kubeconfig "$CFG" --context "$CTX" --namespace "$NS" \
  --name httpbin --image "$IMAGE" --port 8080 --replicas 1 --json
```

Expect `status: preview`, `completed: 0`, then inspect `objects` for `Service/httpbin` and `Deployment/httpbin`. Omit `--json` for a summary. Preview does not consult the kubeconfig, registry or cluster.

For your own app, use a fully qualified registry and a lowercase SHA-256 digest, without a tag or embedded credentials. The image must start as UID/GID **10001**, listen on the pod interface at the chosen TCP port (1–65535) and work without privilege escalation, Linux capabilities or an automounted service account token. Pods use `RuntimeDefault` seccomp. Prefer an unprivileged port. The flag configures routing and a TCP probe; it does not reconfigure the process inside the image.

## 3. Review and approve

For the CLI, repeat the preview with `--run` in the same shell. In chat, continue at the first prompt below.

```sh
opendevops platform --run --kubeconfig "$CFG" --context "$CTX" --namespace "$NS" \
  --name httpbin --image "$IMAGE" --port 8080 --replicas 1 --json
```

1. Check the target, image, ports, resource list and costs. Type **`yes`** to allow live reads. OpenDevOps stages the selected context privately and checks the namespace identity, local journal and planned names.
2. Check the namespace UID and each `Create` or `Verify` line. To authorize this plan, type **`approve HEX`** exactly as shown, replacing `HEX` with the full displayed 64-character ID, then press Enter within five minutes. `--json` keeps prompts on stderr and the report on stdout; it does not bypass approval.
3. The runner rechecks the plan and uses fixed-name Kubernetes creates. Existing unrelated objects block the run. Expect `verified` and `completed: 2` for this example. `completed` counts recorded objects, not successful requests to the app.

## 4. Choose optional features before the first run

For another deployment, use a **new name** and your own compatible image. Add the desired flags to both preview and run. Do not give the HTTP demo real credentials or publish it as a production service.

| Example flags | Preparation and effect |
|---|---|
| `--pull-secret reg-auth` | Existing registry pull Secret in this namespace, used by the app pod. Database images are pulled separately. |
| `--object-secret bucket-auth` | Existing S3-compatible bucket and Secret. Keys `endpoint`, `bucket`, `access-key`, `secret-key` become `S3_ENDPOINT`, `S3_BUCKET`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` in the app. No bucket is created or tested. |
| `--host api.example.com --ingress-class nginx` | Use a DNS hostname you control and an installed controller for that class. Routes prefix `/` to the app Service. Check for competing routes and possible public exposure. |
| `--tls-secret api-cert --external-dns` | Both options require Ingress and can be used independently. Supply an existing TLS Secret with `tls.crt` and `tls.key` matching the host. No certificate is issued. The annotation requests publication by an existing, authorized ExternalDNS controller. Otherwise arrange DNS separately. |
| `--replicas 2 --max-replicas 5` | Start at two, minimum two. The HPA targets 70% average CPU utilization relative to requests. Requires resource metrics and an HPA controller. Initial count is 1–100; maximum must be higher and at most 100. Only the app scales. |

## 5. Add a database and test recovery to a new name

1. Choose one engine. Prepare a namespace Secret such as `db-auth` with the keys below. **For PostgreSQL and MySQL, `password` and `root-password` must have different, nonempty values.** The app receives `DB_HOST=<name>-db`, `DB_PORT`, `DB_USER`, `DB_NAME` and `DB_PASSWORD`. Only `password` supplies `DB_PASSWORD`; the admin credential stays with the database pod.

| `--database` | Port, user, database | Secret keys and privileges |
|---|---|---|
| `postgres` | 5432, `app`, `app` | `root-password` for the dedicated `postgres` administrator; `password` for `app`. On initialization, **`app` owns the `app` database but is not a PostgreSQL superuser**. |
| `mysql` | 3306, `app`, `app` | `password` and separate `root-password` for local root. Avoid single quotes, backslashes and line breaks in both; double quotes are also rejected for root. |
| `redis` | 6379, `default`, `0` | `password`. The default ACL allows all commands and keys. Append-only persistence is enabled. |

2. For a new `shop` deployment, include `--database postgres --db-secret db-auth --storage-gib 10 --storage-class fast`. Substitute an available StorageClass or omit it for the cluster default. The `ReadWriteOnce` PVC (1–1024 GiB), internal Service and single-replica StatefulSet are all named `shop-db`. Storage must support writes by UID/GID and `fsGroup` 999. The runner waits for database readiness before creating the app.
3. For **one live snapshot**, also include `--snapshot-class csi-backup` on the initial plan. Use a real `VolumeSnapshotClass` compatible with the storage driver. The cluster needs the v1 snapshot API, snapshot controller and CSI snapshot support. `shop-backup` captures the PVC after database readiness, potentially during writes. There is no quiescing, recurring backup, point-in-time recovery or guarantee of application consistency. Repeating the run verifies the same snapshot.
4. To restore, preview a separate plan in the **same namespace** with `--name shop-restore --database postgres --db-secret db-auth --storage-gib 10 --storage-class fast --restore-from shop-backup` alongside the access, image, port and replica flags. Omit `--snapshot-class` unless you also want a new snapshot. Confirm the source is ready and bound, storage is compatible and large enough, and engine, data format and credentials match the source. Changing a Secret does not reset stored SQL passwords.
5. Review and approve the new plan. It creates a **new PVC** `shop-restore-db` and starts another app. Isolate it from production traffic and external side effects. Check restored records, SQL role privileges and application behavior before any cutover. Restoring existing data does not reinitialize roles. The original volume remains in place and both volumes may be billed.

**The database is single-instance, not highly available (HA), even in an HA cluster.** It requests 250m CPU and 512Mi of memory, with limits of 1 CPU and 1Gi. The template does not configure automatic failover, database TLS or credential rotation. Use a separately managed database when you need high availability or tighter privileges.

## 6. Interpret evidence and resume safely

`verified` reflects [Kubernetes status](../internal/source/platform_ready.go) at check time: current rollout, a ClusterIP and a ready non-terminating endpoint in a Service-owned EndpointSlice. Optional checks include database readiness (a local SQL query or `PING`), bound PVC, ready and bound snapshot, Ingress address, and HPA `AbleToScale` and `ScalingActive`.

Check HTTP separately, e.g. request `/uuid` through `httpbin:8080` from an authorized in-cluster client and expect a `uuid` field. Also test app-to-database access, data integrity, bucket permissions, DNS, the TLS chain and scaling under load as applicable. Controller status alone proves none of these.

**After interruption, `write_uncertain` or `verify_failed`:**

1. Keep the original command, plan ID, private `opendevops/platforms/<hash>/state.json` and `opendevops/changes.jsonl` under the OS configuration directory. Inspect the named object and events with an authorized operator. A timed-out create may have succeeded. Check quota, image pulls, Secret keys, scheduling, storage and controllers.
2. Fix external prerequisites. **Rerun the exact original `platform --run` command**, with the same resolved inputs, OS user and configuration directory. In chat re-enter identical fields. Review the new `Verify`/`Create` list and give fresh approvals. An expired or stale review also needs a fresh run.
3. [Recovery](../internal/change/platform.go) checks recorded UIDs and admitted specs. Only the pending create can be recovered after a lost response, with a matching creation marker and desired fields. If the journal is missing, ownership is unclear or recorded objects changed or disappeared, stop and reconcile with the administrator. Restore a trusted journal backup if available. Never delete state or edit markers to force adoption.
4. Arrange separate, authorized cleanup of unneeded workloads and routes. Back up data first. Check PVC reclaim and snapshot deletion policies, retained disks, DNS records, load balancers and provider billing after cleanup.
