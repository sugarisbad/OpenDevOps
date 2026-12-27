# OpenDevOps v2 compatibility contract

**Historical v2 contract.** Current native consumers use github.com/sugarisbad/OpenDevOps/v3. See [migration](migration.md) and [3.1.0 broker operations](operations.md) for the separate preview API.


[Knowledge base](README.md) · [Отчёты и коды возврата на русском](manual.ru.md#отчёты-и-коды-возврата)

The public interface is the `opendevops` executable. v2.0.0 preserves v1.9.0 commands, flags, exit codes and JSON report fields. The [upgrade](migration.md) keeps existing preferences, audit logs and session files. Go installs use the new `/v2` module path.

During 2.x, documented commands, flags and exit codes retain their meanings, and existing JSON fields keep their names and types. New commands, optional flags, findings and report fields may be added. Incompatible changes require a new major version. Go packages under `internal/` are implementation details.

## Automating reports

Use the installed executable, not `go run`, when testing process exit codes. Pass flags before the quoted request for `plan`, `team` and `incident`. A valid `--json` report is a single object on stdout. Prompts and errors go to stderr. Parse `command`, then the corresponding fields in the [v1 JSON Schema](schema/report-v1.json) (Draft 2020-12). Ignore unknown properties and handle missing optional fields.

The CLI and report schema have separate versions. v2.0.0 adds `incident` to `report-v1.json` without changing existing report variants. If you validate incident reports, use the schema from v2.0.0 or later.

| Commands | Stable report fields beyond `command` |
|---|---|
| `review`, `diagnose` | `findings`, optional `advice` |
| `fix` | `repo`, `base`, `base_sha`, `file`, `line`, `digest`, `diff`, `tests`, `status`; publication can include `destination`, `branch`, `plan_id`, `commit`, `pull_request` |
| `ci` | `ci`, `findings`, optional `advice` |
| `plan` | `steps`, `findings`, optional `evidence`, `telemetry`, `inventory`, `linux`, infrastructure summaries and `advice` |
| [`provision`](provision.md) | `cloud`, `destroy`, `spec`, `steps`, `estimate`, `status`, `completed`; optional `plan_id` and `kubeconfig` path. SSH file paths are omitted. `steps` is the proposed topology, not a receipt. |
| [`platform`](platform.md) | `spec`, `objects`, `status`, `completed`; optional `plan_id`. `objects` contains desired manifests and Secret references, without credential values, private paths or live status. |
| [`delivery`, `rollout`](delivery.md) | `spec`, `status`; optional `plan_id`. Delivery can include `commit`, `runtime` and a `files` map containing proposed file contents. `exported` means file verification succeeded. A `rolled_back` rollout exits 2. |
| [`observe`, `ops`](observe.md) | `spec`, `status`. Monitoring includes `objects`, `completed` and optional `plan_id`. `ops` includes an aggregate `report` after a successful inspection. |
| [`infra`](infra.md) | `spec`, `status`, generated `files` on preview and export, `plan_id` during approval. An `exported` report covers local files only. With `ops --expect-workers N --expect-version VERSION`, check `report.cluster_check` and the exit code. |
| `team` | `status`, `budget`, `assignments`, optional `results` with rule counts, `coordination` and per-role `advice` |
| [`incident`](incidents.md) | `status`, `from`, `to`, `assignments`; optional `observed` (integer desired replica count), `before` and `after` (aggregate team results), `change` (`status` and `plan_id`). The report omits `target`. |
| `terraform`, `opentofu`, `ansible`, `gitops` | `steps`, `findings` and the selected summary; `--compare` adds `comparison` and `opentofu` to `terraform` |
| `checklist` | `version`, `rule_counts`, `tasks` |
| `change scale` | `operation`, `target`, `from`, `to`, `status`, optional `engine`; live attempts can include `plan_id`, `tool_version`, `kubectl_version`, `input_sha256`, `workspace_sha256` |

`setup`, `version`, `check-api`, `chat`, `sessions`, `models` and help produce text. `review --github` produces workflow commands instead of JSON. [`mcp --serve`](team.md#protocol-and-limits) uses a separate JSON-RPC stdio protocol. Text formatting, descriptions, prompts, error wording and model-generated advice may change. The schema covers stdout reports, not local preferences, sessions or audit files.

| Exit | Meaning | Consumer action |
|---|---|---|
| `0` | Success, including previews and reports with findings when no gate was requested | Check the report before treating a preview as an executed action. |
| `1` | `--fail-on-finding` matched at least one finding | Parse the report and handle the finding IDs. |
| `2` | CLI, validation, input, collection, approval, execution, audit or API error | Treat the result as incomplete. A local or partial report may still be available. |

For example, the following Bash snippet preserves the exit code while saving a report:

```bash
code=0
opendevops diagnose --file examples/rollout.log --json --fail-on-finding > report.json || code=$?
case "$code" in
  0|1) jq -r '.findings[].id' report.json ;;
  *)   echo "Investigation incomplete" >&2 ;;
esac
exit "$code"
```

### Findings and approvals

The [19 initial rule IDs](evaluations.md) retain their meaning. Consumers should route by `id`, not by the human-readable issue or action. Detection can improve, so a new release can report a different number or order of findings. Locations refer to the new file or input log; aggregate findings can have `line: 0`. Handle new IDs explicitly in gates.

`plan` is read-only. `change scale` defaults to an offline preview and requires fresh approval for a live operation. A `rolled_back` result still exits `2`. An uncertain outcome requires a state check before any new attempt. See [controlled changes](changes.md) and [fix publication](fixes.md) for terminal states. `fix` tests a patch locally; an explicit `OWNER/REPO` destination requests publication review. The v2.1 [chat dialogs](workflows.md) use the same approval paths. Use the standalone commands for machine-readable output.

[`incident`](incidents.md) exits `0` for `preview`, `diagnosed` or `verified`. By default it previews offline. `--run` asks for confirmation to read the live desired replica count and run scoped team diagnostics. `--run --remediate` asks separately for approval to scale the named Deployment to `--to` with conditional recovery, then repeats the checks. Errors exit `2` even when rollback succeeds.

## Release checks

From a checkout, run `go test ./...` for the offline contract and regression tests. To validate a built executable against the public schema, use Python 3.12 in a separate environment:

```sh
go build -o bin/opendevops ./cmd/opendevops
python -m venv .local/schema
. .local/schema/bin/activate
python -m pip install --only-binary=:all: jsonschema==4.25.1
python scripts/test-reports.py bin/opendevops
```

The [release workflow](../.github/workflows/release.yml) validates the actual Linux binary's reports, then installs all five candidate binaries on matching runners. See the [support matrix](support.md), [upgrade instructions](migration.md) and [release evidence](../CHANGELOG.md).
