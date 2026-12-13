# Working on OpenDevOps

- Use English. Keep the Go CLI dependency-free unless an external dependency has a clear maintenance benefit.
- `cmd/opendevops` handles flags, reports and exit codes. `internal/source` owns subprocesses. `internal/analysis` owns deterministic rules. `internal/advisor` is the OpenAI boundary.
- Use explicit argument lists and timeouts. Never execute model output. Keep raw inputs and resource identifiers out of the AI payload.
- Preserve existing rule IDs and JSON fields. Update `docs/evaluations.md` and `evaluations/cases.json` when changing detection behavior.
- Run `gofmt -w cmd internal`, `go vet ./...` and `go test ./...`. Tests must work without API credentials or an active cluster.
