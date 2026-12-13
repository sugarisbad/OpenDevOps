# Read-only planning

[Knowledge base](README.md) · [Планы на русском](manual.ru.md#plan)

Pass flags first, then one quoted request. The keyword matcher supports English and common Russian terms. `--saved` loads [connection settings](connections.md) before planning. The preview does not open investigation inputs, call local tools or contact a model. Add `--run` to see the same preview and confirm by typing `yes` followed by Enter. Any other answer cancels. See [chat](chat.md) for model-assisted selection.

```sh
opendevops plan --context dev --namespace staging "Review Git and investigate the rollout"
opendevops plan --context dev --namespace staging --run "Review Git and investigate the rollout"
```

## What a plan can select

| Words in the request | Check | Scope |
|---|---|---|
| Git, diff, patch, pull request | Git diff review | Tracked files against HEAD in the current repository |
| Docker, containers | Container states | All containers in `--docker-context NAME`, the saved context with `--saved`, or the current context |
| Kubernetes, K8s, pods, events | Pod states and warning events | `--context` and `--namespace` |
| Helm, releases, charts | Deployed, failed and pending releases | First page of `helm list` in the same scope |
| Rollout, deployment, upgrade | Both Kubernetes and Helm checks | Same cluster and namespace |
| Terraform, tfplan | Count resource actions | `--terraform FILE` |
| OpenTofu, tofu | Count actions and compare if Terraform was selected too | `--opentofu FILE` |
| Ansible | Identify changed, failed and unreachable tasks | `--ansible FILE` |
| Argo CD | Application status | `--name`, `--namespace` and `--context` or `--snapshots` |
| Flux, Kustomization | Flux Kustomization status | Same GitOps scope |
| HelmRelease | Flux HelmRelease status | Same GitOps scope |
| Prometheus, Loki, Grafana | Scrape health, log matches and annotations | [Telemetry URLs or snapshots, namespace, time and result limits](observability.md) |
| AWS, Google Cloud, Azure, Yandex Cloud, Selectel, VK Cloud | VM inventory and lifecycle states | [Explicit provider scopes or `--cloud-snapshots DIR`](cloud.md) |
| Linux, SSH, service, disk, pressure | One systemd unit, root filesystem and Linux pressure stall information | [Verified SSH host or `--linux-snapshots DIR`](ssh.md) |

The local keyword selector combines matching checks once in table order. It does not interpret negation or extract names, paths, flags or commands from prose. Supply targets as flags or attach live connections with `--saved`. The fallback namespace is `default`. Keep `--saved` out of snapshot replays.

## Replay a rollout offline

```sh
opendevops plan --namespace staging --snapshots examples/rollout --run --json "Why did the rollout fail?"
```

The [synthetic snapshots](../examples/rollout) illustrate the expected `pods.json`, `events.json` and `releases.json` formats. Snapshot mode excludes live Git and Docker checks. It reads only the files selected by the request.

Pod warnings are matched by namespace and UID, so an old pod with a reused name cannot supply the warnings. Container states include current and previous exit reasons. The pod label `app.kubernetes.io/instance` links to the listed Helm release in the same namespace. The reported revision is the listed one, not proof that the revision caused the failure. A missing label or unmatched release leaves the link blank.

The CLI prints the confirmation prompt to stderr. JSON on stdout includes `steps`, `findings`, and optional `evidence`, `terraform` and `advice`. A failed check is marked `failed`; independent checks continue. Interrupting collection skips subsequent steps. Both cases return exit code `2` with available results. `--ask "QUESTION"` requests model guidance only after successful collection; it sends the explicit question and rule counts, never the plan text, Terraform data or evidence rows.

## Terraform

```sh
opendevops terraform --file examples/terraform.json --json
terraform show -json saved.tfplan | opendevops terraform --file -
opendevops plan --terraform examples/terraform.json --run "Review Git and Terraform changes"
```

Use `terraform show -json` output with `format_version` 1.x and a `resource_changes` array. The summary counts create, update, delete, replace, read, no-op and forget actions. Both orders of create/delete count as one replacement. Unknown action sequences return an error. The report excludes resource addresses and values. This command never runs `terraform apply`.

## Combine infrastructure checks

```sh
opendevops plan --terraform examples/iac/terraform.json \
  --opentofu examples/iac/opentofu-drift.json --ansible examples/ansible/failed.json \
  --run "Compare Terraform and OpenTofu and review Ansible"
```

Use filenames in plans; stdin is reserved for confirmation. For GitOps checks, supply one explicit `--name` and namespace for all selected controllers. In snapshot mode the filenames are `argocd.json`, `flux.json` and `helmrelease.json`. “Flux HelmRelease” selects only the HelmRelease; explicitly mention “Kustomization” to check both. See [infrastructure inputs and permissions](infrastructure.md).
