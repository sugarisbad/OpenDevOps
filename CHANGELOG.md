# Changelog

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
