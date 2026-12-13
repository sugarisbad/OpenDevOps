# Propose a Dockerfile image pin

[Knowledge base](README.md) · [Исправления и черновики PR на русском](manual.ru.md#fix)

`opendevops fix` handles one `IMG001` finding at a time. It replaces the `:latest` tag in a `FROM` instruction with `@sha256:…` using a digest you supply. It works against a named **local branch commit**. Staged and unstaged changes are ignored, and the original index, working tree and branch stay untouched.

## Try it locally

This example creates a disposable repository using Bash, Git and an installed CLI. The digest is synthetic and for testing only.

```bash
(
  set -eu
  repo=$(mktemp -d)
  trap 'rm -rf -- "$repo"' EXIT
  git init -q -b main "$repo"
  printf 'FROM alpine:latest\n' > "$repo/Dockerfile"
  git -C "$repo" add Dockerfile
  git -C "$repo" -c user.name=Example -c user.email=example@example.invalid commit -qm "Example"
  opendevops fix --repo "$repo" --base main --file Dockerfile --line 1 \
    --digest sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
)
```

Look for `tested` and a diff containing these two lines:

```diff
-FROM alpine:latest
+FROM alpine@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

For a real change, obtain the correct manifest or multi-platform index digest from your trusted registry or build pipeline. Verify the repository, platforms and provenance. The digest must be `sha256:` followed by 64 lowercase hexadecimal digits. OpenDevOps does not resolve tags, pull the image, run a build or execute repository tests.

## Review a committed file

Use the repository root, a local branch name, a repository-relative Dockerfile path using `/` and a one-based line number. For example, with `DIGEST` set to the verified digest including `sha256:`:

```sh
opendevops fix --repo . --base main --file services/api/Dockerfile --line 3 --digest "$DIGEST"
```

Use Git with a SHA-1 repository and a regular, non-executable tracked file. The supported syntax is a literal image reference ending in `:latest`. Choose a single, unambiguous `FROM` line. The command rejects unsupported paths, unresolved variables and ambiguous Dockerfile constructs. It never uses an arbitrary patch as input.

The CLI checks that the original target matches `IMG001` and that the replacement resolves it. It applies the generated diff to a private copy with Git and compares the resulting bytes with the intended file. Other lines are excluded from the diff. `tested` means those checks passed for the displayed commit. Run the normal image build and application tests separately.

- `--patch` prints just the tested zero-context unified diff. Keep the matching base commit with it. Git requires `--unidiff-zero` to apply such a patch. Review it before use.
- `--json` includes the absolute repository path, file, line, digest, diff, `base`, `base_sha`, `tests` and `status`. Treat output as local project data. Prompts go to stderr.
- The default and `--patch` need no credentials or network. `--patch` cannot be combined with `--json` or `--publish`.

## Publish a GitHub draft

Select `github` in [`setup --connections`](connections.md) or set `GH_TOKEN` (takes precedence). Scope the GitHub.com token to the intended repository with read and write access to contents and pull requests. The account must be able to create a branch, commit and draft PR. Keep the token out of command arguments. Supply the destination explicitly; it is **not** inferred from `origin`. Use the same local and GitHub base branch name and commit.

```sh
opendevops fix --repo . --base main --file services/api/Dockerfile --line 3 \
  --digest "$DIGEST" --publish OWNER/REPO
```

Check the full diff, test result, repository, commit and proposed branch. Type `approve ` followed by the exact ID shown and press Enter within five minutes. Anything else declines. The ID binds the proposal to the destination repository ID, fresh branch name and expiry. A new invocation needs fresh approval.

Before **each** GitHub write the CLI checks the local snapshot, remote repository identity, base SHA and expected head. It records each attempt in `changes.jsonl` beside [config.json](setup.md#cloud-authentication).

1. Create a fresh `opendevops/pin-…` branch at the reviewed SHA. An existing ref blocks creation.
2. Commit only the tested file using the new ref's node ID. GitHub's `createCommitOnBranch` checks `expectedHeadOid` on the server. GitHub receives the full replacement file, not just the diff. The updated file must fit within 1 MiB for publication; local tests allow up to 2 MiB.
3. Open a draft for the selected base and new head. GitHub requires existing refs and disallows duplicate open PRs for the same pair. The draft API takes branch names, **not an atomic SHA condition**. OpenDevOps checks the returned head and base SHAs. A race can leave a draft requiring manual inspection. The CLI never merges.

`draft_created` includes a PR number and commit in JSON. A draft can still trigger repository workflows. The CLI does not change repository settings, approve checks or publish forks.

## Interrupted or failed attempts

`tested` and `draft_created` normally exit `0`. Errors, including a failed audit write, exit `2`. Inspect the exit code even if a report was printed.

| Last stage | What to check |
|---|---|
| `test_failed`, `declined` | No publication attempted. Check the target and review a new proposal. |
| `stale`, `read_failed`, `expired`, `cancelled` | Publication stopped. Earlier stages may already have created a branch or commit. Compare both refs and the reported base before proceeding. |
| `branch_uncertain`, `commit_uncertain`, `draft_uncertain` | Inspect the proposed branch, commits and open PRs on GitHub. A request may have succeeded despite a missing or unexpected response. |
| `*_started` without a terminal record | Treat that write as unresolved. Check GitHub and the local audit before starting a fresh attempt. |

No mutation is automatically retried or reversed. If necessary, inspect any later commits or reviews before closing a draft or removing a branch yourself. The local audit stores UTC time, `pin-image`, plan ID and stage only. Keep the local report to correlate the ID with a repository and branch.
