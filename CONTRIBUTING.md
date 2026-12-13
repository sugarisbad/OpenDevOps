# Contributing

Use English for code, comments, commits and issues. Keep [English](docs/README.md) and [Russian](docs/README.ru.md) operator guides in sync. Start with a minimal example of a maintainer task or a reproducible failure.

1. Fork the repository, create a branch and install Go 1.26+ and Git.
2. Keep the change focused. For a rule, include a positive case and a realistic non-match in `evaluations/cases.json`. For an adapter, document the command and its expected output.
3. Run `gofmt -w cmd internal`, `go vet ./...` and `go test ./...`.
4. Open a pull request describing the evidence, trade-offs and any new permissions or data sent outside the process.

Use synthetic examples. Never attach credentials, private configuration or customer logs. By contributing, you agree to license your contribution under the repository's Apache 2.0 license.

See the [code of conduct](CODE_OF_CONDUCT.md) and [maintainer process](GOVERNANCE.md).
