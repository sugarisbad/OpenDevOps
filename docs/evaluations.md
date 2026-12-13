# Evaluating OpenDevOps

The [public fixture set](../evaluations/cases.json) contains synthetic logs, patches, plan comparisons, Ansible reports and GitOps snapshots, including healthy examples. Each case lists the expected rule IDs in output order. Run it locally without a cluster or API credentials:

```sh
go test -v -run TestEvaluation ./internal/analysis
go test -run '^$' -bench BenchmarkDiagnose -benchmem ./internal/analysis
```

The first command compares the complete ordered list for each case. The benchmark measures local processing of 1,000 normal events followed by one memory failure. Record the Go version, CPU, OS and commit when comparing runs.

| ID | Evidence |
|---|---|
| IMG001 | An image reference uses `:latest` |
| K8S001 | A `replicas` field is set to zero |
| K8S002 | `imagePullPolicy` is `Never` |
| CI001 | A step has `continue-on-error: true` |
| POD001 | Crash loop or repeated container restarts |
| POD002 | Failed image pull or image pull backoff |
| POD003 | `OOMKilled` |
| POD004 | Scheduling failure or unschedulable pod |
| CTR001 | Nonzero Docker exit or restart |
| CTR002 | Unhealthy Docker container or failed readiness/liveness probe |
| HELM001 | Failed install, upgrade, rollback or release status |
| HELM002 | Pending install, upgrade or rollback |
| IAC001 | Terraform and OpenTofu differ in resource identities or ordered actions |
| ANS001 | At least one task reported failure |
| ANS002 | At least one task reported an unreachable host |
| GITOPS001 | A selected application or Flux resource is not confirmed healthy |

Review locations are new-file line numbers. Diagnostic locations refer to the first occurrence of each symptom in a log, or the affected resource in a live snapshot. `kubectl get pods` only exposes current tabular statuses. Use a saved event log for details like scheduling failures. The Helm adapter uses the first page of `helm list --failed --pending -o json`.

## What these tests establish

The fixtures are regression tests for known patterns. They are small, hand-authored and visible during development. Their pass rate is not a production accuracy estimate. Tests for the AI adapter use a simulated HTTP response to check the payload boundary and token accounting.

## Planned model evaluation

For each labeled incident, compare the local report with a model-assisted report using the same findings. Ask reviewers to grade the first suggested verification step, unsupported claims and unnecessary changes. Publish prompts, model IDs, repeat counts, token usage, disagreements and failures alongside the results. Keep model evaluation separate from regular CI so contributors can run the full regression suite offline.
