# Governance

The repository owner is the initial maintainer and manages merges, access and releases. Propose changes through public issues and pull requests. For changes to CLI compatibility, external data sharing or execution permissions, document the intended behavior and alternatives before implementation.

Maintainers review CI results, reproducible examples and compatibility before merging. Record release changes in `CHANGELOG.md`, verify the version command, then tag the tested commit as `vMAJOR.MINOR.PATCH`. The release workflow produces binaries and SHA-256 checksums for inspection.

For 2.x, preserve the [compatibility contract](docs/compatibility.md). Review the [release workflow](.github/workflows/release.yml) results for schema validation and all five native install and upgrade jobs. Publish the exact binaries from the successful tag run with `SHA256SUMS`.

Run [Package published Linux binaries](.github/workflows/linux-packages.yml) from `main` with the release tag. Each native runner verifies the binary, installs and removes the package, and tests an upgrade from the previous pinned release. Attach the two tested `.deb` files and a separate `SHA256SUMS-deb` generated with `sha256sum opendevops_*.deb` to that release. Link the completed CI, acceptance and package checks from the changelog.
