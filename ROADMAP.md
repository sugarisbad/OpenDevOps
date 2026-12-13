# Roadmap

## v0.1 — Local review and diagnostics

Git diff review, Docker/Kubernetes/Helm status checks, structured reports, optional OpenAI guidance and an offline regression suite.

## Next milestones

1. **More evidence:** correlate Kubernetes events, container termination reasons and Helm revisions. Add integration fixtures from multiple tool versions.
2. **Maintainer automation:** produce pull request annotations, summarize failed CI jobs and generate release checklists. Evaluate model-assisted triage against the local baseline.
3. **Infrastructure as code:** add Terraform and OpenTofu plan review, Ansible check-mode reports and GitOps deployment status.
4. **Controlled changes:** design reviewable plans with explicit approval, validation, audit records and rollback criteria before enabling writes.

These are proposals, not release commitments. Suggest a task with a concrete example in [Issues](https://github.com/sugarisbad/OpenDevOps/issues).
