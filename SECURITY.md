# Security

Report suspected vulnerabilities privately through [GitHub Security Advisories](https://github.com/sugarisbad/OpenDevOps/security/advisories/new). Include the affected version, a minimal reproducer and the impact. Replace credentials, hostnames and private workload data with synthetic values. Security fixes target the latest release.

OpenDevOps uses the configured local Git, Docker, kubectl and Helm installations. Use trusted tools and contexts. Reports and subprocess errors can include local paths or resource names. Review them before sharing.

Only `--ask` enables an OpenAI request. It sends the question and a summary of matched rules. Treat generated recommendations as suggestions to verify independently.
