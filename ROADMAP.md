# OpenDevOps roadmap

**Next: [v1.0.0 — Stable CLI and release support](https://github.com/sugarisbad/OpenDevOps/issues/5).** Verify compatibility, clean installs and upgrades, then publish the support matrix and acceptance results.

Use the [GitHub milestones](https://github.com/sugarisbad/OpenDevOps/milestones) to find a release. Each tracking issue has an editable task list. Check off work there as it merges and update this list at release time. Versions indicate intended order, not deadlines.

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

## Next · [v1.0.0 — Stable CLI and release support](https://github.com/sugarisbad/OpenDevOps/milestone/6) · [Track #5](https://github.com/sugarisbad/OpenDevOps/issues/5)

- [ ] Test compatibility of flags, exit codes, rule IDs and JSON output.
- [ ] Verify clean installs and upgrades on Linux, macOS and Windows.
- [ ] Publish the support matrix, migration guide and troubleshooting runbook.
- [ ] Run the release acceptance suite and publish the results with the changelog.

Want to help? Pick an unchecked item, comment on its tracking issue and follow the [contribution guide](CONTRIBUTING.md).
