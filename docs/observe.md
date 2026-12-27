# Set up monitoring and plan Kubernetes maintenance

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [База знаний](README.ru.md) · [По-русски](observe.ru.md) · [Investigate a rollout](observability.md)

`observe` creates a small monitoring stack in an existing, isolated namespace. `ops` reads the Kubernetes version and nodes to help plan maintenance, upgrades and costs. **Neither command contacts the cluster during preview.** You can use `ops` without installing the stack.

## Choose a local dialog or the CLI

Start `opendevops chat --provider offline` and enter one of these requests. Supply the settings at the prompts. The dialog runs locally; confirming live reads still contacts Kubernetes.

| Task | English | Russian |
|---|---|---|
| `observe` | `Set up monitoring` | `Настрой мониторинг` |
| `ops` | `Plan cluster maintenance` | `Спланируй обслуживание кластера` |

```text
opendevops observe --kubeconfig ABS --context NAME --namespace NS --name NAME --admin-secret NAME [--slack-secret NAME] [--telegram-secret NAME --telegram-chat-id ID] [--run] [--json]
opendevops ops --kubeconfig ABS --context NAME [--node NAME] [--target-version 1.NN] [--node-hourly-cents N] [--expect-workers N --expect-version VERSION] [--run] [--json]
```

Use an **absolute local path** to a trusted kubeconfig and an explicit context. Live runs require `kubectl` and access to the selected cluster. The examples use a POSIX shell; set these values in each terminal. `--json` changes the report format, not the confirmations.

```sh
CFG='/absolute/path/to/kubeconfig'
CTX='lab'
NS='monitoring-lab'
```

## Prepare and preview monitoring

Use a **trusted, isolated namespace** that already exists. Choose a free stack name such as `watch` (1–24 lowercase letters, digits or hyphens, starting with a letter and ending with a letter or digit). Prepare separate Kubernetes Secrets in that namespace. Give OpenDevOps **only their names**. Never paste passwords, webhook URLs or tokens into chat or command arguments.

| Option | Existing Secret key | Use |
|---|---|---|
| `--admin-secret grafana-auth` | `password` | Required. Initial password for Grafana user `admin`. |
| `--slack-secret slack-alerts` | `webhook-url` | Optional. Alertmanager reads the Slack webhook URL from a mounted file. |
| `--telegram-secret telegram-alerts --telegram-chat-id -1001234567890` | `bot-token` | Optional pair. Alertmanager reads the bot token from a mounted file. Replace the example with the destination's nonzero signed numeric chat ID. |

```sh
opendevops observe --kubeconfig "$CFG" --context "$CTX" --namespace "$NS" \
  --name watch --admin-secret grafana-auth --json
```

To send notifications, add one or both receiver options from the table **before the first run**, then preview again. Without them there is no external notification destination. Confirm that the webhook or bot can post to the intended channel. The chat ID is configuration, visible to readers of the plan and ConfigMap. Alerts sent outside the cluster may be retained by the recipient.

Review all nine objects: one immutable ConfigMap `NAME-config`, four single-replica Deployments and four internal ClusterIP Services. `NAME` is the `--name` prefix, here `watch`. Allow for CPU, memory, ephemeral storage and network costs. Created resources remain after a failed run.

| Service and port | What to check |
|---|---|
| `NAME-prometheus:9090` | Prometheus scrapes the four components every 15 seconds. Query `up` and inspect the targets. `TargetDown` fires when `up == 0` persists for two minutes. |
| `NAME-alertmanager:9093` | Alertmanager receives alerts from Prometheus and routes them to configured receivers. |
| `NAME-loki:3100` | Loki accepts logs at `POST /loki/api/v1/push`. Configure trusted senders separately. |
| `NAME-grafana:3000` | Grafana provides the dashboard with UID `opendevops-overview`. |

**Access boundary:** no public endpoint is created. ClusterIP alone does not restrict callers to this namespace. Internal traffic uses HTTP and Loki accepts unauthenticated reads and writes. Enforce network policies that restrict API access and log ingestion while allowing component traffic, DNS and required notification egress.

Limit who can create workloads or forward ports: workload creators can mount namespace Secrets even without direct Secret read access. Use [platform permissions](platform.md#minimum-kubernetes-access-for-the-operator) for the namespace, Deployments, Services and EndpointSlices, plus `get` and `create` on ConfigMaps.

## Activate and check the stack

1. Repeat the reviewed `observe` command with `--run`, keeping all selected flags. In chat, continue from the preview. Check the context and namespace, then type **`yes`** to authorize reads only.
2. Review the namespace identity and every `Create` or `Verify` line. To authorize creation, type **`approve ID`** exactly as displayed, substituting the entire current plan ID within five minutes. The [platform workflow](platform.md) rechecks the plan before creating resources. It does not overwrite unrelated objects.
3. Treat `verified` as Kubernetes readiness evidence. Test the dashboard, ingestion and notification path separately. With port-forward permission, run each needed command in its own terminal and stop it with Ctrl+C:

```sh
kubectl --kubeconfig "$CFG" --context "$CTX" -n "$NS" port-forward --address 127.0.0.1 svc/watch-grafana 3000:3000
kubectl --kubeconfig "$CFG" --context "$CTX" -n "$NS" port-forward --address 127.0.0.1 svc/watch-prometheus 9090:9090
kubectl --kubeconfig "$CFG" --context "$CTX" -n "$NS" port-forward --address 127.0.0.1 svc/watch-alertmanager 9093:9093
kubectl --kubeconfig "$CFG" --context "$CTX" -n "$NS" port-forward --address 127.0.0.1 svc/watch-loki 3100:3100
```

Sign in at `http://127.0.0.1:3000` as `admin` with the prepared password. Open **OpenDevOps Overview** (`/d/opendevops-overview`), compare target availability with `up` at `http://127.0.0.1:9090`, and inspect alerts at `http://127.0.0.1:9093`. For each enabled receiver, arrange a controlled test alert in the lab and confirm delivery at the destination.

To check the Loki path, send one synthetic line through the local forward. Look for HTTP `204`, then query `{service_name="observe-check"}` in Grafana Explore using Loki and a recent time range.

```sh
curl -i -H 'Content-Type: application/json' \
  --data "{\"streams\":[{\"stream\":{\"service_name\":\"observe-check\"},\"values\":[[\"$(date +%s)000000000\",\"monitoring check\"]]}]}" \
  http://127.0.0.1:3100/loki/api/v1/push
```

## Outages, retained data and recovery

- **Single instance, ephemeral storage.** `emptyDir` survives a container restart in the same pod, but replacing the pod loses its local history and changes. Prometheus is configured for 24 hours of metrics. Prometheus and Loki each have a 4 GiB data volume limit. Monitor disk usage: these limits guarantee neither availability nor a retention window. Export needed metrics, logs, silences and Grafana edits before maintenance. Losing a pod does not erase the ConfigMap, existing Secrets or messages already delivered.
- **Coverage is limited.** No automatic application discovery or cluster-wide log collection. Missing series may produce no `up == 0` alert. If Prometheus is down, it cannot evaluate its own outage; if Alertmanager or the notification path is down, alerts may never arrive. Use independent monitoring for these failures.
- **Interrupted run, `write_uncertain` or `verify_failed`:** a create may have succeeded. Keep the command, plan ID, private `opendevops/observability/<hash>/state.json` and `opendevops/changes.jsonl` under the OS configuration directory. Inspect the object and events; check Secret keys, quotas, image pulls and scheduling. Fix prerequisites, then rerun the **identical `observe --run`** as the same OS user with the same configuration directory. Review and approve again.
- **Resume checks ownership.** Recorded UIDs and server-accepted specifications must match. Only a pending create with matching marker and fields can be recovered after a lost response. If state is missing or objects have changed or disappeared, stop and reconcile with the administrator. Never edit markers or discard the journal to force adoption. Resume does not restore lost data. There is no automatic rollback or in-place reconfiguration. Use a new name for a changed configuration and arrange separate cleanup of old resources.

## Plan maintenance and estimate costs

For [post-deployment verification](infra.md) add `--expect-workers N --expect-version VERSION` together. This uses `kube-system` instead of `default` and also requires `list` on its EndpointSlices.

```sh
opendevops ops --kubeconfig "$CFG" --context "$CTX" --node worker-1 \
  --target-version 1.35 --node-hourly-cents 12 --json
```

Replace `worker-1` with a node to review for maintenance, or omit `--node`. For upgrade planning, supply the **next** Kubernetes minor as `1.NN`, without `v` or a patch number (`1.35` assumes `1.34`). Repeat with `--run` and type **`yes`** to check the identity of the `default` namespace and read the server version and node list. Grant `get` on that namespace, access to `/version` and `list` on cluster-scoped `nodes`. There is no write approval or cluster change.

- **Capacity:** compare total allocatable CPU and memory with the subtotal for healthy, schedulable nodes. The subtotal excludes cordoned nodes and those with `NoSchedule` or `NoExecute` taints. Neither figure measures free capacity.
- **Cost:** one flat rate in USD cents per node-hour × **all** listed nodes × 730 hours. Three nodes at 12 cents give 26,280 cents (**$262.80/month**). This estimate excludes variable rates, storage, network and other provider charges.
- **Decision:** for `blocked`, address the warnings first, such as a missing spare worker or incompatible kubelet versions. `review` still requires checking pod requests, disruption budgets, placement constraints and local storage. Finding another worker does not prove that evicted pods will fit.
- **Planning only:** `ops` does not cordon, drain, reboot or upgrade anything. Check provider support, version skew, add-on compatibility, backups and recovery procedures before scheduling work. If a read fails, correct access or connectivity and repeat the plan.

### Local SRE loop in 3.0

Default is status only. Create a private absolute directory such as /private/reviews/demo, with no symlinks or untrusted writers. Put this policy in sre.json.

```json
{"environment":"lab","namespace":"demo","workload":"api","pod":"api-0","incident":"release","revision":4,"severity":"critical","intervalSeconds":10,"rounds":3,"cooldownSeconds":600}
```

Publish sre-frame.json by atomic replacement from a trusted local exporter. Example structure below uses an old timestamp intentionally. Replace it with the actual UTC observation time and supply the four responses within frame as in examples/cloud/alert-stream.json. Keep the same identity on every round. Alertmanager labels must match environment, incident, severity, namespace, pod and service (workload). Use only matching exports. Scope your Prometheus up matrix and Loki error streams to the pod, Grafana annotations to namespace and pod. Empty or missing data cannot establish health. Snapshot timestamps, HTTP results, revision and readiness are exporter claims. The loop does not authenticate the exporter.

```json
{"environment":"lab","workload":"api","pod":"api-0","incident":"release","revision":4,"ready":false,"http":502,"frame":{"namespace":"demo","at":"2026-01-01T12:00:00Z","alerts":[]}}
```

```sh
opendevops alerts loop --build-root /private/reviews --project demo
opendevops alerts loop --build-root /private/reviews --project demo --run
```

The second command runs in the foreground. Each invocation performs 1–60 reads, 10–3600 seconds apart, with no network calls. Use the existing separately confirmed alerts --run for live checks. The loop emits one JSON event per read. Exit zero means the schedule completed. Inspect the state. Critical degradation permits a dry-run review suggestion every 10–86400 seconds. Warning records only. No external notifications, commands, changes or rollback are dispatched. Two distinct fresh positive frames with ready, HTTP 200, up=1 and no active errors are required. A repeated frame yields stale. This is scoped sample health only.

Create sre.stop in the project directory for emergency stop or interrupt the process. Remove it deliberately before another run. Read status with the first command or operator console command sre (POST /v1/demo/sre with []). The panel shows the last 15 checks. The synced local history holds 256 records. Its checksum detects accidental corruption only. After a crash confirm there is no writer before removing a stale sre.lock directory. Archive sre-history.json before changing scope or policy. There is no automatic restart or execution on page load.
