# OpenDevOps v1 compatibility contract

The public interface is the `opendevops` executable. During 1.x, documented commands and flags retain their meaning, exit codes retain their meanings, and existing JSON fields keep their names and types. New commands, optional flags, findings and report fields may be added. Incompatible changes require a new major version. Go packages under `internal/` are implementation details.

## Automating reports

Use the installed executable, not `go run`, when testing process exit codes. Pass flags before the quoted request for `plan`. A valid `--json` report is a single object on stdout. Prompts and errors go to stderr. Parse `command`, then the corresponding fields in the [v1 JSON Schema](schema/report-v1.json) (Draft 2020-12). Ignore unknown properties and handle missing optional fields. Pin the schema to the release you deploy if validating new command variants.

| Commands | Stable report fields beyond `command` |
|---|---|
| `review`, `diagnose` | `findings`, optional `advice` |
| `fix` | `repo`, `base`, `base_sha`, `file`, `line`, `digest`, `diff`, `tests`, `status`; publication can include `destination`, `branch`, `plan_id`, `commit`, `pull_request` |
| `ci` | `ci`, `findings`, optional `advice` |
| `plan` | `steps`, `findings`, optional `evidence`, `telemetry`, `inventory`, `linux`, infrastructure summaries and `advice` |
| `team` | `status`, `budget`, `assignments`, optional `results` with rule counts, `coordination` and per-role `advice` |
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

`plan` is read-only. `change scale` is a distinct command with an offline preview; a live operation always requires fresh approval. A `rolled_back` result still exits `2`. An uncertain outcome requires a state check before any new attempt. See [controlled changes](changes.md) and [fix publication](fixes.md) for terminal states. `fix` tests a patch locally; only `fix --publish OWNER/REPO` asks for approval to write to GitHub.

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
