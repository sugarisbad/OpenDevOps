# Working on OpenDevOps

- Use English. Keep the Go CLI dependency-free unless an external dependency has a clear maintenance benefit.
- `cmd/opendevops` handles flags, reports and exit codes. `internal/source` owns subprocesses. `internal/analysis` owns deterministic rules. `internal/advisor` is the OpenAI boundary.
- `internal/planner` selects typed checks and runs them after confirmation. Keep previews free of I/O and avoid deriving command arguments from request text.
- `internal/change` owns explicit change approval, audit and recovery. Keep changes separate from read-only plans. Require server-side preconditions for each write, including rollback.
- `internal/config` owns preferences and OS keyring access. Use temporary configuration directories and an in-memory keyring in tests. Never persist credentials in JSON or print secret input.
- Use explicit argument lists and timeouts. Never execute model output. Keep raw inputs and resource identifiers out of the AI payload.
- Preserve existing rule IDs and JSON fields. Update `docs/evaluations.md` and `evaluations/cases.json` when changing detection behavior.
- Run `gofmt -w cmd internal`, `go vet ./...` and `go test ./...`. Tests must work without API credentials or an active cluster.
