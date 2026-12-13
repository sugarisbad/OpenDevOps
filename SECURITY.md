# Security

Report suspected vulnerabilities privately through [GitHub Security Advisories](https://github.com/sugarisbad/OpenDevOps/security/advisories/new). Include the affected version, a minimal reproducer and the impact. Replace credentials, hostnames and private workload data with synthetic values. Security fixes target the latest release.

OpenDevOps uses the configured local Git, Docker, kubectl and Helm installations. Use trusted tools and contexts. Reports and subprocess errors can include local paths or resource names. Review them before sharing.

[Dockerfile fixes](docs/fixes.md) test a one-line digest pin against committed Git content. Confirm the image digest and repository independently. `fix --publish` uses `GH_TOKEN` for GitHub.com and requires fresh approval before creating a branch, committing the full updated file and requesting a draft PR. Repository workflows may run on branch or PR creation. GitHub does not atomically pin both SHAs on draft creation. Inspect the refs and PR before retrying an uncertain result.

[Linux diagnostics](docs/ssh.md) use the local OpenSSH client and a caller-supplied `known_hosts` file. Verify keys independently, keep the trust file outside untrusted checkouts and restrict the remote account's permissions. A verified key identifies the server; it does not guarantee truthful measurements. Local previews and report steps include connection details and the selected unit. Do not put SSH credentials or sensitive host information in model questions.

[Setup](docs/setup.md) hides OpenAI key input and saves the key in the OS credential store. `OPENAI_API_KEY` takes priority. `opendevops setup --remove-key` deletes only the stored copy. Never put keys in command arguments, `config.json` or tracked files.

Protect `tools.json` and the directories listed by `opendevops setup --tools`. [Discovery](docs/tools.md) checks files without running them and does not authenticate their publisher. Use trusted executable paths and keep credential plugins, interpreters and child processes configured independently. Model output cannot set tool paths.

The optional AWS profile name and Google Cloud project ID are saved in `config.json` for kubectl and Helm authentication plugins. Do not enter cloud keys. If you request a login, the AWS or Google Cloud CLI manages the credentials.

[VM inventory](docs/cloud.md) runs installed provider CLIs after confirmation. Use trusted executables and profile files. OpenStack runs from your home directory so a checkout's `clouds.yaml` cannot override your user configuration. Check the project and region behind each profile. The local preview and JSON steps show scope values or snapshot paths. Keep raw VM snapshots private; the inventory report contains counts rather than VM names, addresses or metadata.

[Telemetry checks](docs/observability.md) send each service's optional environment bearer token to its configured origin after confirmation. Use read-only credentials and verify the host and namespace. Raw responses can contain private log lines and labels; keep saved inputs outside the repository. Reports omit raw telemetry but show plan targets and local deployment evidence.

`check-api` reads metadata from the selected provider without testing credits. `--ask` sends your question verbatim and a summary of matched rules. In [model-assisted chat](docs/chat.md), the provider can receive your message before the plan appears. Keep sensitive data out of messages. Local inference uses a loopback connection without credentials, redirects or proxies; choose a trusted server and verify its own forwarding policy.

The planner maps keywords to built-in checks. Its preview does not contact the selected tools or OpenAI. Use explicit cluster targets and review the plan before confirming. Pod JSON, Terraform plans and event logs may contain credentials or private configuration. Keep real inputs out of the repository and share only synthetic fixtures.

[Specialists](docs/team.md) use separate planner scopes within one process. `team --ask` shares the explicit question with each selected role. `mcp --serve` grants the client repeat access to the named local snapshot checks for a bounded session. Trust the host that controls process arguments, use stable directories and review `--allow` before starting. The server returns aggregate rule counts; even these can disclose operational information. Keep stdio private.

`chat --agent` and `/agent` expose read-only `inspect` and, on the initial decision only, `start_workflow`. A model can propose the name of a [local dialog](docs/workflows.md), not its parameters. Review the proposal before opening it. The CLI rejects extra arguments and requires separate confirmation for each batch. Workflow inputs are not sent back to the routing model. Optional specialist questions explicitly share the question and aggregate findings. Never use untrusted input as chat stdin.

[Session snapshots](docs/sessions.md) are opt-in local JSON files. Timestamps, check types and counts can reveal operational patterns. Treat them as private, editable historical records. Resuming restores neither targets nor approvals. Expiry blocks loading; use `sessions prune` to remove expired files.

[Deployment scaling](docs/changes.md) is the only cluster write, available through `change scale --run`, [incident --run --remediate](docs/incidents.md) and their chat dialogs. Restrict `get` and `patch` on `deployments/scale` to the intended resource. Incident diagnosis also requires read access to the selected namespace data. Protect the CLI's stdin, kubectl executable, kubeconfig and local configuration directory. The one-time approval binds a change to an observed resource; it is not an identity check. The local audit trail is redacted and writable by the local user.

The optional [Terraform and Ansible engines](docs/changes.md#terraform-and-ansible-execution) execute built-in local templates in private temporary directories. Use trusted tools, Python dependencies and temporary storage. A restricted environment and executable checks detect common drift but do not sandbox a compromised tool or protect against an attacker with the same OS privileges. Only a validated conditional patch can be submitted by the CLI.
