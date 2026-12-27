# OpenDevOps

> [Migration](docs/migration.md) · [Scope](docs/agent-3.md). Hosted services, corporate SSO and model advice remain preview. Changes are restricted to disposable labs.

> **Released v3.1.0.** [Download binaries and SHA-256 checksums](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0). No publisher signature is provided.

> Self-hosted preview. [Private Linux Compose setup](docs/manual.md#private-linux-compose-installation). One broker per scope. Production execution disabled.
<picture>
  <img src="assets/brand/github/readme-banner.png" alt="OpenDevOps. Plan. Diagnose. Verify." width="100%">
</picture>

**Plan. Diagnose. Verify.**

[Browser CLI](https://app.opsmith.ru/en/cli/) · [Project builder](https://app.opsmith.ru/en/) · [Development roadmap](docs/agent-plan.md) · [Brand assets](assets/brand/README.md)

**English** · [Русский](README.ru.md) · [Knowledge base](docs/README.md) · [CLI reference](docs/manual.md) · [Download v3.1.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0)

[![CI](https://github.com/sugarisbad/OpenDevOps/actions/workflows/ci.yml/badge.svg)](https://github.com/sugarisbad/OpenDevOps/actions/workflows/ci.yml)
[![License: Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)

**OpenDevOps is a terminal assistant for setting up infrastructure and investigating deployment failures.** Start with an empty cloud folder or bring an existing cluster. For example, OpenDevOps can match a failed Helm release to Kubernetes warnings and a container that ran out of memory.

Ask in English or Russian, review the proposed checks, then collect evidence from saved files or live systems. The same local rules work without a model or API key. You can also catch risky Git changes before release and use the findings in CI.

## Local preview from source

Use Go 1.26+ and Python 3 from the repository root. The published v3.1.0 binaries include the released native commands; this example runs the source checkout.

~~~sh
go run ./cmd/opendevops ru capabilities
go run ./cmd/opendevops ru inspect --snapshot examples/cloud/ru-release.json
go run ./cmd/opendevops ru inspect --snapshot examples/cloud/ru-selectel.json
go run ./cmd/opendevops ru gitverse
python scripts/build_web.py
python -m http.server 41873 --bind 127.0.0.1 --directory dist/web
~~~

The [native checks](docs/regional.md) replay a failed Yandex release and a healthy Selectel example locally. The GitVerse command prints YAML for review.

With the server running, open [Russian](http://127.0.0.1:41873/cli/) or [English](http://127.0.0.1:41873/en/cli/) and try `help`, `demo ci` or `demo terraform`. The [browser CLI](web/README.md) runs a limited offline command set in WebAssembly. Use the native CLI for `ru` commands. Stop the preview with Ctrl+C.

## Install

Choose a [v3.1.0 download and checksum](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0). The platform guides include SHA-256 verification. No Go installation is needed for these downloads.

| Installation guide | Downloads |
|---|---|
| [Windows](docs/support.md#windows-amd64) | [x64](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-windows-amd64.exe) |
| [macOS](docs/support.md#macos) | [Apple silicon](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-darwin-arm64) · [Intel](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-darwin-amd64) |
| [Debian / Ubuntu](docs/linux.md#debian-and-ubuntu) | [amd64.deb](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops_3.1.0_amd64.deb) · [arm64.deb](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops_3.1.0_arm64.deb) |
| [Standalone Linux](docs/linux.md#standalone-binary-no-root-required) | [x86-64](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-linux-amd64) · [ARM64](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-linux-arm64) |

With **Go 1.26+** and your Go binary directory on `PATH`, you can instead run:

```sh
go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
```

Check `opendevops version`. See [build from source or run in Docker](docs/how-to.md#get-the-examples) and [upgrade or roll back](docs/migration.md).

## Start with an empty cloud folder

Run `opendevops chat --provider offline`. Choose a cloud and either managed Kubernetes or K3s on virtual machines. Both dialogs show access rules and estimated costs before approval.

| Cloud | Ask in chat | What approval does |
|---|---|---|
| [Yandex Cloud](docs/provision.md) | `Create a cluster in Yandex Cloud` | Creates billable resources and checks readiness. Keep the local journal for recovery and teardown. |
| [AWS, Google Cloud, Azure, Selectel or VK Cloud](docs/infra.md) | `Create cloud infrastructure` | Writes a new local Terraform project. Review and apply the plan separately, then run the included Ansible playbook for K3s. |

After applying a Terraform project, ask `Verify cluster readiness` to check the API version, Ready nodes and DNS endpoints. See the [chat walkthrough](docs/workflows.md#start-with-an-empty-cloud-project).

Try a preview with example values. It needs no credentials:

```sh
opendevops provision --mode managed --profile lab --folder b1g0123456789abcdef0 --name demo --zone ru-central1-a --workers 2 --admin-cidr 203.0.113.8/32 --version 1.34
```

Already have Kubernetes? Ask `Deploy an application`. The [platform guide](docs/platform.md) walks through a digest-pinned image, an optional database, ingress and snapshot recovery. Review the generated manifests with `opendevops platform --json` and your target arguments.

To prepare a repository for delivery, ask `Set up CI/CD`. Review the Dockerfile, pipeline and GitOps files before exporting them to a new directory. For a Deployment managed directly in Kubernetes, ask `Update deployment image`. See [promotion and conditional rollback](docs/delivery.md).

Ask `Set up monitoring` for a test stack with a Grafana dashboard, or `Plan cluster maintenance` to inspect node capacity, project compute charges and review upgrade constraints. [Monitoring and maintenance guide](docs/observe.md).

## Try it offline

Extract the [v3.1.0 source ZIP](https://github.com/sugarisbad/OpenDevOps/archive/refs/tags/v3.1.0.zip) or use your checkout. In the directory containing [examples/](examples/), run:

```sh
opendevops plan --snapshots examples/rollout --namespace staging --run "Why did my deployment fail?"
```

Review the three files for pods, events and Helm releases. Type `yes` to read them, or omit `--run` for a preview. This example needs no cluster, `kubectl`, Helm or credentials. Look for this part of the report:

```text
Pod checkout-76bc6
  api waiting: CrashLoopBackOff
  api previous exit: OOMKilled (137)
  Warnings: BackOff
  Helm: checkout revision 12 (failed)
```

**Next check:** compare peak memory use with the `api` container's limit. `OOMKilled` explains the previous exit. The report alone can't tell you whether revision 12 caused it. [Add metrics and logs to this investigation](docs/observability.md#replay-a-synthetic-outage).

## Set up your own environment

Run `opendevops` in a terminal. Press **Enter** to skip optional [setup](docs/setup.md) prompts. In chat, type `/do` to list guided tasks, try `Check CI`, or type `/exit` to leave.

- **Local tools:** `opendevops setup --tools` [shows detected paths](docs/tools.md). Use [`opendevops setup --install`](docs/install-tools.md) to select missing clients and review installation commands.
- **Live systems:** optionally [save connections](docs/connections.md) with `opendevops setup --connections`. For example, after saving a Kubernetes context and namespace, preview `opendevops plan --saved "Check the rollout"`. Running the checks requires `kubectl`, Helm and read access.
- **Model assistance:** [choose a local model or OpenAI](docs/chat.md). The model can receive your message and aggregate findings. OpenDevOps excludes raw inputs from its summary and never executes model-generated commands. `offline` disables the model; live checks can still use the network.
- **MCP:** [connect a Model Context Protocol client](docs/mcp.md) to selected local snapshot checks. The client gets rule counts without live infrastructure access.

## I want to…

| Task | Start here |
|---|---|
| Investigate a failed rollout | [Plan checks](docs/planning.md) · [Kubernetes and Helm](docs/how-to.md#kubernetes-and-helm) · [Prometheus, Loki and Grafana](docs/observability.md) |
| Work through a problem in chat | [Guided examples](docs/workflows.md) · [Parallel checks](docs/team.md) · [Save and resume](docs/sessions.md) |
| Review a PR or find a failing CI step | [Git and GitHub Actions](docs/automation.md) · [Release checklist](docs/automation.md#prepare-a-release) · [JSON and exit codes](docs/manual.md#reports-and-exit-codes) |
| Check containers, hosts or VMs | [Docker](docs/how-to.md#docker) · [Linux over SSH](docs/ssh.md) · [Cloud inventory](docs/cloud.md) |
| Compare infrastructure changes | [Terraform, OpenTofu and Ansible](docs/infrastructure.md) · [Argo CD and Flux](docs/infrastructure.md#inspect-a-gitops-resource) |
| Review a specific change | [Capacity incident](docs/incidents.md) · [Scale a Deployment](docs/changes.md) · [Pin a Dockerfile image in a draft PR](docs/fixes.md) |
| Look up a flag or resolve an error | [CLI reference](docs/manual.md) · [Troubleshooting](docs/troubleshooting.md) · [All capabilities](docs/features.md) |

Diagnostics are read-only. In a plan, `yes` authorizes collection. Scaling a Deployment or publishing a GitHub draft requires a [separate `approve ID`](docs/manual.md#confirmation-and-access) for the reviewed change.

[Full knowledge base](docs/README.md) · [Changelog](CHANGELOG.md) · [Roadmap](ROADMAP.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Apache 2.0](LICENSE)

## Release verification preview

Build develop/agent from source. Start with `opendevops ru release init --help`. See [first run and Prometheus profiles](docs/regional.md). Templates are inactive. No deployment is performed.
