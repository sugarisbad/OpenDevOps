# OpenDevOps roadmap

**[Latest published release](https://github.com/sugarisbad/OpenDevOps/releases/latest)** · [Acceptance results](CHANGELOG.md) · [Supported platforms](docs/support.md) · [Upgrade instructions](docs/migration.md) · [v2 compatibility contract](docs/compatibility.md)

Use the [GitHub milestones](https://github.com/sugarisbad/OpenDevOps/milestones) to find a release. Each tracking issue has an editable task list. Check off work there as it merges and update this list at release time. Versions indicate intended order, not deadlines.

## From terminal chat to an AI DevOps platform

| Version | Milestone | Acceptance checklist |
|---|---|---|
| 1.1.0 | [Shipped: interactive CLI and local models](docs/chat.md) | [#8](https://github.com/sugarisbad/OpenDevOps/issues/8) · Chat, one-shot requests, local inference and confirmed diagnostics |
| 1.2.0 | [Shipped: tool calling and investigation loop](docs/chat.md#multi-step-investigations) | [#9](https://github.com/sugarisbad/OpenDevOps/issues/9) · Typed tools, bounded follow-up checks and stop conditions |
| 1.3.0 | [Shipped: sessions and investigation history](docs/sessions.md) | [#10](https://github.com/sugarisbad/OpenDevOps/issues/10) · Opt-in persistence, redaction, expiry and resume |
| 1.4.0 | [Shipped: Prometheus, Grafana and Loki](docs/observability.md) | [#11](https://github.com/sugarisbad/OpenDevOps/issues/11) · Correlate bounded metrics and logs with deployment evidence |
| 1.5.0 | [Shipped: AWS, Google Cloud, Azure, Yandex Cloud, Selectel and VK Cloud](docs/cloud.md) | [#12](https://github.com/sugarisbad/OpenDevOps/issues/12) · Scoped VM inventory, health and write precondition assessment |
| 1.6.0 | [Shipped: Linux diagnostics over SSH](docs/ssh.md) | [#13](https://github.com/sugarisbad/OpenDevOps/issues/13) · Verified hosts and typed service, disk and resource checks |
| 1.7.0 | [Shipped: Terraform and Ansible execution for Deployment scaling](docs/changes.md#terraform-and-ansible-execution) | [#14](https://github.com/sugarisbad/OpenDevOps/issues/14) · Reviewed inputs, approval, guarded execution and recovery |
| 1.8.0 | [Shipped: Dockerfile fixes and draft pull requests](docs/fixes.md) | [#15](https://github.com/sugarisbad/OpenDevOps/issues/15) · Test local patches and publish after review |
| 1.9.0 | [Shipped: specialist teams and MCP diagnostics](docs/team.md) | [#16](https://github.com/sugarisbad/OpenDevOps/issues/16) · Specialist roles, tool permissions and budgets |
| 2.0.0 | [Shipped: end-to-end incident workflow](docs/incidents.md) | [#17](https://github.com/sugarisbad/OpenDevOps/issues/17) · Deployment capacity investigation, approved scaling, verification and conditional recovery |
| 2.1.0 | [Shipped: guided chat workflows](docs/workflows.md) | [#28](https://github.com/sugarisbad/OpenDevOps/issues/28) · Bilingual selection, 24 dialogs, local parameters, reviewed changes and [Kubernetes acceptance](docs/evaluations.md#conversational-workflows) |
| 2.2.0 | [Shipped: local tool discovery](docs/tools.md) | [#30](https://github.com/sugarisbad/OpenDevOps/issues/30) · First-run checks, absolute paths and [bilingual operator documentation](docs/features.md) |
| 2.3.0 | [Shipped: Guided setup and documentation hub](docs/README.md) | [#32](https://github.com/sugarisbad/OpenDevOps/issues/32) · [Selective installation](docs/install-tools.md), [connections](docs/connections.md) and [MCP client guides](docs/mcp.md) |
| 2.4.0 | [Shipped: Yandex Cloud provisioning](docs/provision.md) | [#34](https://github.com/sugarisbad/OpenDevOps/issues/34) · Managed clusters and K3s on VMs, cost preview, verification, recovery and teardown. Live cloud acceptance remains open. |
| 2.5.0 | [Shipped: application platform](docs/platform.md) | [#35](https://github.com/sugarisbad/OpenDevOps/issues/35) · Application and database deployment, ingress, DNS, TLS, snapshot requests and scaling. External integrations and restore with real data remain open. |
| 2.6.0 | [Shipped: application delivery](docs/delivery.md) | [#36](https://github.com/sugarisbad/OpenDevOps/issues/36) · Reviewed CI/CD and GitOps files, image rollout verification and conditional rollback. Registry publication and controller activation are operator actions. |
| 2.7.0 | [Shipped: ongoing operations](docs/observe.md) | [#37](https://github.com/sugarisbad/OpenDevOps/issues/37) · Monitoring, pod recovery, capacity and maintenance previews. External notification delivery remains open. |
| 2.8.0 | [Shipped: cloud projects](docs/infra.md) | [#38](https://github.com/sugarisbad/OpenDevOps/issues/38) · Managed Kubernetes or K3s projects for AWS, Google Cloud, Azure, Selectel and VK Cloud. Terraform apply, VM bootstrap and teardown are separate operator steps. |

## Shipped · [v0.1.0 — Local review and diagnostics](https://github.com/sugarisbad/OpenDevOps/releases/tag/v0.1.0)

- [x] Review Git changes in Dockerfiles and YAML.
- [x] Diagnose Docker, Kubernetes and Helm failures from snapshots or saved logs.
- [x] Export JSON, set CI exit codes and offer optional OpenAI guidance.
- [x] Publish [offline evaluations](docs/evaluations.md) and builds for Linux, macOS and Windows.

## Shipped · [v0.2.0 — Read-only task planning](https://github.com/sugarisbad/OpenDevOps/releases/tag/v0.2.0) · [#1](https://github.com/sugarisbad/OpenDevOps/issues/1)

- [x] Translate a natural-language request into typed checks with explicit targets.
- [x] Preview the plan and ask for confirmation before collecting from multiple tools.
- [x] Correlate pod events, container exit reasons and Helm revisions.
- [x] Summarize a Terraform plan from JSON.
- [x] Test cancellation and partial failures offline.

## Shipped · [v0.2.1 — First-run setup](https://github.com/sugarisbad/OpenDevOps/releases/tag/v0.2.1)

- [x] Offer optional OpenAI, AWS and Google Cloud setup on the first interactive launch.
- [x] Support hidden key entry, OS credential storage and environment overrides.
- [x] Keep automated workflows noninteractive and test the wizard in a Linux terminal.

## Shipped · [v0.3.0 — Infrastructure as code and GitOps](https://github.com/sugarisbad/OpenDevOps/releases/tag/v0.3.0) · [#2](https://github.com/sugarisbad/OpenDevOps/issues/2)

- [x] Compare Terraform and OpenTofu actions without exposing sensitive values.
- [x] Identify changed and failed tasks in Ansible check-mode reports.
- [x] Report Argo CD and Flux sync status for a selected workload.
- [x] Add healthy and failing fixtures and [document each adapter's permissions](docs/infrastructure.md#live-access-and-permissions).

## Shipped · [v0.4.0 — Maintainer automation](https://github.com/sugarisbad/OpenDevOps/releases/tag/v0.4.0) · [#3](https://github.com/sugarisbad/OpenDevOps/issues/3)

- [x] Turn findings into line-level GitHub Actions annotations.
- [x] Summarize failed CI jobs and [generate release checklists](docs/automation.md).
- [x] Compare local and model-assisted triage on labeled scenarios.
- [x] Publish the [prompts, methods, failure cases and token counts](evaluations/triage/README.md).

## Shipped · [v0.5.0 — Controlled infrastructure changes](https://github.com/sugarisbad/OpenDevOps/releases/tag/v0.5.0) · [#4](https://github.com/sugarisbad/OpenDevOps/issues/4)

- [x] Limit operations to [named Deployment scaling](docs/changes.md) and preview the target and counts offline.
- [x] Bind approval to the reviewed plan and reject stale or modified plans.
- [x] Record a redacted audit trail and verify the resulting desired replica count.
- [x] Demonstrate recovery and rollback in a [disposable Kubernetes cluster](.github/workflows/scale-integration.yml).

## Shipped · [v1.0.0 — Stable CLI and release support](https://github.com/sugarisbad/OpenDevOps/releases/tag/v1.0.0) · [#5](https://github.com/sugarisbad/OpenDevOps/issues/5)

- [x] Test compatibility of flags, exit codes, rule IDs and JSON output.
- [x] Verify clean installs and upgrades on Linux, macOS and Windows.
- [x] Publish the support matrix, [migration guide](docs/migration.md) and [troubleshooting runbook](docs/troubleshooting.md).
- [x] Run the release acceptance suite and publish the results with the changelog.

## After 2.0 · Feedback and evaluation

- [ ] Collect reproducible reports from maintainers using the CLI in their own release workflows.
- [ ] Add independently reviewed incidents that challenge the workload-first heuristic in the [triage pilot](evaluations/triage/README.md).
- [ ] Publish a held-out comparison of rule-based and model-assisted next checks, including unsupported claims and token usage.

Want to help? [Open an issue](https://github.com/sugarisbad/OpenDevOps/issues/new/choose) with a synthetic example and follow the [contribution guide](CONTRIBUTING.md).

[Agent development plan and single release checklist](docs/agent-plan.md)
