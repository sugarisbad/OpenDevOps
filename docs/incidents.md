# Investigate and restore a Deployment's desired capacity

[Knowledge base](README.md) · [Инциденты и масштабирование на русском](how-to.ru.md#инциденты-и-масштабирование)

Use `incident` when you know how many replicas a Deployment **should** request. OpenDevOps compares that target with the live desired count and collects supporting Kubernetes evidence. You can stop at diagnosis or separately approve a conditional scale change and a second diagnostic pass.

The target count comes from you. The CLI does not infer a replica count from pod failures, a model reply or a saved report. A verified desired count does not establish that the pods are ready or that the incident is resolved.

## Replay an incident offline

From the repository root, run:

```sh
opendevops incident --snapshots examples/rollout --namespace staging \
  --deployment checkout --from 2 --to 3 \
  --allow pods,events,releases,prometheus,loki,grafana \
  --until 2026-01-15T12:15:00Z --run \
  "Check the rollout, Prometheus, Loki and Grafana"
```

Review the six checks and enter `yes`. The [sample Scale](../examples/rollout/scale.json) requests two replicas, one below your target. The rollout specialist reports a crash loop, a memory-related exit and a failed Helm release. The telemetry specialist reports failed scrapes and error-pattern logs. One pod name matches both signals. Verify identity and timestamps before connecting these symptoms. Adding replicas alone does not address a container memory limit.

`--snapshots` reads a regular `scale.json` (`autoscaling/v1`, kind `Scale`) with matching name and namespace, UID, resource version and `spec.replicas`. The [team checks](team.md#run-a-team) read their corresponding snapshots from the same directory. Replay cannot be combined with a context, live telemetry endpoints, a patch engine or `--remediate`.

## Preview and diagnose live

Use `--saved` to load a [configured cluster and telemetry origins](connections.md) in place of `--context`, `--namespace` and URL flags. The Deployment, replica counts, permitted checks and approvals are still explicit.

```sh
opendevops incident --context lab --namespace staging --deployment checkout \
  --from 2 --to 3 --allow pods,events "Check Kubernetes"
```

The default preview validates the scope without contacting the cluster. Add `--run` **before the request** to confirm the read-only investigation. `yes` authorizes a Scale read and the listed checks, never a write. Use an explicit context and namespace, a named Deployment, and distinct decimal counts from 1 to 100. `--from` is the expected current desired count, not the number of running pods.

- Use `--allow pods,events` for Kubernetes. A rollout request also needs `releases` and Helm. Pod, event and Helm checks cover the namespace, not just the named Deployment.
- For GitOps checks add `--name WORKLOAD` and the selected `argocd`, `flux` or `helmrelease` permission. This name is independent of `--deployment`.
- To add [telemetry](observability.md), name each service in the request, include it in `--allow` and provide its explicit origin, for example `--prometheus https://metrics.example.org`. Live passes use fresh windows, which can overlap. `--until` is for replay only.
- Requests use the English and Russian keyword matcher. Unknown or unapproved check types cannot extend the permissions. Kubernetes pods and events are required. Use `team` separately for other roles.
- With `--run`, optionally add `--provider local --ask "What evidence should I verify?"` or explicitly select `openai`. Each specialist receives the question and its own initial aggregate findings only. Keep secrets out of the question. Model advice appears in the final report, outside the approval prompt. An unavailable requested model stops the workflow before change review.

## Review a change

First check ownership: an autoscaler or GitOps controller may own the desired count. Use trusted tools and stable kubeconfig. Live diagnosis needs `get` on the named `deployments/scale` and read access to selected data, including listing pods and events. Remediation also needs [patch access to that Scale](changes.md#namespace-permissions).

```sh
opendevops incident --context lab --namespace staging --deployment checkout \
  --from 2 --to 3 --allow pods,events --budget 4 --run --remediate \
  "Check Kubernetes"
```

1. Review the target, reads and follow-up scope. Type `yes` for collection. The initial Scale read anchors the investigation to a UID, resource version and desired count.
2. Check the initial evidence. If collection fails, the count differs from `--from`, or a fresh Scale read differs from the original observation, the workflow stops before approval. An unrelated metadata change can invalidate the review.
3. Review the exact change and recovery policy. Only `approve ` followed by the full fresh 64-character ID from this prompt authorizes the attempt. A second `yes` declines. The approval expires after five minutes.
4. The [scale runner](changes.md) re-reads the object and submits a JSON Patch testing the UID, version and old count on the server. An optional `--engine terraform` or `--engine ansible` uses the existing built-in templates. A separate read verifies the requested count. The redacted change audit uses the same plan ID as the report.
5. After a verified change or confirmed rollback, the CLI immediately repeats the same diagnostic assignments. Compare the results before deciding what to investigate next. A failed follow-up does not authorize another write.

The workflow has a ten-minute deadline including prompts. `--budget` (default 12, range 1–32) covers specialist checks, not Scale reads or patches. Remediation reserves two passes before collection: pods plus events cost four checks. There are no automatic retries.

## Report and recovery

`--json` writes one aggregate [report](compatibility.md) to stdout. The local review on stderr includes target identifiers. `observed` is the **initial** desired count and `desired_delta` is `to - observed`. `before` and `after` are team reports. `rule_delta` shows nonzero differences in rule counts (after minus before), including `OBS003`, only for complete comparisons.

| Status | Meaning |
|---|---|
| `preview`, `diagnosed` | No scale write. Exit 0. Findings may still require investigation. |
| `verified` | The scale runner confirmed the target count and follow-up collection completed. Exit 0. |
| `incomplete` | A read, model, audit or follow-up failed. Check `change.status` before deciding whether a write happened. |
| `stale`, `declined`, `expired`, `cancelled` | Review stopped without a new forward write. Start a fresh investigation as needed. |
| `rolled_back` | A verification read failed after a confirmed patch. A reverse patch tested the exact returned version, UID and count, and a new read confirmed restoration. Exit 2. |
| `write_uncertain`, `rollback_skipped`, `rollback_uncertain` | Inspect the live object before any further changes. No blind retry or further automatic compensation. |

All errors exit 2. For intermediate audit states, engine failures or manual recovery, follow the [scale recovery guide](changes.md#3-verify-or-recover). Use separate rollout and readiness checks to assess application recovery. See the [reproducible evaluation](evaluations.md#incident-workflow).
