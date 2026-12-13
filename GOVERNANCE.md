# Governance

The repository owner is the initial maintainer and manages merges, access and releases. Propose changes through public issues and pull requests. For changes to CLI compatibility, external data sharing or execution permissions, document the intended behavior and alternatives before implementation.

Maintainers review CI results, reproducible examples and compatibility before merging. Record release changes in `CHANGELOG.md`, verify the version command, then tag the tested commit as `vMAJOR.MINOR.PATCH`. The release workflow produces binaries and SHA-256 checksums for inspection.

After uploading the binaries and `SHA256SUMS` to the release, run [Package published Linux binaries](https://github.com/sugarisbad/OpenDevOps/actions/workflows/linux-packages.yml) from `main` with the release tag. Each native runner verifies the binary, installs the package, exercises both commands and removes it. Attach the two tested `.deb` files and a separate `SHA256SUMS-deb` generated with `sha256sum opendevops_*.deb` to that release.
