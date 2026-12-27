# Save and resume an investigation

These are CLI-local records. [PostgreSQL incident history](operations.md) has independent retention and deletion. It does not automatically import terminal chats or grant permission.


[Knowledge base](README.md) · [Продолжение расследования на русском](how-to.ru.md#как-продолжить-расследование)

Chat keeps the last 20 completed investigations in memory. Saving is optional. A session is a snapshot of diagnostic results, not a recording of your conversation.

## Try it offline

From a checkout, run:

```sh
opendevops chat --provider offline --save --ttl 24h --snapshots examples/rollout --namespace staging "Check the rollout"
```

Review the plan and type `yes`. Look for `Saved session` and copy the 16-character ID. Close the terminal, then use that ID in place of `ID`:

```sh
opendevops sessions list
opendevops sessions show ID
opendevops chat --provider offline --resume ID --snapshots examples/rollout --namespace staging
```

At the chat prompt:

```text
> /history
> /rerun
Run these checks? Type yes to continue: yes
```

The CLI compares the previous and current counts. The same fixtures should give `HELM001: 1 -> 1`, `POD001: 1 -> 1` and `POD003: 1 -> 1`. A drop to zero means a rule no longer matched. Verify the targets and inputs before concluding the problem is fixed.

## Chat controls

| Command | Effect |
|---|---|
| `/history` | Show recorded check types and counts in chronological order. |
| `/save` | Write a new snapshot immediately if there are new completed checks. |
| `/sessions` | List active snapshots, newest first. |
| `/resume ID` | Replace memory with a saved history. Save or clear unsaved investigations first. |
| `/ask QUESTION` | Ask the selected model about the last report. Resumed counts are marked as historical. |
| `/rerun` | Preview the last investigation's check types together as one plan. Ask for missing targets and a new `yes`, then compare counts locally. |
| `/clear` | Forget the current in-memory history, including unsaved work. Disk snapshots are separate. |

`--save` writes once on successful exit if there are new results. Use `/save` before leaving if you want to checkpoint midway. A failed or declined collection adds no entry. A completed [agent investigation](chat.md#multi-step-investigations) adds one entry spanning its batches. `/rerun` groups those checks into one plan, so related inputs such as Terraform and OpenTofu may be compared together. It does not replay the model or send a request to it.

Targets come from the current invocation. Supply the namespace again (default `default`) and use `--snapshots DIR` for file replay. Live Git and Docker checks use your current repository and Docker context. A resumed session grants no access to the original environment and carries no approval.

## Expiry and deletion

```sh
opendevops sessions delete ID
opendevops sessions prune
```

The default lifetime is seven days from saving. `chat --ttl` sets the lifetime for new saves in this invocation; use a duration between `1h` and `720h`. Expired snapshots cannot be listed or resumed. `prune` removes valid expired files; no background process runs. `delete ID` removes one file, including an expired snapshot. Neither action clears history already loaded into a running chat.

Saving after new work creates a new ID with its own lifetime, including any retained older entries. It never updates the original file. Remove each copy separately. Use `/clear` before starting an unrelated investigation.

## What is stored and shared

Files live under `sessions/` beside `config.json` in the [user configuration directory](setup.md#cloud-authentication). Each versioned JSON file holds a random ID, creation and expiration times, and up to 20 entries with UTC timestamps, built-in check types and counts by rule ID. Treat these plain-text files as private. No messages, replies, target names, paths, credentials, raw findings, commands or approvals are saved. Pre-v1.3 versions have no sessions to import.

Listing, displaying and resuming do not contact a model or collect evidence. The current [provider settings](chat.md#switch-providers) apply. After resume, a follow-up explanation or agent investigation can send the latest recorded counts with built-in rule titles as historical context, along with your new question. The session ID, timestamps and earlier entries are excluded. Use `--provider offline` for local checks only.
