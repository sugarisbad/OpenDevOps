# Changelog

## 1.0.0

- Establish the [v1 CLI contract](docs/compatibility.md) for commands, flags, exit codes and 19 existing finding IDs.
- Publish a [JSON Schema](docs/schema/report-v1.json) for all ten JSON report commands and validate candidate reports against it.
- Test clean installs and upgrades from v0.5.0 using the candidate binaries and native Debian packages.
- Publish the [support matrix](docs/support.md), [migration guide](docs/migration.md) and [troubleshooting runbook](docs/troubleshooting.md). Existing settings require no conversion.

## 0.5.0

- Preview a named Kubernetes Deployment scale change offline with `change scale`.
- Require a fresh, five-minute approval and server-side version checks to update desired replicas.
- Verify the resulting desired count, attempt guarded recovery on a failed verification read and record redacted events in `changes.jsonl`.
- Exercise stale approval rejection and conditional rollback in a disposable Kubernetes cluster.

## 0.4.0

- Emit GitHub Actions warnings on changed lines with `review --github`.
- Summarize failed jobs and steps, cancellations and pending checks from GitHub Actions JSON with `ci`.
- Generate Markdown or JSON release checklists based on changed files and review findings.
- Publish a [local triage comparison](evaluations/triage/README.md) with paired scenarios, prompts, token counts and failures.

## 0.3.0

- Compare Terraform and OpenTofu resource actions without printing addresses or values.
- Summarize changed, failed and unreachable tasks in Ansible check-mode reports.
- Inspect Argo CD Applications, Flux Kustomizations and Flux HelmReleases from local JSON or a named Kubernetes context.
- Combine infrastructure checks in confirmed plans and gate CI with `--fail-on-finding`.

## 0.2.1

- Configure optional OpenAI, AWS and Google Cloud access on the first interactive launch or with `opendevops setup`.
- Store OpenAI keys in the operating system's credential store and support environment overrides.
- Use AWS CLI SSO and Google Cloud CLI sign-in for cloud authentication. Apply saved profile and project defaults to Kubernetes and Helm.

## 0.2.0

- Preview and confirm multi-step read-only investigations selected by English keywords.
- Correlate pod warnings, container exit reasons and Helm revisions in live or saved snapshots.
- Preserve partial results on failed checks and stop further collection on cancellation.
- Summarize Terraform plan JSON without printing addresses or values.
- Check OpenAI model metadata without generating tokens using `check-api`.

## 0.1.0

- Review tracked, staged and branch changes or a saved Git patch.
- Diagnose common Docker, Kubernetes and Helm failures from local tools or logs.
- Export JSON reports and optionally fail CI on a finding.
- Request OpenAI guidance using a summary of rule matches and report token usage.
- Run a public, offline evaluation suite with synthetic incidents and patches.
