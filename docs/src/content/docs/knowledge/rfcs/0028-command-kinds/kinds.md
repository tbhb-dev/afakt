---
type: RFC Page
title: Rules by kind
description: Shared behavior, invariants, arguments, options, output, and exit statuses for each recurring kind of command across the afakt command-line tools.
x-afakt-id: 01mb7wff03fearrf9ztc7v6ws9
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T05:50:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T05:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [cli, design-system, agents]
sidebar: {label: Rules by kind, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rules by kind

This page defines the contract for each recurring command kind across `af` and `afakt`. Every kind inherits the approved [agent command-line rules](../../../../../rules/design/ux-cli-agent.yaml), [human command-line rules](../../../../../rules/design/ux-cli-human.yaml), and [exit code rules](../../../../../rules/engineering/errors-and-exit-codes.yaml).

## Summary of kinds

| Kind | Verbs | Positional arguments | Shared options | Agent default (`stdout`) | Exit statuses |
| --- | --- | --- | --- | --- | --- |
| Collection read | `list` | None | `--limit`, `--after`, resource filters, output flags | Compact JSON | `0`, `1`, `2`, `4` |
| Single-record read | `view` | `ID` or `NAME` | Output flags | Compact JSON | `0`, `1`, `2`, `4` |
| Creation | `create` | Resource-specific (0 to 2) | `--idempotency-key` (proposed), optional `--dry-run`, output flags | Bare ID or name | `0`, `1`, `2`, `3`, `4` |
| Mutation | `update`, state verbs | `ID` or `NAME` (+ values) | Optional `--dry-run`, `--yes` when asking, output flags | Short plain line | `0`, `1`, `2`, `3`, `4`, `75` |
| Deletion | `delete`, `prune` | `ID` or `NAME` (none on `prune`) | `--dry-run`, `--force` when refused, `--yes` if bulk, output flags | Short plain line | `0`, `1`, `2`, `4`, `75` |
| Stop | `stop` | `ID` | Output flags | Short plain line | `0`, `1`, `2`, `4` |
| Attached run | `run`, `exec`, `shell`, `attach` | Workload arguments / `-- CMD` | `-i`, `-t`, `--rm` (`run`) | Raw process stream | Child status, `2`, `125`, `126`, `127` |
| Async run | `run` (`agent`) | None | `--idempotency-key` (proposed), output flags | Bare launch ID | `0`, `1`, `2`, `4` |
| Stored output | `logs` | `ID` | `--tail`, `--offset`, `--max-bytes`, output flags | Compact JSON | `0`, `1`, `2`, `4` |
| State changes | `events` | None | `--after`, `--limit`, resource filters, output flags | Compact JSON | `0`, `1`, `2`, `4` |
| Terminal wait | `wait` | `ID...` (1 to 100) | `--any`, `--timeout`, output flags | Compact JSON | `0`, `1`, `2`, `4` |
| Outcome / patch | `result`, `diff` | `ID` | Output flags (`result`), patch flags (`diff`) | Compact JSON (`result`), unified patch (`diff`) | `0`, `1`, `2`, `4` |
| Validation | `check` | Optional paths | `--all`, output flags | Compact JSON | `0`, `1`, `2` (`100` on `afaktup`) |

## `list`

Reads one bounded page of records of one resource type, ordered newest first (or alphabetically by name for named registries such as `worker` and `secret`).

- **Does.** Calls the resource's list operation with `--limit` and optional `--after` and filter flags. In text mode it renders a table (human) or unwrapped rows (plain), and prints a continuation hint on `stderr` whenever more records remain.
- **Forbidden.** Doesn't mutate state, fail on an empty result, return an unbounded page from a server-backed collection, or emit `null` for an empty array ([`api-001`](../../../../../rules/engineering/api.yaml)).
- **Arguments.** None (`cobra.NoArgs`). Local `af kb query` keeps positional `NAME:VALUE...` filters as a documented exception.
- **Options and defaults.** `--limit N` (integer, min `1`, default `30` proposed, max `100` on server-backed lists), `--after CURSOR` (opaque continuation token on paginated endpoints), resource-specific filters (`--state`, `--type`, `--session`, `--label KEY=VALUE`), and inherited output flags (`--json`, `--plain`, `--format`). Drop `-q`/`--quiet` ID-only mode (`afakt workload list --local` loses it in the new tree).
- **Output.** In JSON mode (default for agents), one compact object on `stdout`: `{"schema_version":"v1","<plural>":[...],"total":N,"next_after":"..."}`, omitting `next_after` on the last page. `total` is optional when the server can't count cheaply, and `agent list` also includes `cursor` for `events`. In text mode, a plain table goes to `stdout` following [Tables](../../design/cli/tables.mdx), or `stdout` is empty and `stderr` gets `No <plural>.` when empty. When rows remain, `stderr` prints `Showing X of Y <plural>. Use --after <cursor> to see the rest.` (or `--limit` only on small unpaginated registries).
- **Exit statuses.** `0` on success (including zero results) or help, `1` on invalid flags/filters or server failure, `2` on interrupt, `4` on missing credentials.

## `view`

Shows detailed metadata for one named or identified record.

- **Does.** Reads one record by its ID or name and renders a key-value detail view in text mode or the full object in JSON mode. Includes next-step commands on related reads when helpful (such as `result`, `diff`, and `logs` on `agent view`).
- **Forbidden.** Doesn't mutate state or print secret values (`secret reveal` handles values explicitly). Doesn't embed large unbounded blobs such as full logs, patches, or prompts inline.
- **Arguments.** One positional `ID` or `NAME` (`cobra.ExactArgs(1)`). Proposed: rename the stub `afakt config show` to `afakt config view` when built, keeping `view` as the verb for inspecting one record.
- **Options and defaults.** Inherited output flags (`--json`, `--plain`, `--format`), plus opt-in reveal flags only for non-secret sensitive fields (such as `--show-command` on local workloads).
- **Output.** In JSON mode (default for agents), one object on `stdout`: `{"schema_version":"v1","<singular>":{...}}` (plus secondary read objects such as `instance` when the command fetches both). In text mode, aligned `Label: value` lines on `stdout` following [Tables](../../design/cli/tables.mdx).
- **Exit statuses.** `0` on success or help, `1` on unknown ID/name (`not-found`), invalid arguments, or server failure, `2` on interrupt, `4` on missing credentials.

## `create`

Creates one new resource on the server and returns its identifier.

- **Does.** Checks inputs locally before contacting the server, sends an `Idempotency-Key` header on every request so transport retries don't create duplicates (`ux-cli-agent-011`), and writes the created identifier on `stdout`.
- **Forbidden.** Doesn't accept secret values as command-line arguments, flags, or environment variables (secrets come from a hidden terminal prompt or piped `stdin`). Doesn't claim creation failed after an unconfirmed network error, and doesn't block waiting for a long-running job to finish.
- **Arguments.** Zero to two distinct positional arguments where each value is its own argument (`ux-cli-human-028`), such as `create TYPE NAME` or `create LLM-PROVIDER NAME`. Other configuration uses named flags. Commands that accept a guest command require `--` before it (`workload create ... -- COMMAND [ARG...]`).
- **Options and defaults.** Resource-specific creation flags, inherited output flags, optional `--idempotency-key KEY` (proposed), and optional `--dry-run` where the server performs real pre-write checks (such as `secret create`).
- **Output.** In agent mode and plain mode, short plain text on `stdout`: the new ID or name alone (`workload_...`, `primary`) so scripts can capture it cleanly, with any warnings or next-step command on `stderr`. With `--json` (or `--format json`), one object on `stdout`: `{"schema_version":"v1","<singular>":{...}}` (plus `"dry_run":true` on a dry run).
- **Exit statuses.** `0` once created (or on a passing `--dry-run`) or on help, `1` on refusal, conflict (`already-exists`), invalid flags, or uncertain outcome (`unknown-result`), `2` on interrupt, `3` if a content check refuses the write, `4` on missing credentials.

## `update` and narrow state changes

Modifies fields or state on one existing resource (`update`, `rotate`, `label`, `cordon`, `uncordon`, `join`).

- **Does.** Fetches the current revision when the resource uses optimistic concurrency (`ETag` / `If-Match`) and applies the requested change, then prints a concise acknowledgment. Narrow verbs (`cordon`, `uncordon`, `label`, `rotate`, `join`) fit when they name one clear domain transition rather than a generic patch.
- **Forbidden.** Doesn't create a missing resource without an explicit command (no hidden upsert). Doesn't overwrite a concurrent edit when the server supports `If-Match`, and doesn't prompt in agent mode or without a terminal (`ux-cli-human-022`).
- **Arguments.** One positional `ID` or `NAME` first, followed by resource-specific operands only when each operand is distinct (such as `worker label NAME KEY=VALUE... KEY-...`).
- **Options and defaults.** Named flags for each mutable field (with explicit clearing syntax such as `--expires never`), inherited output flags, `--yes` whenever an interactive confirmation exists (`ux-cli-human-023`, as on `worker join`), and optional `--dry-run`.
- **Output.** Short plain text acknowledgment on `stdout` by default (including in agent mode, per `ux-cli-agent-002`). With `--json`, one object on `stdout`: `{"schema_version":"v1","<singular>":{...}}` (plus `"dry_run":true` on a dry run).
- **Exit statuses.** `0` on success (including an already-satisfied state transition such as cordoning a cordoned worker) or help, `1` on `not-found`, `revision-mismatch`, invalid flags, or failure, `2` on interrupt or declined confirmation, `3` on refused content write, `4` on missing credentials, `75` on `target-changed` for content writes.

## `delete`

Permanently removes one named resource and what belongs only to it, or removes a filtered set of resources in a bulk deletion command such as `workload prune`.

- **Does.** Removes the target resource from the server. Refuses when active dependents or open work block removal, listing the blocking items and naming `--force` if an override exists (`ux-cli-human-030`). Supports `--dry-run` with no write effects (`ux-cli-agent-012`, `ux-cli-agent-013`).
- **Forbidden.** Doesn't ask for confirmation when deleting only what its argument names (`ux-cli-human-024`). Doesn't accept `--yes` together with `--dry-run`, doesn't exit `0` on `--dry-run` when the real deletion from the same state would fail, and doesn't write anything during `--dry-run`.
- **Arguments.** One positional `ID` or `NAME` (`cobra.ExactArgs(1)`), or none on bulk `prune`. Proposed: rename `afakt worker remove` to `afakt worker delete` so every resource shares one verb.
- **Options and defaults.** `--dry-run` (boolean, default `false`, required on every `delete` and `prune`), `--force` (boolean, default `false`, only where overriding a safety refusal makes sense, such as `secret delete`, `worker delete`, or `workload delete`), `--yes` (only on bulk commands such as `prune` that remove more than named), `--limit N` (only when a refusal or preview lists dependent items, default `30`), and inherited output flags.
- **Output.** Short plain text acknowledgment on `stdout` by default (`Deleted <kind> <id>.` or `Would delete <kind> <id>.`). With `--json`, one object on `stdout`: `{"schema_version":"v1","deleted":true,"dry_run":false,"id":"..."}` (or `"deleted":false,"dry_run":true` with proposed operations on a passing dry run). On a refused real run or dry run, the error goes to `stderr` (plain line or JSON error object) with exit `1`.
- **Exit statuses.** `0` once deleted or when `--dry-run` confirms deletion would succeed, `1` on `not-found`, safety refusal (such as `worker-has-workloads` or `worker-token-used`), missing confirmation in non-interactive mode (`confirmation-required`), or server failure, `2` on interrupt or declined prompt, `4` on missing credentials, `75` on `target-changed` for content deletes.

## `stop`

Requests a running workload or agent to stop without deleting its record or stored output.

- **Does.** Records the stop request on the server and returns once the server accepts it. Succeeds idempotently if the target has already ended, and says so.
- **Forbidden.** Doesn't delete the workload, agent, logs, or patch. Doesn't fail solely because the target already finished, and doesn't wait without bound for a silent worker to acknowledge the stop.
- **Arguments.** One positional `ID` (`cobra.ExactArgs(1)`).
- **Options and defaults.** Inherited output flags. Add `--timeout` or `--signal` only when a group's API exposes graceful stop tuning.
- **Output.** Short plain text on `stdout` by default (`<id> (<state>)` or `<id> already ended (<outcome>)`). With `--json`, one object on `stdout`: `{"schema_version":"v1","id":"...","state":"...","already_ended":false}`.
- **Exit statuses.** `0` once the server records the stop or if the target already ended, `1` on `not-found` or server failure, `2` on interrupt, `4` on missing credentials.

## `run` (attached execution and async submission)

`run` appears in two distinct forms settled by prior rulings. Commands declare which form they follow so tests check the right contract.

### Attached execution (`workload run`, plus `exec`, `shell`, `attach`)

Follows Docker's verbs and [RFC 0003](../0003-workload-commands/index.md).

- **Does.** Runs or attaches to a command inside a workload and streams process `stdout` and `stderr` directly to the caller's streams. When `-t` applies, it manages raw terminal mode and window size. It sends `Idempotency-Key` when creating a workload or command and returns the remote command's exit status.
- **Forbidden.** Doesn't mix JSON envelopes into the attached process's `stdout`. Doesn't exit `1` for afakt's own setup or transport failure (`125` separates tool failures from a child's `1`), and doesn't stop a remote process from a local client timer.
- **Arguments.** `workload run [flags] [-- COMMAND [ARG...]]`, `workload exec [flags] ID -- COMMAND [ARG...]`, `workload shell ID`, `workload attach ID [--exec EXEC_ID]`.
- **Options and defaults.** `-i`/`--interactive` (default `false`), `-t`/`--tty` (default `false`), `--rm` on `run` (default `false`), `--take` and `--no-replay` on `attach`.
- **Output.** Remote process output goes directly to `stdout` and `stderr`. Diagnostics, detach hints, and out-of-memory advice from afakt go to `stderr`.
- **Exit statuses.** Passes the remote command's exit status through (`0` to `255`, with `128 + signal` for signaled processes, documented in `--help` per `errors-and-exit-codes-004`). Returns `2` on interruption or detaching from an interactive `shell`/`exec -it`, `125` for afakt's own failures, `126` if the guest program can't run, and `127` if the guest program or `/workspace` is missing (`errors-and-exit-codes-001`).

### Asynchronous submission (`agent run`)

Follows RFC 0026 for starting non-interactive work that outlasts the caller.

- **Does.** Submits a new run to the server with an `Idempotency-Key`, prints the new launch ID at once after acceptance, and hints the `wait` command on `stderr`.
- **Forbidden.** Doesn't block waiting for the run to finish (no `--wait` flag, because `wait` is its own command). Doesn't cancel the submitted run if the caller exits or receives `Ctrl+C` after acceptance, and doesn't pass prompts as positional arguments.
- **Arguments.** None (`cobra.NoArgs`). Inputs come from flags (`--prompt`/`-p`, `--prompt-file`/`-f`, `--harness`, `--llm-profile`, `--repo`, `--ref`, `--label`).
- **Options and defaults.** Inherited output flags plus `--idempotency-key KEY` (proposed).
- **Output.** Short plain text on `stdout` by default (`agent_launch_...`), with `next: af agent wait <id>` on `stderr`. With `--json`, one object on `stdout`: `{"schema_version":"v1","launch":{"agentID":"...","launchID":"..."},"hint":"af agent wait ..."}`.
- **Exit statuses.** `0` once accepted, `1` on refusal, invalid flags, or unconfirmed start (`launch-unconfirmed`), `2` on interrupt before acceptance, `4` on missing credentials.

## `logs`

Reads one bounded slice of stored output from a workload or agent launch.

- **Does.** Returns stored output bounded by both line count and byte count by default. When writing to a terminal, it screens control and bidirectional-override sequences while keeping raw bytes for pipes and files. It also reports gaps without splicing across missing ranges.
- **Forbidden.** Doesn't dump unbounded history by default (`ux-cli-agent-010`). Doesn't block waiting for new output unless the caller passes `--follow` under the [streaming contract](shared.md#contract-for-later-streaming), and doesn't write raw escape sequences from untrusted output to an interactive terminal.
- **Arguments.** One positional `ID` (`cobra.ExactArgs(1)`).
- **Options and defaults.** `--tail N` (last `N` lines, default `200`, min `1`), `--offset N` (byte offset from `0`, mutually exclusive with `--tail`), `--max-bytes N` (at most `N` bytes returned, default `65536` / 64 KiB, min `1`, max `1048576` / 1 MiB), optional `--stream stdout|stderr|both` (for workloads with split streams, default `both`), and inherited output flags.
- **Output.** In JSON mode (default for agents), one object on `stdout`: `{"schema_version":"v1","id":"...","offset":N,"next_offset":M,"more":bool,"missing":bool,"text":"..."}` (for split streams, per-stream objects or a tagged stream field). In text mode, the output bytes go to `stdout` (and `stderr` for split workload streams when `--stream both`), with a truncation hint on `stderr` when `more` is true naming `--offset <next_offset>` or `--tail`.
- **Exit statuses.** `0` on success (even if the output is empty), `1` on `not-found`, `output-missing` (when stored output is missing), invalid flags, or server failure, `2` on interrupt, `4` on missing credentials.

## `events`

Reads one bounded batch of state-change events after a cursor.

- **Does.** Returns events strictly after `--after CURSOR` in committed server order, up to `--limit`, together with the new `cursor` and a `more` flag.
- **Forbidden.** Doesn't block waiting for future events without `--watch`. Doesn't reset an expired or replaced cursor to the start without reporting an error, and doesn't include bulky payloads such as prompts, patches, or raw logs inside event records.
- **Arguments.** None (`cobra.NoArgs`).
- **Options and defaults.** `--after CURSOR` (opaque cursor from `list --json` or a prior `events` call), `--limit N` (integer, min `1`, default `100`, max `500`), resource filters (`--session`, `--label KEY=VALUE`, `--id ID`), and inherited output flags.
- **Output.** In JSON mode (default for agents), one object on `stdout`: `{"schema_version":"v1","cursor":"...","more":bool,"events":[...]}`. In text mode, one event per line on `stdout` (or empty `stdout` and `No new events.` on `stderr` when empty), plus a continuation hint naming `--after <cursor>` on `stderr` when `more` is true.
- **Exit statuses.** `0` on success (including zero new events), `1` on `cursor-expired` (with `hint` pointing to `<group> list --json`), invalid flags, or server failure, `2` on interrupt, `4` on missing credentials.

## `wait`

Blocks until one or more asynchronous resources enter a terminal state (or a requested condition such as `workload wait --for ready`), then reports their states.

- **Does.** Reads current state first (so already-ended targets return at once without a cursor) and waits until every target ends (or the first one with `--any`). It retries transient server disconnects with backoff and writes a bounded summary on `stdout`.
- **Forbidden.** Doesn't start, stop, or delete any target when interrupted or on timeout. Doesn't fabricate a terminal outcome from a timeout, a disconnect, or a silent worker, and doesn't embed unbounded text written by an agent.
- **Arguments.** One to 100 positional IDs (`cobra.RangeArgs(1, 100)`).
- **Options and defaults.** `--any` (boolean, default `false`, return as soon as any target ends), `--timeout DURATION` (wait deadline, with no client-side timeout when omitted), group-specific condition or liveness flags (such as `--for` on `workload wait` and `--unreachable-after` on `agent wait`), and inherited output flags.
- **Output.** In JSON mode (default for agents), one bounded object on `stdout`, written on both `0` and outcome-related `1` exits: `{"schema_version":"v1","timed_out":bool,"<plural>":[...]}`. In text mode, one status line per target on `stdout`. Any non-zero exit also writes its diagnostic (`error: <code>: <message>` or JSON error object) on `stderr`.
- **Exit statuses.** `0` only when every ended target succeeded (all targets without `--any`, or every ended target with `--any`), `1` when any ended target failed/timed out/cancelled/was lost, or on `wait-timed-out`, `worker-unreachable`, `not-found`, or `server-unreachable`, `2` on interrupt, `4` on missing credentials.

## `result` and `diff`

Read the structured outcome or workspace changes of one completed or running task.

- **Does.** `result ID` reads the outcome, answer, structured results, and artifact metadata, and unpacks stored files only when asked via explicit output directory flags (`--output-dir`, `--workspace-dir`). `diff ID` prints a unified Git patch (or `--stat` / `--name-only` summary) from the start commit to the workspace state.
- **Forbidden.** Leaves the run and workload unchanged, and writes files to disk only when an explicit directory flag requests it. `result` doesn't invent success for a running task (it fails with `launch-running`).
- **Arguments.** One positional `ID` (`cobra.ExactArgs(1)`).
- **Options and defaults.** `result` takes inherited output flags plus optional `--output-dir DIR` and `--workspace-dir DIR`. `diff` takes `--stat`, `--name-only`, `--from REV`, and `-c NAME` (container).
- **Output.** `result` defaults to compact JSON in agent mode (`{"schema_version":"v1","<singular>":{...}}`) and prints the answer on `stdout` and harness errors on `stderr` in text mode (screened on terminals). `diff` writes the unified patch directly to `stdout` (raw in pipes, screened on terminals).
- **Exit statuses.** `result` exits `0` only for `Succeeded`, `1` for any other outcome (still writing the partial result to `stdout` and the failure diagnostic to `stderr`) or for `launch-running` / `not-found`, `2` on interrupt, `4` on missing credentials. `diff` exits `0` on success (including an empty diff), `1` on failure or unavailable patch, `2` on interrupt, `4` on missing credentials.

## `check`

Runs read-only validation against local files, configuration, a pull request, or an installation.

- **Does.** Runs deterministic checks and writes a bounded report of findings to `stdout`. Exits non-zero when error findings exist.
- **Forbidden.** Doesn't change files, git state, or server records, and doesn't hide errors behind exit `0` outside an explicit harness hook protocol that requires exit `0`.
- **Arguments.** Zero or more optional file/page paths (`[PATH...]`).
- **Options and defaults.** `--all` (boolean, default `false`, lift the default report bound), inherited output flags, and check-specific scope flags (`--root`, `--base`). Proposed: standardize any harness hook invocation under one convention rather than splitting `--format hook` (`af kb check`) and `--hook` (`af pr check`).
- **Output.** Compact JSON report with `schema_version` on `stdout` in agent/JSON mode, plain summary on `stdout` in text mode, and a `findings` diagnostic on `stderr` when error findings cause exit `1`.
- **Exit statuses.** `0` when checks pass (advice alone still exits `0`), `1` when error findings exist (`findings`) or the check couldn't run, `2` on interrupt. `afaktup check` keeps its documented `100` exit status when an update is available (`errors-and-exit-codes-001`).

## Draft rules by kind

These draft rules follow [the standards rules](../../../../../rules/engineering/standards.yaml) and are ready to move into `docs/src/rules/design/ux-cli-kinds.yaml` after approval, where they get sequential rule IDs.

- **Bounded lists (`must`).** Every `list` command accepts `--limit N` (default `30`, min `1`, max `100` on server-backed lists). When no records match, it returns an empty array `[]` with exit `0` in JSON mode and doesn't print rows on `stdout` in text mode.
- **Cursor pagination (`must`).** Every paginated `list` and `events` command accepts `--after CURSOR` with an opaque server cursor and prints a continuation hint on `stderr` when more records remain.
- **Single-record inspection (`must`).** Every `view` command uses the verb `view` with one positional identifier, and omits secret values and unbounded blobs such as logs or prompts.
- **Write output and JSON (`must`).** Every write command (`create`, `update`, `delete`, `stop`, and async `run`) defaults to short plain text in agent mode (`ux-cli-agent-002`) and supports `--json` returning one object with `schema_version`.
- **Delete dry runs (`must`).** Every `delete` command supports `--dry-run` and rejects `--yes` combined with `--dry-run`. During `--dry-run`, it doesn't write anything and exits with the same status the real run would produce from the same starting state.
- **Idempotent stop (`must`).** Every `stop` command leaves the resource record and stored output intact and exits `0` when the target has already ended.
- **Bounded logs (`must`).** Every `logs` command bounds its default read to 200 lines and 64 KiB, supports `--tail`, `--offset`, `--max-bytes`, and `--json`, screens control sequences on terminals, and doesn't splice across missing output.
- **One-shot events (`must`).** Every `events` command completes in one bounded read (default `100`, max `500`), returns a `cursor` and `more` field, and exits `1` with `cursor-expired` and a `list --json` hint when a cursor expires.
- **Non-mutating wait (`must`).** Every `wait` command returns at once for already-ended targets and doesn't mutate targets on interrupt or timeout. It writes a bounded result on `stdout` and exits `0` only when every ended target succeeded.
- **Write retries (`must`).** Every non-idempotent write (`create`, async `run`, and command start) generates one `Idempotency-Key` per invocation and reuses it on every automatic retry. If the outcome isn't confirmed, the command exits `1` with a hint that specifies the read command for checking state.
- **Attached pass-through (`must`).** Attached execution commands (`workload run`, `exec`, `shell`, and `attach`) pass child exit statuses through, document pass-through in `--help`, and exit `125` for afakt's own failures.
- **Read-only checks (`must`).** Every `check` command is read-only. It exits `0` when no error findings occur and exits `1` with `findings` when error findings occur.
