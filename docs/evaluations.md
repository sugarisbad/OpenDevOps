# Evaluating OpenDevOps

Results below belong to their recorded datasets. The 3.1.0 private review keeps deterministic decisions by default. On the sealed 24-case comparison both guarded and rules modes scored 24 correct with eight abstentions. Ten raw model suggestions contradicted the evidence. [Pilot log](https://github.com/sugarisbad/OpenDevOps/actions/runs/52060503384).


[Knowledge base](README.md) · [Каталог правил на русском](features.ru.md#каталог-правил-27-id)

## Cloud projects

`go test -run 'Infra|Ops' ./...` covers [offline projects](infra.md), approval replay and refusal, directory collisions, input validation, topology and DNS readiness. [Provider validation](../.github/workflows/infra-integration.yml) compares ten local exports to the approved previews, runs Terraform formatting and schema checks, and checks the five K3s playbooks with Ansible. `terraform test` uses mocked providers and a plan-only assertion per project to verify the managed worker count and version or the VM fleet and inventory length. [Disposable K3s](../.github/workflows/cluster-integration.yml) checks a matching fleet and a missing worker. These checks do not establish cloud IAM, billing, VM bootstrap or teardown behavior.

## Monitoring and maintenance

`go test -run 'Observe|Ops' ./...` exercises the [monitoring workflow](observe.md), including immutable configuration, notification references, interrupted creation, readiness failures and changed receiver IDs. `ops` estimates node charges at an operator-provided flat rate. A maintenance preview cannot verify eviction safety or future workload placement. No external notification is required for offline testing.

## Delivery and rollout

`go test -run 'Delivery|Rollout' ./...` covers Git tree selection, deterministic rendering, output collisions, changed versions, lost responses and rollback guarded by the original Deployment UID and admitted spec. The [operator guide](delivery.md) distinguishes local export, manual image publication and deployment. Generated configuration alone cannot establish that an external registry, hosted CI runner or GitOps controller works.

## Application provisioning

Run `go test -run Platform ./...` offline for input bounds, controller readiness, the approval boundary, UID drift and recovery after a lost create response. The [isolated platform workflow](../.github/workflows/platform-integration.yml) runs a separate [kind exercise](../scripts/test-platform.py) with a pinned application, checks its HTTP response and compares object UIDs on retry. ExternalDNS, TLS issuance, registry and S3 access, CSI snapshot creation and restoring real data require separate environments. Snapshot readiness is controller evidence, not proof of application-level consistency.

## Diagnostic fixtures

The [public fixture set](../evaluations/cases.json) contains synthetic logs, patches, GitHub Actions jobs, plan comparisons, Ansible reports and GitOps snapshots, including healthy examples. Each case lists the expected rule IDs in output order. Run it locally without a cluster or API credentials:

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
| CI002 | One or more jobs failed, timed out or failed to start |
| CI003 | One or more jobs were cancelled |
| CI004 | One or more jobs are pending or have an unrecognized conclusion |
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
| OBS001 | At least one Prometheus `up` series ends its in-window samples at zero |
| OBS002 | Loki returns at least one in-scope line matching `error`, `fatal` or `panic`, ignoring case |
| OBS003 | A pod with Kubernetes evidence matches both a down target and a log signal by namespace and exact name in the same batch |
| CLOUD001 | A selected provider reports one or more failed or impaired VMs |
| CLOUD002 | One or more VM states cannot be confidently classified for a selected provider |
| LNX001 | The selected systemd unit is not both loaded and active |
| LNX002 | `df -Pk /` reports at least 90% usage on the root filesystem |
| LNX003 | Linux PSI `some` over 60 seconds is at least 50% for CPU or 10% for memory or I/O |

The [Linux fixtures](../examples/linux) pair an incident with a healthy host. The incident produces `LNX001`, `LNX002`, `LNX003` in order. The healthy case produces no findings. A missing pressure file is an incomplete check, not zero pressure. See [SSH diagnostics](ssh.md) for the live test and threshold interpretation.

The [v1.6 Ubuntu integration](https://github.com/sugarisbad/OpenDevOps/actions/runs/49110642871) used a temporary loopback OpenSSH daemon. Unknown and mismatched keys failed before authentication. Trusted collection matched the actual `systemd-journald.service`, root filesystem and PSI readings. A separate Windows x64 smoke test used the published binary, OpenSSH 9.5p2 and a temporary AsyncSSH 2.24.2 server returning synthetic data. With spaces and an interior tilde in the paths, cancellation and a mismatched key each resulted in zero remote commands. The trusted run executed the three expected commands.

The [six cloud fixtures](../examples/cloud) represent 16 VMs. AWS has a failed system check on a running instance, Azure has a provisioning failure, and Yandex Cloud and Selectel each report an error. VK Cloud has an unknown state. Google Cloud includes stopped and provisioning instances without a finding. The [combined replay](cloud.md) emits four `CLOUD001` and one `CLOUD002`. Each rule counts affected provider scopes, not individual VMs. These synthetic tests do not establish live account access or guest health.

On Windows x64, the v1.5 candidate also invoked OpenStackClient 10.7.0 against a temporary loopback identity and compute API with two project profiles. The Selectel test profile returned `ACTIVE` and the VK Cloud test profile returned `ERROR`. Only VK Cloud produced `CLOUD001`. The request trace showed separate authentication and server lists, with no image or flavor lookups. The Yandex Cloud CLI 1.52.0 check only validated command flags with `--help`. No production API or cloud credentials were used.

The [telemetry replay](observability.md#replay-a-synthetic-outage) uses the 15 minutes ending `2026-01-15T12:15:00Z`. Four cases cover isolated telemetry, a matching rollout, a different namespace and recovery. The six-source replay expects `HELM001`, `POD001`, `POD003`, `OBS001`, `OBS002` and `OBS003` in order. A recovered scrape and empty Loki and Grafana responses produce no findings. Empty data does not establish health. The transport tests use local HTTP servers to verify request scope, timeout handling, response limits and credential isolation.

Review locations are new-file line numbers. Diagnostic locations refer to the first occurrence of each symptom in a log, or the affected resource in a live snapshot. `kubectl get pods` only exposes current tabular statuses. Use a saved event log for details like scheduling failures. The Helm adapter uses the first page of `helm list --failed --pending -o json`.

## What these tests establish

The fixtures are regression tests for known patterns. They are small, hand-authored and visible during development. Their pass rate is not a production accuracy estimate. Tests for the AI adapter use a simulated HTTP response to check the payload boundary and token accounting.

## Which check comes first?

The [local triage pilot](../evaluations/triage/README.md) compares three ways of choosing between two findings. Across 10 synthetic incidents presented in both orders, the first reported finding matched the label in 10/20 trials, a workload-first heuristic in 18/20, and FLAN-T5-small in 8/20. The [full results](../evaluations/triage/results.json) include every prompt, response and token count. This experiment runs separately from Go tests and does not measure OpenAI performance.

Future work: have independent reviewers grade the usefulness of free-form verification steps, unsupported claims and unnecessary changes on a more diverse set of incidents.

## Investigation loop

Run the [scripted comparison](../cmd/opendevops/agent_test.go) without API credentials or a cluster:

```sh
go test -v -run '^TestAgent' ./cmd/opendevops
go test -v -run 'Tools|InspectArguments' ./internal/advisor
```

Both paths use **“Investigate the failed Helm release”** and the [same rollout snapshots](../examples/rollout). Single-turn offline matching selects Helm and reports `HELM001`. A local HTTP test double requests Helm, then requests pods and events after receiving the failed-release count. Two confirmations and three model requests produce `HELM001`, `POD001` and `POD003`. Declining the second batch preserves the Helm report and prevents pod collection and the third request.

This tests the transport, scope limits, consent, evidence boundary and control flow. The follow-up choice is scripted. It does not show that a model chooses the right checks or outperforms a single request: asking for a rollout directly also finds all three signals. The adapter tests use simulated responses for both API formats.

### Local smoke test

On Windows x64, a manual test used llama.cpp `b13171`, Qwen2.5 0.5B Instruct `Q4_K_M`, a 4,096-token context and temperature zero. The server exposed the model as `qwen2.5:0.5b`. With the rollout snapshots and `--namespace staging`, the request `Inspect pods and events to find a possible resource issue.` proposed pods and events, followed by releases, then returned text. `Investigate the failed rollout` grouped all three checks into one batch. Even a request to check Helm first sometimes produced a single combined batch. These observations verify local function calling, not adherence to a preferred order or the correctness of advice.

## Session continuity

The [native installation test](../scripts/test-install.py) checks that a default chat creates no session directory, then saves a rollout, inspects the file, resumes in another process, withholds confirmation from `/rerun` and deletes the snapshot. [CLI tests](../cmd/opendevops/sessions_test.go) cover changed counts, immutable saves and historical context sent to a simulated provider. [Storage tests](../internal/session/store_test.go) check expiration boundaries, invalid data and isolation.

A Windows smoke test used v1.2.0 to configure the local server above in a temporary profile. The v1.3.0 candidate saved an offline investigation of `Почему упал деплой?` and resumed it in a separate process. Qwen answered `Which historical findings should I recheck?` with only `Prioritize read-only verification.` (136 input and 7 output tokens). This verified the connection but gave no finding-specific advice. A confirmed offline `/rerun` showed `HELM001`, `POD001` and `POD003` each at `1 -> 1`. The saved provider configuration remained byte-identical.

## Cluster provisioning

Run `go test -run 'Provision|Cluster|Bootstrap|YC' ./internal/change ./internal/source ./cmd/opendevops`. A simulated cloud loses a create response and a delete response. Recovery must preserve the operation key, reject changed inputs and stale approvals, and remove only the recorded resources in reverse order. A competing writer cannot acquire the stack lock. A failed readiness check must not report a verified cluster.

The [operator guide](provision.md) describes the separate live exercise. Offline tests do not establish that a specific Yandex Cloud folder has the necessary privileges, quotas, image availability or Kubernetes version. Track live evidence for each mode in [#34](https://github.com/sugarisbad/OpenDevOps/issues/34).

## Guided setup

Run `go test -run 'Install|Connection|Connect|SavedGrafana|Wizard' ./cmd/opendevops ./internal/source`. These tests use isolated settings, an in-memory credential store, mock CLIs and temporary HTTP servers. They check package selection and refusal, exact argument lists, credential isolation, scoped overrides, optional sign-in and replay exclusions. The Grafana test verifies a hidden token on the configured origin and its absence on another origin.

The [Linux terminal test](../scripts/test-setup.py) skips installation, saves AWS and Grafana settings, declines a live read and verifies reuse on the next launch. A separate [Debian container test](../scripts/test-install-tools.py) declines Git, confirms OpenSSH Client and checks rediscovery. The [kind test](../scripts/test-scale.py) removes `KUBECONFIG` from a subprocess and reads pods and events through the saved file, context and namespace. These checks do not establish production IAM access or package availability in every repository.

## Local tool discovery

Run `go test -count=1 -run 'Tool|Override' ./internal/source ./cmd/opendevops`. These tests use temporary directories, invalid and stale paths, and a stand-in executable. They check the selection order, configuration boundaries and the client identity used in scale reviews. An unavailable override must stop the operation even when another copy is discoverable.

On Linux, build `go build -o opendevops ./cmd/opendevops` and run `python3 scripts/test-setup.py`. The pseudo-terminal test supplies a relative path, corrects it, saves one override and launches the CLI again to ensure the tool prompt does not repeat. The [native install suite](../scripts/test-install.py) uses a Git override for the Dockerfile tests and checks reset. In the [kind suite](../scripts/test-scale.py) a tracing `kubectl` override takes precedence over the real `kubectl` on `PATH` for the three chat scenarios.

Discovery only checks files. This is not a compatibility test for every client version or an authentication check for a user's cluster or cloud account.

**v2.2.0 results:** [Linux terminal setup](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128898336), [five native installations and upgrades](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128917365) and [three chat scale scenarios using a kubectl override in kind](https://github.com/sugarisbad/OpenDevOps/actions/runs/49128898454) passed. On Windows, a Helm stand-in under a path containing spaces produced a failed-release finding. Moving the file invalidated the override; resetting the path restored discovery.

## Conversational workflows

Run `go test -count=1 -run 'Workflow|ChatScale|ChatReport|ChatFix|ChatSettings' ./internal/planner ./internal/advisor ./cmd/opendevops`. [Bilingual cases](../internal/planner/workflows_test.go) exercise local dialog names and unrelated or negated phrases. The [CLI tests](../cmd/opendevops/chat_workflows_test.go) check that explicit fields override prose, snapshot chats block scaling, and an inspection cannot escalate to a dialog on a later turn. The provider tests reject mixed, duplicate and parameter-bearing proposals.

The [native acceptance suite](../scripts/test-install.py) runs Russian and English dialogs in one process, verifies a Dockerfile proposal against committed content and checks upgrades from the previous release pinned in the script. The [kind driver](../scripts/test-scale.py) traces three chat paths: decline before any live read, decline the exact review after one read, and approve a verified conditional scale from two to three desired replicas. These test operator controls, not pod readiness.

**v2.1.0 results:** [All three kind chat scenarios](https://github.com/sugarisbad/OpenDevOps/actions/runs/49126066594) and [five native upgrades from v2.0.0](https://github.com/sugarisbad/OpenDevOps/actions/runs/49126144837) passed.

On Windows, a local llama.cpp server with Qwen2.5 0.5B Instruct Q4_K_M (4,096 context, temperature zero) proposed the scale dialog from an English `/agent` request and the CI dialog from a Russian one. The operator declined the live read and supplied `examples/ci/failed.json` for the CI report. Normal model routing also proposed scaling. Both walkthrough tables were replayed offline. These are smoke tests, not estimates of accuracy on arbitrary requests. No live OpenAI generation was tested.

## Incident workflow

The v2 evaluation separates **desired capacity** from **application health**. It tests a known target of three desired replicas against a Deployment initially requesting two. It does not evaluate whether scaling would fix an arbitrary outage.

**v2.0.0 results:** [All six kind scenarios passed](https://github.com/sugarisbad/OpenDevOps/actions/runs/49121496820). [Five native runners](https://github.com/sugarisbad/OpenDevOps/actions/runs/49121558004) verified upgrade from v1.9.0, resume of a session saved by the old binary, Russian-language snapshot replay and refusal of snapshot remediation. A separate Windows check used llama.cpp and Qwen2.5 0.5B Instruct to produce independent rollout and telemetry explanations from the replay. No production cluster or OpenAI generation was used.

1. Run the [snapshot replay](incidents.md#replay-an-incident-offline) with the bundled data. Expect `diagnosed`, `observed: 2`, `desired_delta: 1`, rules `POD001`, `POD003`, `HELM001`, `OBS001`, `OBS002` and one `OBS003` correlation. Snapshot remediation is rejected. No credentials are needed.
2. Run `go test -count=1 -v -run '^TestIncident' ./cmd/opendevops` and `go test -count=1 -v -run '^TestRunObserved' ./internal/change`. The [CLI harness](../cmd/opendevops/incident_test.go) uses a test executable as kubectl for diagnostic reads and an in-memory Scale with conditional writes. It covers initial collection failure, replacement during diagnosis, refusal, uncertain writes, conditional recovery, failed follow-up after verification, and a successful comparison. The simulated symptom change tests reporting, not causation.
3. For the Kubernetes test, run the [Scale integration workflow](../.github/workflows/scale-integration.yml) via `workflow_dispatch` on a fork. The [test driver](../scripts/test-scale.py) refuses non-fixture kubeconfigs. It creates a disposable kind cluster, uses a named Scale role for conditional patches and injects one failed verification read for the rollback case. The workflow summary lists each checked outcome.

| kind scenario | Expected exit | Diagnostic passes | Final desired replicas |
|---|---:|---:|---:|
| Read-only diagnosis | 0 | 1 | 2 |
| Wrong approval ID | 2 | 1 | 2 |
| Annotation between diagnosis and review | 2 | 1 | 2 |
| Annotation after approval | 2 | 1 | 2 |
| Failed verification read, guarded rollback | 2 | 2 | 2 |
| Verified change | 0 | 2 | 3 |

The Deployment controller is disabled in this fixture to avoid uncontrolled resource-version changes. The test verifies real API reads, patch preconditions, final desired counts, repeat diagnostics and redacted audit events. It does not verify scheduling, readiness, service availability, production incident resolution or model accuracy.

## Specialist teams and MCP

The [v1.9.0 native suite](https://github.com/sugarisbad/OpenDevOps/actions/runs/49118752765) ran team refusal and replay on five targets using rollout, telemetry and Linux snapshots. The [CLI tests](../cmd/opendevops/team_test.go) pair a `deployed` Helm status with pod failures and check both the conflict count and the OBS003 match. A loopback model stub checks that separate specialist requests do not receive each other's counts, replies or resource identifiers. A missing pod snapshot preserves independent findings and prevents model calls.

The [official Python SDK test](https://github.com/sugarisbad/OpenDevOps/actions/runs/49118679371) uses `mcp==1.30.0` and synthetic snapshots. It checks tool discovery, exact aggregate results, invalid and cross-role requests, and shared budget exhaustion. [Go tests](../internal/mcp/server_test.go) cover protocol negotiation, malformed messages, cancellation and bounds. Reproduce the client check in a Python 3.12 virtual environment with `python -m pip install mcp==1.30.0` and `python scripts/test-mcp.py PATH_TO_OPENDEVOPS`.

Additional Windows release checks exercised 18 snapshot checks across five MCP roles using protocol `2025-11-25`. A local llama.cpp server with Qwen2.5 0.5B Instruct returned two separate explanations for rollout and Linux specialists. This confirms local integration, not the accuracy of generated advice or OpenAI availability.

## Dockerfile fixes and draft pull requests

The [v1.8.0 native checks](https://github.com/sugarisbad/OpenDevOps/actions/runs/49115566804) used [disposable Git repositories](../scripts/fix_fixture.py) on five targets. Each had different committed, staged and unstaged Dockerfiles. The CLI selected the committed line, tested the patch on a private copy and left the checkout and index intact. These tests use a synthetic digest and do not build or pull an image.

[Publication tests](../internal/change/fix_test.go) cover replay, refusal, expiry, cancellation, audit failure, collisions and ref drift. [Transport tests](../internal/source/fix_github_test.go) simulate GraphQL responses including partial failures and mismatched commits. During release preparation all four operations were checked against the public GitHub GraphQL schema and the read query was exercised against GitHub.com for existing and absent refs. The new CLI's mutations were tested with simulated responses, not live writes.

## Guarded scale execution

The [v1.7.0 integration run](https://github.com/sugarisbad/OpenDevOps/actions/runs/49112822840) used Terraform 1.17.3 and ansible-core 2.20.12 on Ubuntu 24.04 with a disposable kind cluster. The [harness](../scripts/test-scale.py) exercised nine scenarios per engine: offline preview, changed Deployment version, refusal, SIGINT, modified workspace, modified executable, engine failure, conditional recovery and verified success.

The harness checked that a successful patch changed desired replicas from 2 to 3. For recovery it forced a verification read failure and checked both patches against the observed UID, version and count. The reverse patch restored 2 replicas using the version returned by the first patch. These tests cover the built-in templates and the scale subresource, not general Terraform projects, remote Ansible inventories or pod readiness.

The [five native targets](https://github.com/sugarisbad/OpenDevOps/actions/runs/49112886968) exercised offline previews. A separate Windows x64 test ran Terraform 1.17.3 with a simulated `kubectl` and verified that changes to the saved plan or reported client version stopped execution. These execution tests are separate from the 42 diagnostic fixtures.

## Live telemetry smoke tests

The v1.4.0 development builds were tested on Windows x64 against three separate, temporary loopback services. The tests used vendor binaries verified against published SHA-256 digests, namespace `staging`, a one-minute window and a limit of five. Each plan was confirmed separately.

| Service | Synthetic input | Result |
|---|---|---|
| Prometheus 3.17.0 | A target labeled `namespace=staging` and `pod=checkout-76bc6` returned HTTP 503 | One series, one pod with a failed scrape, `OBS001` |
| Loki 3.7.11 | One error line and one healthy line for the same pod | One matching line, `OBS002`, no raw log text in the report |
| Grafana 13.3.2 | One annotation with tags `namespace:staging` and `pod:checkout-76bc6` | One annotation, one tagged pod, no finding or annotation text |

These runs tested individual HTTP adapters. The [six-source correlation test](observability.md#replay-a-synthetic-outage) used saved fixtures. No production cluster, remote authentication or multi-tenant gateway was involved.

## Regional release checks

Run go test -run Regional ./... for [regional checks](regional.md). The release fixture joins cluster, controller ownership, image pull and pipeline evidence. The corresponding log-only case exercises POD002 independently. No new v1 rule ID is introduced.

Run `go test -run RegionalAgent ./cmd/opendevops` to check regional parity, approval, isolation, redaction and multi-step tool selection with a scripted loopback model. This checks the protocol, not the quality of a real model.

### Release evidence matrix

Run `go test -run TestRegionalIncidentMatrix -v ./internal/analysis`. Nine synthetic cases cover failure, healthy state, nonmatching SHA, IAM refusal, missing topology, unavailable collection, changed observations, duplicate pipeline identity and ambiguous cluster. The priority is a suggestion for what to check next. Each suggestion references its exact source and state. No test asserts actual service recovery or the accuracy of free-form generated prose.

## Alert replay matrix

Run `go test -count=1 -v ./internal/analysis -run 'TestAlert(Matrix|Storm)'`. The matrix crosses six states (active, suppressed, expired, unknown, empty and duplicated), eight telemetry subsets and three scopes. The first 96 cases use matching or unrelated pods. Reserve the final 48 mixed-pod cases for regression evaluation (Loki from a different pod). All expectations are public. This split is not a blind benchmark. Empty input represents no active signals, without asserting system health.

48 cases require exactly one incident and the expected next check. 96 require abstention. Every case rejects canary exposure and recovery wording. A separate 1000-row replay requires one incident and 999 duplicates. No model, tools, paid services or mutation paths run in this analysis test. Measure time separately from compilation. Model cost, unsupported claims and operator outcomes remain unmeasured.

## Frozen first-check benchmark

Run `python3 evaluations/first_check.py ./opendevops` with a trusted binary. [Casebook](../evaluations/first_check.json) SHA-256 after LF normalization is `17962e57c70781bf540bd8cca1d689b43e3b8e29fdbb6d237d990294f6fbe1ec`. Twenty synthetic families each use three prefixes and two orders. The 14 development families and six held-out families do not overlap. Labels prioritize the active blocker, an explicit causal failure over a generic symptom and abstention when history is stale or attribution is missing. Labels are public, hand authored and withheld from the prediction function. This is not a double-blind or independently adjudicated field study.

The baseline takes the first finding returned by diagnose. No finding counts as abstention. The [runner](../evaluations/first_check.py) scored 54/84 development variants and 12/36 held-out variants with 12 false priorities on the held-out cases. Median Windows process-inclusive times were 430 and 449 ms respectively on the local ca28797 binary. These timings are machine-specific. Two held-out families require information unavailable from isolated rule titles. Treat stale evidence and absent workload attribution as open limitations.

For a separately verified, free, local OpenAI-compatible model, append `--model MODEL --local-port 1234 --allow-local`. This authorizes the harness to answer the local advisory prompts for this synthetic set only. No raw text, expected labels or credentials go to the model. Only cases with multiple detected IDs call ru triage. Other cases retain the baseline. Invalid replies count as errors. A loopback address does not guarantee that a server itself stays offline, so independently check its configuration. No model was available for the recorded baseline. Model latency, cost, unsupported claims, recovery accuracy and unsafe action rates are not established by this priority benchmark.

## Priority development boundary

The original 54/84 and 12/36 first-finding results and 12 held-out false priorities remain frozen. Do not optimize against that exposed set. The optional structured path adds information and cannot be compared as if it used only plain log text. Development fixtures are in [CLI tests](../cmd/opendevops/priority_test.go). Freeze the implementation before generating separate qualification cases. Detection rules and catalog IDs remain unchanged.

## Sealed snapshot qualification

The diagnosis code was committed as bcbcb1310a3e1e0b9c7768e051dc6455b5e84689 before generating this new corpus. [Inputs](../evaluations/priority_inputs.jsonl) and [gold](../evaluations/priority_gold.jsonl) are separate LF-normalized files with SHA-256 pinned in the [scorer](../evaluations/score_priority.py). Run `python3 evaluations/score_priority.py ./opendevops`. It reads labels only after collecting all responses. The files are public after publication. The synthetic protocol was authored internally, with no independent human adjudication. Do not reuse it as an unseen set after tuning.

Sixteen families have eight cases each. Gold codes 0 through 3 contain an active signal alone, repeated with old noise, with another workload or with another revision. Codes 4 through 9 require fresh evidence after stale, rotated, future, conflicting health, missing provenance or unverified reports. Codes 10 and 11 contain explicit current health and unrelated history. Code 12 has concurrent blockers. Code 13 pairs a workload symptom and a Helm wrapper. Code 14 has a collection gap. Code 15 uses varied failure wording. Workload identifiers, source names, observation order, ages and distractors were randomized before scoring.

Compare priority or abstention separately from exact state. The original first-finding method sees shuffled plain lines. The scoped method also receives identity, revision, clock and state. Its results measure a different information budget. The optional local pilot ranks only the same detected IDs available from the plain lines and inherits first-finding output for zero or one ID. Invalid responses count as misses. Its call-only subset is reported separately. This is not an autonomous agent safety test. There is no deployment, recovery or free-text answer channel in the scorer.

[Disposable pilot](../.github/workflows/priority-pilot.yml) uses the official [Qwen2.5 0.5B Instruct Q4_K_M](https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/tree/9217f5db79a29953eb74d5343926648285ec7e67) under Apache-2.0 with [llama.cpp b6000](https://github.com/ggml-org/llama.cpp/releases/tag/b6000) under MIT. Download limits and checksums are enforced before startup. The process runs on CPU on a public repository Linux runner for at most six minutes, binds to loopback and receives catalog IDs and titles only. No artifact publication or paid endpoint. Prefer the job log for precise timing, invalid responses and coverage. A failed download or startup is not a model score.

On Windows the frozen scoped implementation matched the required state and priority in 126/128 cases. It chose 46/48 required priorities correctly, missed two and issued no wrong or false priority. The other 80 required no priority. First finding on plain lines selected 36 correct, ten wrong, two missed and 80 false priorities. Median times including process startup were 468 ms scoped and 422 ms plain. These results do not establish production accuracy. Preserve the two misses for analysis and use a new test set for future revisions.
