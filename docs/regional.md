# Regional release checks

For the [current contract matrix](#self-hosted-contract-review), distinguish API reads, imported snapshots, configuration generation and lab-only operations. Hosted accounts remain unverified.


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


## Image and provider checks

These independent commands return normalized JSON. Exit 0 indicates a positive match within the documented scope, 1 denotes unmatched or incomplete evidence and 2 denotes invalid or cancelled input. They never authorize changes. Only use trusted local credentials and review each network prompt. Production accounts were not used in tests.

### OCI digest verification

Use `opendevops image-check < examples/cloud/image-check.json` or pipe `Get-Content -Raw examples/cloud/image-check.json` to the command on PowerShell. The [example](../examples/cloud/image-check.json) carries the original manifest bytes as a JSON string. The 2 MiB input limit includes escaping. Reformatting those bytes changes the digest. Supply the CI digest, exact pinned Deployment image and matching container imageID from the same workload and rollout. The operator establishes that association. The tool does not attest the build or read the workload itself.

For an anonymous [OCI manifest GET](https://github.com/opencontainers/distribution-spec/blob/main/spec.md) use `opendevops image-check --run --repository cr.yandex/REGISTRY/IMAGE --ci DIGEST --deployment REPO@DIGEST --runtime REPO@CHILD_DIGEST --os linux --arch amd64` with actual lowercase repository values. Only cr.yandex, ghcr.io and registry-1.docker.io are supported. No credentials, redirect following, tag resolution, token exchange or layer downloads. Private registries can return unauthorized. Use offline evidence in that case.

A match requires the SHA-256 of the returned index bytes to match CI, a matching Deployment pin, exactly one [platform descriptor](https://github.com/opencontainers/image-spec/blob/main/image-index.md) including variant if specified, and the runtime image reference pinned to that descriptor. Bare config IDs, missing platforms, ambiguous descriptors and standalone image manifests cannot establish a full platform match. Child manifest content and signatures are not verified.

### Yandex Cloud

`opendevops yc-check --kind KIND --folder FOLDER_ID --id ID` reads one target using OPENDEVOPS_YC_IAM. For resource metadata both the returned ID and folder must match. Outputs exclude names, descriptions, labels, keys and payloads.

| Kind | Contract and limits |
|---|---|
| service-account | [Get account](https://yandex.cloud/en/docs/iam/api-ref/ServiceAccount/get) verifies visibility only, without inferring effective roles |
| lockbox | [Get secret metadata](https://yandex.cloud/en/docs/lockbox/api-ref/Secret/get) reports ACTIVE or INACTIVE and never requests a payload |
| postgresql | [Get cluster](https://yandex.cloud/en/docs/managed-postgresql/api-ref/Cluster/get) requires RUNNING and ALIVE for success |
| metric | [Monium metric names](https://github.com/yandex-cloud/docs/blob/master/en/monium/api-ref/MetricsMeta/listMetricNames.md) takes an exact metric name as ID, filters by folder and compares names locally. Index visibility says nothing about freshness or metric values |

### Selectel and VK Cloud

`opendevops selectel-check --project UUID --cluster UUID` uses the existing Selectel regional base URL and token. It checks the exact cluster ID and project_id from the [MKS v2 response](https://docs.selectel.ru/api/managed-kubernetes/). Use ru inspect for control plane and node groups.

`opendevops selectel-check --domain HOST --bucket NAME --url ROOT` compares a credential-free bucket root with the exact regional S3 domain supplied from the trusted catalog using [Selectel addressing rules](https://docs.selectel.ru/s3/buckets/addressing-types/). Use simple lowercase DNS bucket labels. This is an offline URL check only. It cannot verify ownership, permissions or the catalog itself.

`opendevops vkcs-check < examples/cloud/vkcs-check.json` adds a narrow check for [VKCS Kubernetes v2](https://github.com/vk-cs/terraform-provider-vkcs/blob/v0.19.1/docs/resources/kubernetes_cluster_v2.md) to [saved-plan review](manual.md#saved-plan-risk). The [example](../examples/cloud/vkcs-check.json) intentionally fails. Public API endpoints with an empty allowlist or a /0, unknown scope and destructive plan findings block the review. This cannot establish network reachability, validate a provider binary or prove that a nonempty CIDR set is sufficiently restrictive.

## SourceCraft workflows and runs

`opendevops ru sourcecraft` exports YAML to stdout for review as [ .sourcecraft/ci.yaml](https://sourcecraft.dev/portal/docs/en/sourcecraft/ci-cd-ref/). Uses [task checkout](https://sourcecraft.dev/portal/docs/en/sourcecraft/ci-cd-ref/tasks) and a script cube. Supply a trusted Linux runner image with Git, mktemp and opendevops on PATH. As with GitVerse, only HEAD against its first parent is reviewed. Neither template has been run on a vendor runner.

`opendevops ru sourcecraft-status --snapshot build < run.json` reads [GetRun](https://sourcecraft.dev/portal/docs/en/api-ref/CICD/GetRun) JSON for the exact slug. Minimal example: `{"id":"1","slug":"build","status":"success"}`. For an approved anonymous GET use `opendevops ru sourcecraft-status --run ORG REPO SLUG`. The public [API 0.0.1](https://sourcecraft.dev/portal/docs/en/api-ref/) has no version segment in this route. Restricted runs may require a locally supplied export instead. No credentials, logs or workflow mutations. Success identifies a run only. Commit verification is always false because the documented response lacks a commit SHA. For GitFlic Enterprise the v4 pipeline check instead uses the exact SHA.

## Advisory rule prioritization

`opendevops ru triage --provider local --local-url http://127.0.0.1:1234/v1 --model MODEL CI002 ANS001` requests a single priority among 2-10 distinct catalog rule IDs. For a remote request use `--provider yandexgpt --folder FOLDER_ID` instead of local options, or `--provider gigachat`. Remote calls can incur charges. Check the full request displayed before confirming. Only built-in labels and IDs are used as evidence. Do not enter secrets in arguments.

* YandexGPT uses OPENDEVOPS_YC_IAM and gpt://FOLDER_ID/yandexgpt/latest with the [v1 completion contract](https://github.com/yandex-cloud/cloudapi/blob/master/yandex/cloud/ai/foundation_models/v1/text_generation/text_generation_service.proto) and [REST reference](https://github.com/yandex-cloud/docs/blob/17a6fe72bc043d3bf7fa58c5a86183af40f51d8c/en/ai-studio/text-generation/api-ref/TextGeneration/completion.md).
* GigaChat uses a short-lived OPENDEVOPS_GIGACHAT_ACCESS bearer token and GigaChat-2 with the [SDK v1 host](https://github.com/ai-forever/gigachat/blob/main/src/gigachat/settings.py) and [chat route](https://github.com/ai-forever/gigachat/blob/main/src/gigachat/context.py). OAuth exchange and certificate installation are outside this command. TLS verification remains enabled.

Only one complete assistant answer matching a supplied ID is accepted. Refusals, redirects, tool calls and unexpected text cannot trigger actions. No fallback or retry. Reported tokens and latency are observations, not price guarantees. The response is advisory. This command does not register remote models as general chat agents. Contract tests use TLS simulators and loopback only. Confirm current endpoint availability, model entitlement, billing and refusal semantics before adoption.

## Russian platform verification boundaries

- [ALT registry](https://docs.altlinux.org/ru-RU/platform/11.0/html/alt-platform/alt-registry.html) p11/alt 20261014 and [Astra Linux registry](https://wiki.astralinux.ru/kb/docker-obrazy-astra-linux-181671359.html) library/alse 1.7.5uu1 are digest pinned in [CI](../.github/workflows/ci.yml). A static CLI runs unprivileged without networking against userspace and projected procfs. The kernel is the runner's. Neither test validates systemd, SSH or distribution security policy.
- [RED OS downloads](https://redos.red-soft.ru/product/downloads/) provide installation options. No public equivalent container was verified. Obtain an authorized test image with a vendor checksum before a VM pilot.
- [Yandex node group listing](https://yandex.cloud/en/docs/cli/cli-ref/managed-kubernetes/cli-ref/node-group/list), [Selectel MKS v2](https://docs.selectel.ru/en/api/managed-kubernetes/), [GitFlic pipeline reads](https://docs.gitflic.ru/latest/api/gitlab/cicd/), [GitVerse workflow syntax](https://gitverse.ru/docs/cicd/docs/workflow) and [SourceCraft API](https://sourcecraft.dev/portal/docs/en/api-ref/) are reference contracts. Re-run scoped tests with `go test -count=1 ./internal/source ./internal/advisor ./cmd/opendevops -run 'Git[Ff]lic|Git[Vv]erse|Selectel|Source[Cc]raft|Yandex|VKCS|Giga[Cc]hat|Regional|Triage'`. Local simulations and published documentation do not verify access to hosted accounts.

## Regional support matrix / Проверка российских платформ

Hosted tests are deferred by owner decision. No hosted service in this table is live-verified. Contract means local simulated HTTP, fixture means local file or CLI simulation. Neither establishes production readiness.

Облачные проверки отложены по решению владельца. Реальные аккаунты для этих проверок не использовались. Contract означает локальный имитатор API, fixture означает файл или имитатор CLI.

| Platform | Evidence | Scope / Ограничение |
|---|---|---|
| Cloud.ru Evolution | fixture | Terraform VM plan only / no hosted API |
| MWS Cloud Platform | contract | Managed Kubernetes reconciliation / состояние сверки ресурсов |
| Timeweb Cloud | contract | Kubernetes inventory only / количество кластеров без оценки здоровья |
| Yandex Cloud, Selectel | contract | MKS read and optional NodeList fixture / чтение MKS |
| VK Cloud | fixture | OpenStack CLI and Nova detail fixture / без отдельного адаптера MKS |
| GitFlic | contract | Enterprise v4 pipelines by SHA and exact exported run / конвейеры по SHA |
| SourceCraft | contract | run by slug / без подтверждения SHA |
| GitVerse | fixture | workflow export and offline run pages, no hosted execution |
| Platform V | not implemented | no verified product-specific API / требуется контракт конкретного продукта |

~~~sh
opendevops ru fleet mws demo < examples/cloud/mws.json
opendevops ru fleet timeweb 42 < examples/cloud/timeweb.json
~~~

Add `--run` instead of redirection only to authorize a GET with a short-lived read token in `OPENDEVOPS_MWS_TOKEN` or `OPENDEVOPS_TIMEWEB_TOKEN`. Timeweb reads **account-wide** pages before local filtering. Never use it if that scope is unacceptable. Output contains counts only. 10 pages maximum, 100 records and 2 MiB per page, 20 seconds overall. Offline input must be a single complete response. The operator must establish its authenticity and freshness.

Для сетевого запроса замените перенаправление на `--run`. Timeweb запрашивает **весь аккаунт** и фильтрует по числовому проекту локально. При отсутствии project_id сбор прекращается. MWS принимает простой идентификатор проекта и только путь metadata.id вида `mk8s/projects/demo/clusters/test`. Это ограничение импортёра требует проверки на реальном ответе. Состояние OK не гарантирует доступность приложения. Неизвестные состояния входят в unknown. Не публикуйте исходные выгрузки.

Sources: [MWS ListMk8sClusters, OpenAPI 0.18.0](https://mws.ru/docs/cloud-platform/api/mk8s/operations/ListMk8sClusters.html), [Timeweb GetClusters](https://github.com/timeweb-cloud/sdk-go/blob/main/docs/KubernetesAPI.md#getclusters), [ClusterOut](https://github.com/timeweb-cloud/sdk-go/blob/main/docs/ClusterOut.md).

### Cloud.ru Evolution VM review / Проверка ВМ

~~~sh
opendevops ru cloudru-plan 405d8375-3514-45ef-a649-92f41d709523 < examples/cloud/evolution-plan.json
~~~

The fixture replaces one VM and returns exit 1. Feed a complete saved plan exported by `terraform show -json PLAN` via stdin, up to 2 MiB. Treat that stream as secret. Exit 2 means invalid or unsupported input. Exit 0 means no destructive actions or drift detected by the existing plan gate. It grants no permission to apply. The source address in a plan is a claim, not binary provenance.

Команда проверяет project_id ВМ до и после изменения по [официальному примеру Evolution](https://cloud.ru/docs/terraform-evolution/ug/topics/guides/vm_create_full). При неизвестном проекте, несовпадении или отсутствии ВМ возвращает 2. Для остальных ресурсов учитывается общий риск плана без подтверждения проекта. Пример возвращает 1 из-за замены ВМ. Это локальная проверка файла, без входа в Cloud.ru, запуска провайдера или apply.

## Check a release / Проверь релиз

~~~sh
opendevops ru release < examples/cloud/release-check.json
opendevops ru fleet vk demo < examples/cloud/vk-servers.json
~~~

The first command intentionally exits 1. The example links a GitVerse run to the expected commit, deployment and container digest. Its status is completed, so the outcome remains unknown. Exit 0 requires every reported check to be ok. Exit 2 rejects malformed input. The second command is inventory only. Its ready count denotes Nova ACTIVE, without a probe or Kubernetes membership check.

Первая команда ожидаемо возвращает 1. Сверьте ci.run и release.consistency отдельно. Совпадение SHA и образа ещё не доказывает успешную сборку. При несовпадении проекта, запуска, SHA, namespace или digest связь не подтверждается. Код 0 означает, что все представленные проверки прошли, код 2 означает ошибку чтения или формата. Вторая команда считает состояния ВМ в одном проекте OpenStack. ACTIVE не подтверждает работу приложения.

### Export contract / Как подготовить данные

Use the [example](../examples/cloud/release-check.json) as the local schema. The 2 MiB limit covers the entire input. Keep only the shown fields, strip credentials, environment values and personal data before storage. Capture all sources at the same time in a trusted environment. The tool checks consistency only. It cannot authenticate the origin, age, completeness or signatures of operator-supplied data.

1. Set scope from the intended target. For Yandex Cloud or Selectel use the corresponding inspect snapshot structure without evidence.pipelines. Supply complete ReplicaSet and Pod lists. Optionally include nodes.server and nodes.list from the same endpoint using `kubectl get nodes -o json`. [Node conditions](https://kubernetes.io/docs/reference/node/node-status/) cover Ready, memory, disk, PID and optional network pressure. Nodes are cluster-wide. Their absence skips that check.
2. Record build.provider, project, workflow, run (numeric ID), sha (40 lowercase hex) and digest (sha256) from the actual publishing job. Never derive the build record by copying the expected scope. The exact run can differ from the latest run inspected by ru inspect.
3. For [GitVerse](https://gitverse.ru/docs/developers/public-api/actions/api-get-repos-actions-workflows-workflow_id-runs) record owner/repo and workflow filename from the request path. Put complete response objects into ci.pages, up to ten pages of 100. Total count must match unique IDs. A fork, approval requirement or abbreviated commit cannot establish the link.
4. For GitFlic Enterprise v4 set project to the decimal project ID as a string, omit workflow and put arrays of pipeline rows into ci.pages (50 per page, include a final short or empty page). For SourceCraft provide ci.slug and one GetRun response in ci.pages. Its status is independent and linkage stays unverified.
5. For VK use a complete [Nova servers/detail](https://docs.openstack.org/api-ref/compute/) response for one project, up to 1000 VMs. Exports with pagination links are rejected. No VK-specific managed Kubernetes API is assumed.

Соберите снимок по примеру из одного доверенного окружения. В build запишите фактические данные задания публикации, включая номер запуска, SHA и digest. В scope задайте ожидаемые значения независимо. В ci.pages поместите страницы ответа GitVerse либо массивы GitFlic. Для SourceCraft передайте один ответ GetRun и ci.slug. Связь с коммитом останется неподтверждённой. Поле nodes необязательно и относится ко всему кластеру. Удалите секреты до сохранения. Лимит файла 2 МиБ. Подлинность и свежесть снимка проверяет оператор.

## Signed build evidence / Подписанная запись сборки

Native CLI, offline. Use a protected publishing job with an isolated signer. Anyone controlling the signer can assert a false identity. Never send a key to a pull request job or untrusted checkout. The CI smoke test uses a disposable key in process memory. It establishes no long-term trust.

~~~sh
# Publisher, in a trusted job with a protected PKCS#8 Ed25519 input
opendevops ru sign-build job.json manifest.json < "$SIGNING_KEY_FILE" > signed.json
# Verifier, choose exactly one mode with a pre-existing private state directory
opendevops ru verify-build expected.json trusted.pem signed.json used
opendevops ru release --verify expected.json trusted.pem signed.json used < release.json
~~~

Example job.json for a controlled GitVerse export (use actual values).
~~~json
{"provider":"gitverse","project":"demo/app","workflow":"ci.yaml","run":"50","sha":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","issuer":"team-a"}
~~~

The verifier supplies expected.json independently with the same identity fields plus digest (sha256: and 64 lowercase hex). Pin a separate SPKI Ed25519 public PEM per authorized issuer and project. Never use a key, policy or replay directory chosen by the sender. Hash the exact published bytes, up to 1 GiB. For OCI use the original manifest bytes including whitespace, not a tarball or reformatted JSON.

The local v1 envelope contains base64 payload and signature. Ed25519 covers ASCII opendevops.build.v1, a zero byte and the exact payload bytes including Unix issued time. The verifier rejects future timestamps and ages over one hour. One successful verification consumes provider/project/workflow/run via exclusive file creation, even when another workload check fails. Retain the same trusted local directory across invocations. Different stores, deleted markers, clock changes and malicious administrators are outside the guarantee. No online revocation, transparency log or SLSA certification. Unsigned ru release remains a consistency check only.

### CI inputs / Источники полей

Generate JSON with a serializer, never interpolate event data into a shell command. In a protected job use the signing step above after publishing, with these input mappings.

| Provider | project, run, sha | workflow |
|---|---|---|
| [GitHub Actions](https://docs.github.com/en/actions/reference/workflows-and-actions/variables) | GITHUB_REPOSITORY, GITHUB_RUN_ID, GITHUB_SHA | pinned ci.yml for this job, see [CLI smoke test](../scripts/test_build_record.py) |
| [GitFlic](https://docs.gitflic.ru/latest/en/cicd/gitflic-ci-yaml/) | CI_PROJECT_ID, CI_PIPELINE_ID, CI_COMMIT_SHA | empty string for Enterprise pipeline scope |
| [GitVerse](https://gitverse.ru/docs/developers/public-api/actions/api-get-repos-actions-workflows-workflow_id-runs) | request owner/repo, selected workflow_runs[].id as string, full commit_sha | exact request filename |
| [SourceCraft](https://sourcecraft.dev/portal/docs/en/sourcecraft/ci-cd-ref/predefined-variables) | SOURCECRAFT_REPO_ID, SOURCECRAFT_RUN_ID, SOURCECRAFT_COMMIT_SHA | SOURCECRAFT_WORKFLOW |

Use the actual checked-out commit and reject disagreement with CI before signing. For example, on GitHub validate `test "$(git rev-parse HEAD)" = "$GITHUB_SHA"`. Never sign untrusted fork builds. Standalone verification accepts string IDs. Release correlation currently requires a matching numeric build.run and compatible export. GitFlic UUIDs must never be converted to numeric Enterprise IDs. GitHub has no release run parser here. SourceCraft GetRun still cannot confirm a commit. No Russian runner was exercised.

В защищённом задании передайте закрытый ключ Ed25519 PKCS#8 через stdin. Команда сама вычисляет digest артефакта. На стороне проверки независимо задайте ожидаемый проект, издателя, номер запуска строкой, workflow, SHA и digest. Используйте доверенный публичный ключ из отдельного канала. Выберите одну команду проверки. Повтор одного запуска блокируется в пределах постоянного каталога used, даже при перевыпуске подписи. Проверка действует один час. Ошибка другой проверки релиза не отменяет запись об использовании. Подпись подтверждает заявление владельца ключа о сборке. Она не удостоверяет состояние кластера, содержимое выгрузки CI или безопасность исходного кода.

## Post-deployment report / Проверка после развёртывания

| Input | Evidence | Limitation |
|---|---|---|
| Collected build | Independently verified Ed25519 record, local plan hash and OCI manifest | No proof of who deployed it |
| Kubernetes | Current Deployment UID, revision, generation, conditions, owned ReplicaSet and Pod runtime digests | One Deployment, bounded pagination, platform checks for a signed index |
| Service | Owned EndpointSlices, readiness, HTTP GET via service proxy | Internal health path only |
| Metrics | Ready and desired replicas, ready endpoint count, container restarts | Kubernetes counts, optional scoped Prometheus series |

Prepare the [review bundle](manual.md) before rollout with an explicit replica count. Preserve its files. Put the intended Service, port and expected Deployment revision in post.json alongside workload.json. Example:

~~~json
{"service":"api","port":80,"revision":2,"maxRestarts":0}
~~~

~~~sh
opendevops ru release report --project demo --build-root /private/reviews
opendevops ru release report --project demo --build-root /private/reviews --json
~~~

Use a trusted loopback proxy for the same cluster. Limit it to GET of the named Deployment and Service, namespace lists of replicasets, pods and discovery.k8s.io/v1 endpointslices, and the named service proxy /healthz route on the configured port. Only opt in for a safe read-only endpoint. The CLI never reads kubeconfig or requests secrets. Report checks do not consume approval or authorize changes. A used run can be observed again while its signature is fresh. The one-hour build lifetime still applies.

The connected task panel uses authenticated operator POST /v1/PROJECT/report with [] and the existing nonce header. The broker needs --build-root. No client-selected hosts or paths. No report file is written. Expect exit 0 for ok and 1 for failed or unknown. HTTP 200 from the task API means the report was generated. Inspect state and reason. A snapshot alone cannot establish recovery.

Перед развёртыванием сохраните комплект с явным числом реплик. В post.json укажите ожидаемую ревизию, сервис и порт. В панели оператора нажмите «Проверить релиз». Команда сопоставит подпись и локальный план с текущим состоянием Deployment, Pod и EndpointSlice. Проверка HTTP выполняется через локальный прокси Kubernetes. При неполных данных, недоступности API или просроченной подписи успешное восстановление не подтверждается. Значения переменных окружения, ответы приложения и адреса подов в отчёт не попадают. Проверка ничего не развёртывает и не сохраняет отчёт.

### From checkout to observation / От Git до проверки сервиса

1. In the protected CI job use [sign-build](#signed-build-evidence--подписанная-запись-сборки) on the exact OCI manifest or OCI index bytes (report limit 2 MiB). Provide independent expected.json and trusted.pem on the verifier.
2. Run [tasks collect and preflight](manual.md#tasks-collect--сбор-комплекта) before rollout. Keep the original inputs and one-use store. Have a separate reviewer inspect the plan and approve the dry run.
3. After a separately authorized rollout, set the expected revision in post.json. Run `opendevops ru release report --project demo --build-root /private/reviews --json` or use the connected operator panel. Report mode never applies changes or renews approval.

For an OCI index the proxy must additionally permit GET /api/v1/nodes/{name} for the actual Pod nodes. Node status OS and architecture must agree with both Kubernetes labels. Each Pod must expose a repository-qualified imageID matching the selected descriptor digest. An unsupported media type, bare config ID, missing node, ambiguous or variant-only descriptor produces unknown. Sidecars with separately pinned digests remain exact matches only. Descriptor membership does not attest the architecture of an uninspected child binary.

ReplicaSet and Pod lists use Deployment matchLabels. EndpointSlice lists use the Service label. Keep proxy filters compatible with labelSelector and continue. Maximum eight pages of 200 per list, 16 distinct node reads, 2 MiB per JSON response and 16 MiB total Kubernetes input, four seconds overall. Partial lists, mixed resource versions, duplicate UIDs, expired tokens and unsupported selectors cannot yield ok. Avoid widening namespace access solely to obtain a green result.

### Optional Prometheus comparison / Динамика после релиза

Add a prometheus object to post.json only for an explicitly scoped loopback Prometheus endpoint. Illustrative names and dates below must be replaced with actual recording rules and the real UTC rollout boundary. No metric names or alert thresholds are assumed.

~~~json
{"service":"api","port":80,"revision":2,"prometheus":{"port":9090,"rollout":"2026-01-01T12:00:00Z","windowSeconds":300,"maxGapSeconds":30,"errorRatio":"example_error_ratio","latencySeconds":"example_latency_seconds","restartCounter":"example_restarts_total"}}
~~~

Each exact metric must expose one series with namespace and deployment labels in a dedicated cluster source. Use dimensionless error fractions, latency gauges in seconds and a stable cumulative workload restart counter. No arbitrary PromQL or credentials. Two adjacent equal windows end at rollout and rollout plus windowSeconds. Run after the second window closes and within maxGapSeconds. Report arithmetic sample means for gauges, the last counter value per window and their difference. This is separate from the current Pod restart total. Missing, sparse, non-finite, duplicated or reset series yield unknown. Optional maxErrorIncrease, maxLatencyIncrease and maxRestartDelta compare absolute increases in the same units. Without configured limits changes are descriptive only.

Подпишите точные байты манифеста или индекса. До развёртывания соберите комплект и проверьте план. После него укажите ожидаемую ревизию и запросите отчёт. Для нескольких архитектур разрешите чтение Node через доверенный прокси. При неполной выборке или неопределённой платформе результат не подтверждается. Для сравнения метрик задайте реальные имена рядов и момент начала развёртывания. Два равных окна сравниваются по средней доле ошибок, средней задержке и приросту счётчика перезапусков. Пороговые значения задаёт оператор. Без раздела prometheus отчёт отражает только текущее состояние.

## First run from source / Первый запуск из исходников

Build from develop/agent. Use an existing private absolute root outside Git, owned by the verifier. The commands below use a disposable directory on Unix.

~~~sh
go build -o ./opendevops ./cmd/opendevops
ROOT="$(mktemp -d)"
./opendevops ru release init --project demo --build-root "$ROOT" --profile istio
./opendevops ru release collect --help
~~~

1. Inspect `$ROOT/demo`. Init creates only inactive examples and refuses existing directories. No tokens, keys or live queries. If interrupted inspect the partial directory and choose another slug. Use `--profile none` (default) without telemetry or `--profile ingress-nginx` only for existing legacy telemetry. [Community ingress-nginx retired in March 2026](https://kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/). Do not install it for new workloads. Only rule syntax is checked for this legacy profile.
2. Use job.json.example on a trusted build runner. Sign the exact OCI manifest or index with `ru sign-build job.json artifact` using a private key on stdin. Keep the key out of the review directory. Transfer signed.json and artifact. Independently configure expected.json and trusted.pem from trusted policy and release metadata. Match the full commit, issuer, repository, workflow, run and digest.
3. Populate workload.json with the exact namespace, Deployment, container, repository and trusted loopback Kubernetes proxy port. Supply plan.json. Follow [collection and preflight](manual.md) with the local repository and target. A reviewer approves only the dry run.
4. After an external rollout, set post.json service, service port, expected revision and, if enabled, actual UTC rollout time in whole seconds. Use `./opendevops ru release report --project demo --build-root "$ROOT" --json`. Unknown policy fields fail. Browser users need the connected panel for server evidence. Offline WASM cannot query local infrastructure.

В приватном каталоге появятся только образцы. При повторном запуске выберите новое имя проекта. Подпишите сборку в доверенном CI. Получите ожидаемые параметры и открытый ключ независимо от подписанного файла. Сохраните заполненные копии без суффикса .example. Для проверки нужны исходный план, точный артефакт, локальная копия Git и прокси Kubernetes. После отдельного развёртывания задайте ожидаемую ревизию и время. Подключённая панель показывает отчёт, автономная версия работает без сети.

Поддержка ingress-nginx прекращена в марте 2026 года. Профиль предназначен только для старых источников метрик. Для новых установок не используйте этот контроллер.

### Recording rules / Правила Prometheus

Review prometheus.rules.yml.example offline with `promtool check rules`. Adapt **all** occurrences of demo and api, including output labels. Install separately only after verifying target ownership, single-cluster coverage and complete scrapes. The CLI reads recording results only, never installs rules. See [ingress-nginx](https://kubernetes.github.io/ingress-nginx/user-guide/monitoring/), [Istio](https://istio.io/latest/docs/reference/config/metrics/) and [kube-state-metrics](https://github.com/kubernetes/kube-state-metrics/tree/main/docs/metrics/workload).

- ingress-nginx assumes a dedicated ingress with namespace, ingress and status labels. Uses nginx_ingress_controller_requests and nginx_ingress_controller_request_duration_seconds histogram sum/count.
- Istio uses destination reporter, destination workload and namespace, istio_requests_total by response_code and istio_request_duration_milliseconds sum/count divided by 1000.
- Both compute 5-minute rates for 5xx fraction and mean latency in seconds. The first five minutes after rollout include earlier traffic. Restart totals join kube_pod_container_status_restarts_total through Pod and ReplicaSet owners. Pod churn may hide restarts. Use a stable cohort or supply independent custom counters. Partial upstream coverage cannot be inferred from an aggregate.
- Each output requires exactly namespace, deployment and profile labels plus its metric name. Missing 5xx series, missing metrics, invalid ratios, counter drops and stale windows yield unknown. No implicit zero or automatic thresholds. With the example policy evaluate 600–660 seconds after rollout.

Проверьте правила и привязку источника к одному сервису перед установкой. Замените demo и api во всех выражениях и метках. При отсутствии ряда 5xx отчёт покажет unknown. Смена состава Pod может скрыть перезапуски. Пороги задаёт оператор. Для примера окно проверки открывается через 10 минут и длится минуту.

### 3.0 signed export review

With `ru release --verify POLICY PUBLIC RECORD STORE`, unresolved export checks return release_unverified before writing a replay marker. Correct the export and retry the same signed build. GitVerse completed alone has no success outcome. GitFlic requires a matching positive project_id in the selected row for signed review (project_unverified when missing). SourceCraft status alone cannot prove the run-to-commit link. An accepted run still returns replay on reuse. This validates consistency with operator exports. It does not authenticate the cloud observations.

При неполной выгрузке повторите проверку той же подписанной сборки с исправленными данными. Для GitFlic нужен project_id выбранного запуска. У GitVerse completed не подтверждает успех. Статус SourceCraft недостаточен для привязки к коммиту. После успешной проверки повторное использование блокируется. Подпись сборки не удостоверяет данные облака.

### Offline release trace

Use `opendevops ru release trace --project demo --build-root /absolute/root --json` or the connected operator panel → Trace release (POST /v1/demo/trace with an empty array and the usual bearer and nonce). Remove --json for the terminal summary. Only consistent exits zero. Preview only. The timestamp denotes analysis time. No provider call, payment, marker creation or approval. A consumed or expired build cannot yield a fresh match.

Under the trusted root in demo/ provision expected.json, signed.json, trusted.pem and the used/ replay directory as for signed reviews. Keep the root and keys under operator control. Never import trust material or target pins from the export. Add export.json in the release-check.json format and independently provision regional.json, for example

```json
{"provider":"yandex","owner":"ffffffffffffffffffff","cluster":"aaaaaaaaaaaaaaaaaaaa","server":"https://192.0.2.1","context":"lab","namespace":"demo","deployment":"api","container":"app","uid":"d"}
```

For YC set evidence.cluster.folderId from the [cluster response](https://github.com/yandex-cloud/cloudapi/blob/master/yandex/cloud/k8s/v1/cluster.proto). For [Selectel](https://docs.selectel.ru/api/managed-kubernetes/) use project_id and exact UUID spelling. inventory.json is an ordered JSON array of node group responses matching evidence.groups, at most eight YC pages or one Selectel response. Missing pages or conflicting identity prevent consistency. Exporters can omit observations. A signed build does not authenticate snapshots. scripts/test_build_record.py exercises the complete offline fixture with ephemeral keys.

For mws and timeweb supply an array of complete fleet pages and the cluster ID within the pinned project. For vk supply the Nova detail object and for cloudru the Evolution VM plan. These four modes never certify a workload link. All hosted integrations remain preview. Regional HTTP reads refuse redirects, never automatically retry and expose only bounded Retry-After seconds on supported 429 responses.

В панели оператора выберите «Проверить цепочку релиза». Время в отчёте относится к анализу выгрузки. Задайте цель независимо от полученных данных. Для YC owner обозначает каталог, для Selectel — проект. UID относится к Deployment. Противоречие блокирует вывод о соответствии. Недостающие данные требуют новой выгрузки. У MWS и Timeweb сверяется принадлежность к проекту. ВМ VK и план Evolution не подтверждают связь с Kubernetes. Подпись сборки не удостоверяет снимок облака или текущее состояние сервиса.

### 3.0 review provider matrix

| Provider | Review capability | Verification |
| --- | --- | --- |
| Loopback OpenAI-compatible | explicit /v1 models and chat, catalog or abstain | llama.cpp CPU pilot |
| [Ollama](https://docs.ollama.com/openai) | same compatible interface, explicit model | simulated loopback, native daemon untested |
| GigaChat | pinned chat contract, no live review calls | preview, synthetic TLS only |
| YandexGPT | pinned completion contract, no live review calls | preview, synthetic TLS only |

Local discovery confirms model listing only. Reply validation enforces the available operations. Hosted capability discovery, billing and live quality remain unverified. The CLI review path permits no paid calls. The earlier opt-in ru triage interface is separate.

### Self-hosted contract review

Recheck the linked upstream references above before enabling a hosted profile. The access boundary is a trusted snapshot or an explicitly approved read. No cloud accounts were used.

| Contract inspected | What can be concluded |
| --- | --- |
| Yandex Managed Kubernetes v1 listNodeGroups and Selectel MKS v2 nodegroups | Follow and bound the documented listing. An incomplete inventory cannot establish the target. |
| GitFlic GitLab-compatible API v4 pipelines and GitVerse workflow runs | Require exact project and full SHA. GitVerse uses commit_sha. A matching run alone cannot prove deployment. |
| SourceCraft GetRun | GET /repos/{org_slug}/{repo_slug}/cicd/runs/{run_slug} gives status. Commit remains unverified. TLS, wrong slug, 401/403/429 and deadline cases are covered by TestCraftFailureContract. |
| Timeweb Go SDK GetClusters, Cloud.ru Evolution Terraform guide, VKCS 0.19.1 resource | Inventory and plan inputs only. A Terraform resource schema does not attest a live Nova or Kubernetes endpoint. |
| MWS ListMk8sClusters | Public operation page confirmed. Dynamic payload schema was unavailable during review. Keep fixture coverage explicitly provisional. |
