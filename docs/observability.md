# Investigate a rollout with Prometheus, Loki and Grafana

For private panel snapshots, see [the 502 exercise](operations.md#investigate-a-502). A current HTTP 200 can coexist with missing or stale telemetry. Check signal freshness before declaring recovery.


[Knowledge base](README.md) · [Телеметрия на русском](how-to.ru.md#prometheus-loki-и-grafana)

Use the same namespace and deployment environment across all sources. The CLI checks Prometheus scrape health, counts matching Loki lines and looks for Grafana annotations. It joins those counts to symptomatic pods locally. It does not retrieve dashboards, run arbitrary queries or change alerting rules.

## Replay a synthetic outage

Run this from a checkout and type `yes` after reviewing the six steps:

```sh
opendevops plan --snapshots examples/rollout --namespace staging --until 2026-01-15T12:15:00Z --run "Check rollout, Prometheus, Loki and Grafana"
```

The [fixtures](../examples/rollout) cover 12:00–12:15 UTC. The pod has a previous `OOMKilled` exit, a `BackOff` warning and a failed Helm release. Its additional evidence is:

```text
  Prometheus targets down: 1
  Loki error-pattern lines: 2
  Grafana annotations: 1
```

Grafana returns two matching annotations. One has only a namespace tag, so it contributes to the total but not to this pod. Try `--snapshots examples/quiet` with the same time and the request `"Check Prometheus, Loki and Grafana"` to see a recovered target and empty logs and annotations.

## Connect live services

Replace the example origins. First preview, then add `--run` **before** the quoted request to confirm collection:

```sh
opendevops plan --namespace staging --window 10m --limit 25 \
  --prometheus https://metrics.example.org --loki https://logs.example.org \
  --grafana https://grafana.example.org "Check metrics, logs and annotations"
```

Supply only the services you need. Telemetry-only plans do not require Kubernetes. For pod and release correlation add `--context dev` and include `rollout` in the same request. With `chat`, configure the endpoints once at startup:

```sh
opendevops chat --context dev --namespace staging --prometheus https://metrics.example.org --loki https://logs.example.org
```

Type `Check the rollout, metrics and logs`. In [agent mode](chat.md#multi-step-investigations), request the checks in the **same batch** to correlate them. Separate batches return separate reports. `--provider offline` turns off model requests; confirmed live checks still contact their services.

### Connection and access

Use HTTPS origins with an optional port and no embedded credentials, path, query or fragment. HTTP is accepted only on literal `127.0.0.1` and `[::1]`, for example `http://127.0.0.1:9090`. The client bypasses environment proxies and rejects redirects.

To save addresses and optional read-only bearer tokens, select `prometheus,loki,grafana` in [`setup --connections`](connections.md). Preview `opendevops plan --saved "Check Prometheus, Loki and Grafana"`. OS credentials match the exact service and origin. An environment token takes precedence and goes to the selected service URL even when overridden, including loopback. Review the destination before confirming.

| Flag | Optional bearer token | Required read access |
|---|---|---|
| `--prometheus` | `OPENDEVOPS_PROMETHEUS_TOKEN` | `GET /api/v1/query_range` |
| `--loki` | `OPENDEVOPS_LOKI_TOKEN` | `GET /loki/api/v1/query_range` |
| `--grafana` | `OPENDEVOPS_GRAFANA_TOKEN` | `GET /api/annotations` |

The CLI uses no additional tenant headers. Deployments requiring a tenant header, path prefix or custom authentication need a suitably scoped gateway. Do not put credentials in the URL or prompt.

### Scope and limits

- `--namespace` defaults to `default`. Results must match this namespace. Select endpoints for **one cluster**; the checks do not filter on a cluster label.
- `--window` defaults to `15m` and accepts whole minutes from `1m` to `60m`. All telemetry in a batch shares one end timestamp, taken at confirmation unless `--until` specifies an RFC3339 timestamp with whole seconds. A historical end applies only to telemetry; a live Kubernetes check still reads current state.
- `--limit` defaults to 50 and accepts 1–100 per source. Reaching it sets `at_limit` and the result may be incomplete. An oversized result, a reported backend warning or partial response, invalid JSON, a timeout or a failed request marks that step failed. Each GET has a 10-second timeout and a 2 MiB response cap. Other independent steps can still complete; an incomplete plan exits `2` and skips model advice.
- `--snapshots DIR` requires `--until` for telemetry and excludes live endpoints. Save native response JSON as `prometheus.json`, `loki.json` and `grafana.json`. The same filters and result limits apply to replay. Preview does not open files or contact servers.

## Read the results

| Source | Fixed selection | `telemetry[].count` | `affected_pods` |
|---|---|---|---|
| Prometheus | `up{namespace="staging",pod!=""}` at 60-second steps | Series with an in-window sample | Pods with at least one series whose latest in-window value is `0` |
| Loki | Streams with the same namespace and nonempty `pod`, filtered by `(?i)error\|fatal\|panic`, newest first | Matching lines | Pods with matching lines |
| Grafana | Tag `namespace:staging` | Matching annotations | Pods with an explicit `pod:NAME` tag |

Prometheus and Loki require `namespace` and `pod` labels. Only the chosen namespace and in-window timestamps count. A valid empty result is reported as `no matching data`. Check labels, access and the time range before interpreting it as healthy.

`OBS001` and `OBS002` each appear once per matching source. `OBS003` appears per symptomatic pod with both signals. `--json` adds `telemetry` summaries and optional `down_targets`, `error_lines` and `annotations` to pod evidence. `--fail-on-finding` gates on these findings too. Annotations alone do not trigger a finding.

The join uses namespace and exact pod name, **not** a pod UID or a time-aligned event trace. Names may be reused. A scrape failure can be a monitoring problem; a log match can be a harmless string. Verify timestamps and identity before assigning a cause.

The local plan shows targets and may include pod names from the Kubernetes report. Raw telemetry, log text, arbitrary labels and annotation text are excluded from reports. Models receive the explicit question and aggregate findings; the agent also receives check names. [Saved sessions](sessions.md) omit endpoints, tokens and target details. To rerun, supply the scope and confirm again.
