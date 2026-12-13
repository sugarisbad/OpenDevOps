# Infrastructure and GitOps checks

[Knowledge base](README.md) · [Планы и отчёты на русском](how-to.ru.md#terraform-opentofu-и-ansible) · [Argo CD и Flux](how-to.ru.md#argo-cd-и-flux)

The examples below run from a checkout with `opendevops` on `PATH`. They use synthetic inputs and work offline. Every direct command accepts `--file -` for standard input, `--json` for machine-readable output, and `--fail-on-finding` to return `1` when a rule matches. Invalid input and unavailable tools return `2`. Each input is limited to 2 MiB.

For execution of a built-in scale template, use [controlled changes](changes.md#terraform-and-ansible-execution). The reports below cannot be submitted for execution.

## Compare Terraform and OpenTofu

```sh
opendevops terraform --file examples/iac/terraform.json --compare examples/iac/opentofu.json
opendevops terraform --file examples/iac/terraform.json --compare examples/iac/opentofu-drift.json
opendevops opentofu --file examples/iac/opentofu.json --json
```

In the first comparison, all five resources match. In the second, the overall action counts are identical but the report shows:

```text
Actions | 1 matched, 3 changed, 1 only in Terraform, 1 only in OpenTofu
```

`IAC001` flags differences by resource address, optional deposed key and ordered actions. For example, creating before destroying is different from destroying before creating. Missing or duplicate resource identities make comparison ambiguous and return an error. Standalone summaries do not require addresses.

Use the JSON output of `terraform show -json` and `tofu show -json` for saved plans in format 1.x. Only one side can use stdin. The comparison ignores values, variables and outputs. A match means **the actions agree**, not that the resulting configurations are identical. Use the same state and inputs for a meaningful comparison.

## Review Ansible check mode

```sh
opendevops ansible --file examples/ansible/healthy.json
opendevops ansible --file examples/ansible/failed.json --json
```

Use a saved `ansible.posix.json` callback report from a check-mode run. The parser reads `plays[].tasks[].hosts` and expects named tasks. It does not execute playbooks or verify how the report was produced. It counts each task once per outcome and shows host counts for affected tasks. A changed task is informational. Failures (`ANS001`) and unreachable hosts (`ANS002`) trigger the optional gate.

The report omits host result bodies, variables, invocation details and messages. Marked private or censored tasks have their name redacted. Ordinary task names can appear in the report, so keep secrets out of names.

## Inspect a GitOps resource

```sh
opendevops gitops --kind argocd --namespace staging --name checkout --file examples/gitops/argocd-drift.json
opendevops gitops --kind flux --namespace staging --name checkout --file examples/gitops/flux-healthy.json
opendevops gitops --kind helmrelease --namespace staging --name checkout --file examples/gitops/helmrelease-stale.json
```

The selector must match exactly one object by kind, API group, namespace and name in a single Kubernetes object or `v1` List. Use the namespace of the controller resource itself, which may differ from the deployed application's destination. The namespace defaults to `default`.

| `--kind` | Resource | Healthy when |
|---|---|---|
| `argocd` | Argo CD Application | Sync is `Synced` and health is `Healthy` |
| `flux` | Flux Kustomization | `Ready=True` for the current generation, with no active blockers |
| `helmrelease` | Flux HelmRelease | Same readiness and generation checks as Kustomization |

`GITOPS001` means health could not be confirmed, including when a resource is suspended, terminating, stale or missing status. It does not necessarily mean an outage. A Flux HelmRelease revision is the **last attempted** chart revision when present; a Kustomization shows its last applied revision. Unrecognized revision formats are omitted.

### Live access and permissions

Replace `--file` with an explicit kubeconfig context to query one named resource:

```sh
opendevops gitops --context dev --namespace argocd --kind argocd --name checkout
```

| Adapter | Required access |
|---|---|
| Terraform, OpenTofu, Ansible, offline GitOps | Read the supplied file or stdin. No cloud account, Kubernetes access or installed provider CLI is needed. |
| Live Argo CD | `get` on `applications` in API group `argoproj.io` |
| Live Flux Kustomization | `get` on `kustomizations` in `kustomize.toolkit.fluxcd.io` |
| Live Flux HelmRelease | `get` on `helmreleases` in `helm.toolkit.fluxcd.io` |

Live checks use `kubectl` with the selected context's credentials and normal API discovery. Restrict resource access to the namespace and `resourceNames` you need. The adapter does not list, watch, sync or modify resources. For multi-tool checks see [read-only planning](planning.md#combine-infrastructure-checks).
