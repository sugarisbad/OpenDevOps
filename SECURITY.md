# Security

Report suspected vulnerabilities privately through [GitHub Security Advisories](https://github.com/sugarisbad/OpenDevOps/security/advisories/new). Include the affected version, a minimal reproducer and the impact. Replace credentials, hostnames and private workload data with synthetic values. Security fixes target the latest release.

OpenDevOps uses the configured local Git, Docker, kubectl and Helm installations. Use trusted tools and contexts. Reports and subprocess errors can include local paths or resource names. Review them before sharing.

`check-api` reads model metadata from OpenAI. `--ask` sends your question and a summary of matched rules. Store API credentials in the environment, never in arguments or a tracked file. Treat generated recommendations as suggestions to verify independently.

The planner maps keywords to built-in checks. Its preview does not contact the selected tools or OpenAI. Use explicit cluster targets and review the plan before confirming. Pod JSON, Terraform plans and event logs may contain credentials or private configuration. Keep real inputs out of the repository and share only synthetic fixtures.
