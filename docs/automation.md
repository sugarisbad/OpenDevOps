# Maintainer automation

[Knowledge base](README.md) · [Git, PR и CI на русском](how-to.ru.md#git-pr-и-ci)

## Annotate a pull request

To turn a Dockerfile `IMG001` finding into a tested local diff or an approved draft PR, see [proposed fixes](fixes.md).

`review --github` emits GitHub Actions warnings for added lines in supported configuration files. Each warning includes the new-file line, a rule ID and a suggested check. Unsafe paths produce a warning without a location. A clean patch produces no output.

The [project workflow](../.github/workflows/ci.yml) runs a review on Linux. For another repository, use the following job in a `pull_request` workflow. Fetch the base and head history so Git can find their merge base.

```yaml
permissions:
  contents: read
jobs:
  review:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803 # v6.1.0
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16 # v6.5.0
        with:
          go-version: '1.26.x'
          cache: false
      - run: go install github.com/sugarisbad/OpenDevOps/v2/cmd/opendevops@v2.6.0
      - env:
          BASE_SHA: ${{ github.event.pull_request.base.sha }}
        run: opendevops review --base "$BASE_SHA" --github
```

Add `--fail-on-finding` to return `1` after printing warnings. Input and tool errors return `2`. `--github` is exclusive with `--json` and `--ask`. To preview the output locally, try `opendevops review --github --file examples/deployment.diff`.

## Find failed jobs

```sh
opendevops ci --file examples/ci/failed.json
gh run view "$RUN_ID" --json jobs | opendevops ci --file - --json --fail-on-finding
```

The first example reports:

```text
GitHub Actions | 4 jobs: 1 passed, 2 failed, 1 cancelled, 0 skipped, 0 pending
  [failure] Unit tests
    Steps: Run unit tests
  [timed_out] Integration tests
    Steps: Wait for readiness
  [cancelled] Browser tests
```

OpenDevOps reads up to 2 MiB of local JSON: a GitHub Actions REST list-jobs response, `gh run view --json jobs` output or an array of jobs. Only the optional `gh` command needs GitHub access (Actions read permission for private repositories). Supply a complete, nonempty job list. A mismatch with `total_count` returns `2`; without a total the CLI cannot detect omitted pages.

The gate returns `1` for failures or timeouts (`CI002`), cancellations (`CI003`) or incomplete and unknown outcomes (`CI004`). Neutral and skipped jobs count as skipped. Each category produces one finding. JSON includes `ci` with counts and a `problems` list in report order. Failed steps are shown when their conclusions identify a failure or timeout.

The report includes local job and step labels, with common credential patterns redacted. Keep secrets out of names. The parser ignores logs and runner details. `--ask` sends your question and counts of matching rule categories, excluding labels and job data.

## Preview an incident

Use the default offline [incident preview](incidents.md) to check assignments in CI without cluster credentials:

```sh
opendevops incident --context lab --namespace staging --deployment checkout \
  --from 2 --to 3 --allow pods,events --json 'Check Kubernetes'
```

Expect `command` to be `incident` and `status` to be `preview`. The report includes `from`, `to` and `assignments` but omits the target. For a live investigation, add flags **before** the quoted request:

- `--run` asks you to confirm a live read of the Deployment's desired replica count and team checks for pods and events in `staging`.
- `--run --remediate` also asks for separate approval to scale `checkout` from 2 to 3 desired replicas with [conditional recovery](changes.md#3-verify-or-recover), then repeats the checks. The flags specify the target and counts.

`--json` keeps prompts on stderr. Live reports can include `observed` (an integer), `before` and `after` (aggregate team results) and `change` (`status` and `plan_id`). Check both the [report](compatibility.md#automating-reports) and the exit code: `preview`, `diagnosed` and `verified` return `0`. Errors return `2`, including when the change was successfully rolled back.

## Prepare a release

```sh
opendevops checklist --version v2.6.0 --base v2.5.0 > release.md
opendevops checklist --version v2.6.0 --file examples/deployment.diff --json
```

Use a stable `vMAJOR.MINOR.PATCH` tag. The default compares tracked changes against `HEAD`; `--base` compares committed changes since the merge base with the specified revision. Alternatively, supply a unified diff with `--file` or `--file -`.

The Markdown checklist includes a task for each distinct review rule, targeted tests inferred from changed paths, release steps and rollback preparation. An empty diff prompts a range check. JSON includes `version`, `rule_counts` and `tasks` with `section`, `text` and `checked`. All tasks start unchecked. Generating the checklist performs no tests, tagging or publication.
