# Regional release checks

[Knowledge base](README.md) · [VM inventory](cloud.md) · [Delivery](delivery.md)

This source build adds an independent CLI report. Existing plan, MCP and JSON v1 reports are unchanged. No model, write operation, cloud provisioning or registry login is involved.

## Try the synthetic incident

From the repository root with Go 1.26 or newer, run these commands. On Windows, use .\opendevops.exe instead of ./opendevops.

~~~sh
go build ./cmd/opendevops
./opendevops ru capabilities --json
./opendevops ru inspect --snapshot examples/cloud/ru-release.json --json
./opendevops ru inspect --snapshot examples/cloud/ru-release.json --fail-on-finding
./opendevops ru inspect --snapshot examples/cloud/ru-selectel.json --fail-on-finding
~~~

The Selectel example passes all six checks. The Yandex fixture includes a healthy control plane and group, the desired image digest, an image pull failure and a failed GitFlic pipeline. A newer success belongs to a different commit. These are independent observations. An operator supplies the expected SHA and digest. The check cannot attest that this pipeline built this image or that a registry contains it.

The snapshot contains scope and evidence. The example defines the accepted structure. For Selectel use the unwrapped cluster object (id, status, kube_api_ip) and groups with cluster_id. For standalone CI keep only project and sha in scope and pipelines in evidence. Use synthetic or minimized input, never store actual kubeconfig, credentials or full production dumps. Files and stdin are limited to 2 MiB. A snapshot is never combined with live flags. Snapshot scope is data only.

## Capability matrix

Use ru capabilities for the machine-readable equivalent with --json. Verification on 2026-12-26 used local fixtures and loopback TLS, without provider or runner access.

| Interface | Mode | Minimum access and boundary | Verification |
|---|---|---|---|
| ru inspect --snapshot | offline | Local JSON, no credentials | TestRegionalCLI |
| ru inspect --provider yandex | read | Cluster.Get and Cluster.ListNodeGroups, IAM token | TestRegionalManaged |
| ru inspect --provider selectel | read | Project-scoped IAM, MKS v2 cluster and node groups | TestRegionalManaged |
| ru inspect with --context | read | Trusted kubectl and namespace-scoped Deployment get, ReplicaSet and Pod list | TestRegionalIdentity, TestRegionalContext |
| ru inspect --project | read | GitFlic Enterprise project pipelines | TestRegionalPagination |
| ru gitverse | export | Static YAML on stdout. Review before installing | TestRegionalCLI |
| infra and delivery | export | Separate local export approvals | [Infra](infra.md), [Delivery](delivery.md) |
| provision and change scale | write | Outside ru. Existing explicit approvals apply | [Provisioning](provision.md), [Scale](changes.md) |

## Preview and controlled reads

These are POSIX shell examples with synthetic IDs. Use your own explicit scope. No remote request occurs until you add --run and type yes. The prompt goes to stderr. Input values, credentials, response bodies and provider diagnostics are excluded from the output. Only use trusted operator-configured HTTPS endpoints, kubeconfig and kubectl plugins. Do not load environment variables from an untrusted project.

~~~sh
./opendevops ru inspect --provider yandex --cluster aaaaaaaaaaaaaaaaaaaa
./opendevops ru inspect --provider selectel --cluster 11111111-2222-3333-4444-555555555555
./opendevops ru inspect --project 42 --sha bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
./opendevops ru inspect --provider yandex --cluster aaaaaaaaaaaaaaaaaaaa \
  --context lab --namespace demo --deployment api --container app \
  --digest sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc \
  --project 42 --sha bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb --json
~~~

Supply credentials through a trusted process environment only for the duration of the live command. Avoid shell history. Never include tokens in flags or base URLs.

* Yandex uses OPENDEVOPS_YC_IAM as a bearer token at the fixed [cluster endpoint](https://yandex.cloud/ru/docs/managed-kubernetes/managed-kubernetes/api-ref/Cluster/get) and [group endpoint](https://yandex.cloud/ru/docs/managed-kubernetes/managed-kubernetes/api-ref/Cluster/listNodeGroups). Grant only cluster and group reads. Eight pages of 50 at most. Repeated page tokens fail closed.
* Set OPENDEVOPS_SELECTEL_MKS to the trusted regional [MKS](https://docs.selectel.ru/api/managed-kubernetes/) base URL including /v2 from your service catalog. OPENDEVOPS_SELECTEL_IAM must be a [project-scoped token](https://docs.selectel.ru/en/api/authorization/). Reads /clusters/{id} and /clusters/{id}/nodegroups. The documented group operation returns a single collection.
* Set OPENDEVOPS_GITFLIC_URL to your trusted [Enterprise](https://docs.gitflic.ru/latest/api/gitlab/intro/) installation root without /api/v4. OPENDEVOPS_GITFLIC_TOKEN is sent as PRIVATE-TOKEN. The [pipeline list](https://docs.gitflic.ru/latest/api/gitlab/cicd/) is filtered by full SHA, ordered by descending ID, bounded to eight pages. The highest matching numeric ID wins. Numeric project IDs avoid encoded-slash routing. No jobs, logs or variables are requested.
* With all five workload flags, kubectl reads the minified server address first. It must match a Yandex endpoint or Selectel kube_api_ip over HTTPS. Proxies and DNS aliases may fail closed. This is an address check, not a cryptographic identity proof. Avoid overlapping private IP ranges and insecure TLS settings. Lists are namespace-wide and bounded. Only controller UID links from the selected Deployment through ReplicaSets count. A different runtime digest is unverified because a platform manifest can differ from an OCI index. No registry requests are made.

Each HTTP read has an eight-second timeout and 2 MiB response limit. The combined live budget is 40 seconds. Redirects are refused. Unauthorized, forbidden, not_found, rate_limited, timeout, unavailable, incomplete and unknown states are not successful checks. Missing endpoint or token yields configuration. Check the access scope before retrying. Results use command, mode and checks with source, state and optional next. Exit 0 means a report or preview was produced. Use --fail-on-finding for exit 1 on any non-ok observation, including missing evidence. Exit 2 denotes invalid input, refusal or command failure. Never use preview as a CI gate.

## GitVerse workflow export

Run ./opendevops ru gitverse and inspect stdout. Save as UTF-8 in a new .gitverse/workflows/opendevops.yaml only after review. The [GitVerse quick start](https://gitverse.ru/docs/cicd/quick-start/) documents push, ubuntu-latest and checkout@v4. The runner must already have a trusted opendevops binary on PATH. Adapt the runner label and pin checkout to a reviewed immutable revision before production. The template reviews HEAD against its first parent, not an entire multi-commit push. No checkout publishing, workflow activation or remote runner test is performed.

## Investigate a regional release from chat

Use one question, an explicit provider and a single trusted local file. Run from the repository root.

~~~sh
opendevops chat --agent --provider offline --regional-snapshot examples/cloud/ru-release.json "Why did this rollout fail?"
opendevops chat --agent --provider local --regional-snapshot examples/cloud/ru-selectel.json "Проверь состояние релиза"
~~~

Type yes to read the file. Offline mode prints deterministic observations and next steps, without interpreting the question. For model guidance, configure a [local tool-capable model](chat.md) or explicitly select openai. The question is sent verbatim, so omit secrets and identifiers. The model can request release_cluster, release_workload and release_pipeline once each. It sees only the requested source and status labels from the snapshot. One approval covers the single file and up to four model calls over five minutes. No saved targets, workflow, arbitrary file, stdin snapshot, live infrastructure access or session persistence is available in this mode.

A failed pipeline and an image pull error can coexist without a causal link. A healthy snapshot cannot establish current health. Use ru inspect --fail-on-finding for automation. A chat exit of zero means the investigation completed, even when it found problems.

## Explicit live investigation

Use a trusted scope file containing only the flat scope object from the snapshot example, without evidence or credentials. For example, a pipeline-only scope is:

~~~json
{"project":"42","sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
~~~

For a cluster, supply provider and cluster. For a workload also supply context, namespace, deployment, container and digest. Review the [connection requirements](#preview-and-controlled-reads). Do not use untrusted kubeconfig plugins or environment overrides. The model provider and infrastructure scope are separate. Offline as a model provider disables model calls. An explicit live scope still requests infrastructure access.

~~~sh
opendevops chat --agent --provider offline --regional-live scope.json --regional-recheck "Check release"
~~~

The first confirmation reads the file. Each service requires its own confirmation, including on the optional second pass. Review the exact targets shown locally. Denial stops the investigation. The scope is pinned in memory and re-read before the second pass. One pass has 40 seconds including service prompts. Repeated reads stop on authorization, rate limit or identity failures. Two observations are the maximum. A changed status does not prove service recovery. No mutation or automatic retry is supported.

## Pause, revalidate and bound a task

~~~sh
opendevops chat --agent --provider offline --regional-snapshot examples/cloud/ru-release.json --regional-pause task.json "Check release"
opendevops chat --agent --provider offline --regional-snapshot examples/cloud/ru-release.json --regional-resume task.json "Check again"
~~~

Pause at the collection boundary before any inference. Use a new file in a private directory. The one-hour comparison record holds hashes, counts and UTC collection time. It stores no approval, credentials, question, raw evidence or model response. Hashes are linkable. Keep the file private and delete it when finished. A checkpoint is an untrusted comparison hint, not a signed audit record. Resume requires explicit scope, a new question, fresh confirmation and fresh reads. The CLI rejects changed identity or expired records. It never trusts saved content to select tools. Collection time for snapshots is the read time, not the source event time.

Each invocation runs at most five minutes, two live passes and four model calls. Lower the call limit with --regional-calls. Set --regional-output-tokens up to 3600. The agent reserves 900 generated tokens per request. The question is bounded to 16 KiB. The optional --regional-max-micros limit uses micro-USD. Set zero to prohibit all model requests or supply --regional-call-micros as a conservative cost ceiling per call including input. For example 10000 and 4000 allow two calls. The default monetary cap is unset. This is a local reservation based on your declared ceiling. Enforce an actual billing limit with the provider. The CLI cannot verify model pricing or meter remote invoices. Budget exhaustion keeps local observations and returns exit 2. Ctrl+C cancels the investigation. New invocations get new budgets.
