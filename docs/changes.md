# Controlled Deployment scaling

[Knowledge base](README.md) · [Масштабирование на русском](workflows.ru.md#изменить-число-реплик)

`change scale` changes **one Deployment's desired replica count**. It accepts a kubeconfig context, namespace, Deployment name, expected count and new count. Both counts must be between 1 and 100 and must differ. A [chat request](workflows.md#change-the-desired-replica-count) can open the same review. Only explicit flags or local field responses set the parameters; no model response authorizes a change.

## 1. Preview offline

```sh
opendevops change scale --context lab --namespace staging --name checkout --from 2 --to 3
```

```text
OpenDevOps change | preview
Context "lab" | Deployment staging/checkout | desired replicas: 2 -> 3
Offline preview. Add --run to check live state and review before writing.
```

This is the default, also available with `--dry-run`. It validates the supplied target and counts locally. It does not open kubeconfig, run setup, call a provider, create an audit file or check whether the Deployment exists. `--from` refers to `spec.replicas`, not the number of ready pods.

## 2. Review a live target

Use an explicitly selected context with a trusted `kubectl` that supports `get` and `patch` with `--subresource=scale`. Check whether an autoscaler or GitOps controller owns this count before changing it.

```sh
opendevops change scale --context lab --namespace staging --name checkout --from 2 --to 3 --run
```

`--run` opens the audit log, reads the Scale object and stops if the current count differs from `--from`. The prompt shows the exact target, observed UID and resource version, desired change, recovery policy and expiry. To approve, enter `approve ` followed by the full 64-character ID shown in **this prompt**, then press Enter. Any other input declines. The prompt stays on stderr, including in `--json` mode.

The ID is a SHA-256 digest of a versioned operation and recovery policy, the target and counts, live state, five-minute expiry and a random nonce. A second invocation always creates a new review. This is a confirmation of intent, not an authentication mechanism: anyone controlling stdin can approve. Kubernetes credentials and RBAC determine authorization.

After approval, OpenDevOps reads the object again. Any change to its UID, version or desired count invalidates the plan. To guard the interval between this check and the write, one JSON Patch tests all three values on the server before replacing only `/spec/replicas`. Each `kubectl` call has a 30-second timeout.

### Terraform and Ansible execution

Use `--engine terraform` or `--engine ansible` to generate the scale patch with a built-in template. Without `--engine`, the CLI builds the same patch directly in Go. These are alternative ways to make **one** change. Preview either without installing the tools:

```sh
opendevops change scale --engine terraform --context lab --namespace staging --name checkout --from 2 --to 3 --json
opendevops change scale --engine ansible --context lab --namespace staging --name checkout --from 2 --to 3 --json
```

For a live review, install `kubectl` and the selected tool and check [their paths](tools.md). Use a stable Terraform 1.x release or `ansible-playbook` from ansible-core 2.20+ on a supported Unix controller. On Windows, use Terraform natively or run the Linux CLI and Ansible together in WSL. Replace the sample target with your own, then add `--run` to **one** command.

| Engine | Before approval | After approval |
|---|---|---|
| [Terraform](../internal/source/scale_terraform.go) | `terraform plan` saves a provider-free plan; `terraform show -json` must show only a patch output with no resource changes or actions. | `terraform apply` executes that exact saved plan locally. `terraform output -json` returns the patch. |
| [Ansible](../internal/source/scale-playbook.yml) | `ansible-playbook --check` validates the inputs and renders the patch on localhost. | The same play runs in execution mode with local connection, fixed inventory and no fact gathering. |

Both stages must produce exactly the three tests and one replacement described above. Only `kubectl` submits the patch. Terraform state is temporary and does not manage the Deployment. Ansible does not contact a remote inventory. External projects, saved plans, playbooks and extra arguments cannot be supplied. The [saved-report commands](infrastructure.md) remain read-only.

**Compare two reviews.** The prompt and prepared JSON report show `engine`, `tool_version`, `kubectl_version`, `input_sha256` and `workspace_sha256`. The input digest covers the template, selected target, observed UID, resource version, counts, versions and executable hashes. It repeats with identical inputs. The workspace digest covers files including the saved plan, which can contain timestamps. Both digests are bound to the one-time approval. Changes to the files, executables, reported versions or live object invalidate the review. Missing tools or an unexpected patch stop the change before submission.

Each engine process has a 30-second timeout and a 2 MiB limit per output stream. The private temporary directory holds the reviewed data and is removed on normal return, including refusal. Protect temporary storage; a forced termination can leave files behind. Keep `PATH`, kubeconfig, the interpreter and installed dependencies trusted throughout. The executable checks do not fingerprint every Python package or credential plugin.

### Namespace permissions

For the example above, a namespace Role can restrict access to the named scale subresource. Bind only to the intended operator; normal API discovery must also be available.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: checkout-scaler
  namespace: staging
rules:
  - apiGroups: ["apps"]
    resources: ["deployments/scale"]
    resourceNames: ["checkout"]
    verbs: ["get", "patch"]
```

## 3. Verify or recover

The postcondition is a separate read showing the original UID and the requested **desired** count. `verified` does not mean pods are ready. Check readiness separately, for example with `kubectl --context lab --namespace staging rollout status deployment/checkout --timeout=2m` if you have the additional read permissions.

| Result | Meaning and next step |
|---|---|
| `preview` | Offline only. No cluster access. |
| `engine_failed` | No patch attempted. Check the [engine setup](troubleshooting.md#deployment-scaling) and start a fresh review. |
| `declined`, `expired`, `cancelled`, `stale`, `read_failed` | No patch attempted. Check the target or obtain a fresh review. |
| `write_uncertain` | The patch result could not be confirmed. Inspect live state before deciding what to do. No automatic retry or rollback. |
| `verified` | The desired count was confirmed by a separate read. |
| `rolled_back` | The verification read failed after a confirmed write. One conditional reverse patch restored the original desired count and a new read confirmed it. |
| `rollback_skipped` | A conflicting state was observed, the run was cancelled, or the audit trail failed. Inspect current state. |
| `rollback_uncertain` | The reverse patch or its verification could not be confirmed. Inspect current state. |

Recovery uses the **exact post-write version**, UID and replica count from the confirmed patch response. Even an intervening status update can prevent recovery. A process crash cannot trigger recovery. If interrupted or uncertain, read live state before considering a new change:

```sh
kubectl --context lab --namespace staging get deployments.apps checkout --subresource=scale -o json
```

If a verified change needs reverting later, use a fresh preview and approval with the observed count as `--from` and the previous count as `--to`.

Exit `0` means preview or verified success. All errors, including a successful recovery from a failed verification, return `2`. JSON reports include `command`, `operation`, `target`, `from`, `to`, `status` and, for live attempts, `plan_id`. If audit persistence fails, the command returns `2` even when the last observed status is `verified`.

## Audit trail

Find `changes.jsonl` beside [config.json](setup.md#cloud-authentication). Each event contains UTC time, operation, plan ID, counts, lifecycle stage and the optional engine name. `engine_started` records approved local execution before any cluster write. No context, namespace, name, UID, resource version, raw error or command output is logged. Local terminal and JSON reports do identify the target.

Each event is appended and synced. A write requires a successful pre-write audit record. Treat a `write_started` or `rollback_started` without a terminal record as an unresolved attempt. Protect the user configuration directory: the file uses mode `0600` on Unix and inherited ACLs on Windows. Local records are not tamper-proof. Use the cluster audit log for independent attribution.

## Reproduce the checks

Run `go test ./internal/change ./internal/source ./cmd/opendevops` offline. Tests cover altered and replayed approvals, expiry, cancellation, stale versions, failed audit writes, conflicts and rollback. The [isolated Kubernetes workflow](../.github/workflows/scale-integration.yml) exercises the built CLI against a disposable kind cluster, including an injected verification-read failure.
