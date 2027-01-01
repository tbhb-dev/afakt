---
type: RFC Page
title: Shared options, output, and enforcement
description: Cross-kind option conventions, output and exit code contracts, streaming bounds, comparison with Docker, kubectl, and GitHub's command-line tool, and automated enforcement.
x-afakt-id: 01mb7wff06ewwrpakgz56wja1z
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
sidebar: {label: Shared options and checks, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Shared options, output, and enforcement

This page covers the options shared across kinds, stream and exit-status contracts, and what a later streaming design has to keep to. It also compares Docker, `kubectl`, and `gh`, and specifies where the rules belong and how tests check them.

## Shared options

Shared flags keep the same spelling, type, and meaning across all groups (`ux-cli-human-005`, `ux-cli-human-006`).

### Limits

| Flag | Kinds | Default | Bounds | Notes |
| --- | --- | --- | --- | --- |
| `--limit N` | `list`, `events`, refusal previews on `delete` | `30` (`list`, `delete`), `100` (`events`) | `1` to `100` (`list`), `1` to `500` (`events`) | Reject `0` and negative integers with `1` (`usage`). Never treat `0` as unlimited on server-backed reads |
| `--tail N` | `logs` | `200` lines | Min `1` | Counts lines from the end of stored output. Mutually exclusive with `--offset` |
| `--max-bytes N` | `logs` | `65536` (64 KiB) | `1` to `1048576` (1 MiB) | Hard byte ceiling applied alongside `--tail` or `--offset` |
| `--all` | `check`, `kb query` | `false` | Boolean | Lifts the default local report cap. Never add `--all` to server-backed `list` or `logs`, and use paging instead |

Drop `-q`/`--quiet` as an ID-only mode on `list`. Agents read structured JSON, and dropping ID-only `-q` keeps `--quiet` free for suppressing progress and routine acknowledgments as [Command-line messages](../../design/content/command-line.mdx) describes.

### Paging and cursors

- **`--after CURSOR`** continues record collections (`list`) and event streams (`events`). Cursors are opaque server strings returned as `next_after` in `list --json` and `cursor` in `events --json`. Callers never construct or parse a cursor.
- **`--offset N`** continues byte streams (`logs`). Offsets count bytes from `0`, and `logs --json` returns `next_offset` beside `more`.
- **No page numbers.** Never add `--page` or `--skip`. Live lists shift under page numbers and drop or duplicate rows.
- **Expired cursors fail with an explicit error.** When the server returns HTTP 410 for an expired or invalid `events` cursor, the command exits `1` with code `cursor-expired` and `hint` set to `<program> <group> list --json`. It never restarts from the beginning without reporting the expiry.

### Filters

- **Explicit named flags.** Use lowercase-hyphen flags named after the resource field (`--state`, `--type`, `--session`, `--label KEY=VALUE`).
- **Combination rules.** Different filter flags combine as logical intersection (all conditions match). Repeating `--label KEY=VALUE` requires every label to match. Single-dimension enum filters such as `--state` accept comma-separated values (`--state queued,running`) where any listed value matches.
- **Invalid values.** Unknown enum values or malformed `KEY=VALUE` pairs fail locally (or on server validation) with exit `1` (`usage`) and list the accepted values without echoing sensitive input.
- **No ad-hoc query syntax.** Server-backed `list` and `events` don't add a free-form `--filter` expression language. Local `af kb query` keeps its `NAME:VALUE` positional filters as a documented exception.

### Output format

Root commands inherit `--json`, `--plain`, and `--format human|plain|json` (`ux-cli-agent-001`). Never add `-o` or Go-template formatting.

- **Reads vs writes in agent mode.** Reads (`list`, `view`, `logs`, `events`, `wait`, `result`, `check`) resolve agent mode to compact JSON (`ux-cli-agent-002`). Writes (`create`, `update`, `delete`, `stop`, async `run`) resolve agent mode to short plain text, and every write still honors explicit `--json` or `--format json`. The code splits `ReadOutput` from a new `WriteOutput` helper so writes don't emit JSON by default.
- **JSON casing (proposed).** Top-level JSON keys in the envelope use `snake_case` (`schema_version`, `total`, `next_after`, `cursor`, `more`, `dry_run`, `timed_out`, `next_offset`, `hint`, `exit_code`), matching `ux-cli-agent-008`, `ux-cli-agent-009`, `errors-and-exit-codes-005`, and `afakt-next workload list`. Embedded resource objects keep the server API's `camelCase` fields unchanged ([Cross-cutting concepts](../../engineering/architecture/08-crosscutting-concepts.md#naming)).
- **Conflicting flags.** Combining `--json` with `--plain`, or `--format` disagreeing with either, fails with exit `1` (`usage`) and text diagnostics because neither format applies.

### Dry run, confirmation, and overrides

- **`--dry-run`** is a boolean flag with no `client`/`server` mode split. Whenever a command talks to the server, `--dry-run` validates against the server without writing anything (`ux-cli-agent-013`). It never prompts, rejects `--yes --dry-run` with exit `1` (`usage`), and supports `--json` with `"dry_run":true`. Its exit status matches the status the real run would produce from the same starting state (`ux-cli-agent-012`).
- **`--yes`** answers a confirmation prompt (`ux-cli-human-023`, `ux-cli-human-024`) when a command deletes or overwrites more than it names, or joins an external server (`worker join`). When prompting isn't allowed (`ux-cli-human-022`), the command exits `1` (`confirmation-required`) and names `--yes` and `--dry-run`.
- **`--force`** overrides a safety refusal when something still uses or depends on the target (`ux-cli-human-030`). Without `--force`, the error lists blocking items and names `--force`. Never use `--force` to answer a confirmation prompt, and never use `--yes` to bypass a safety refusal.

### Repeating a write

- **Non-idempotent writes (`create`, async `run`, command start).** Generate one `Idempotency-Key` per invocation and send the same header on every automatic retry after a transport failure (`ux-cli-agent-011`). Proposed: also accept `--idempotency-key KEY` on `create` and async `run` so an agent or workflow can retry across invocations after a crash or timeout without creating duplicates.
- **Concurrent edits (`update`, `delete`).** On resources with `metadata.generation` / `ETag`, fetch the tag and send `If-Match`. Retry at most once on HTTP 412 (`revision-mismatch`) only when the requested mutation still applies cleanly to the re-read state. Otherwise fail with `revision-mismatch` (status `1`, or `75` for content writes).
- **Uncertain outcomes.** If the connection drops after sending a write and retries don't settle the result, never claim the write didn't happen. Exit `1` with an explicit uncertain code (`unknown-result` or `launch-unconfirmed`) and set `hint` to the `list` or `view` command that checks current state.

## Output streams and exit statuses

These rules refine [Errors and tone](../../design/cli/errors-and-tone.mdx), [Plain mode and accessibility](../../design/cli/plain-mode.mdx), and `errors-and-exit-codes-001` for every kind.

### Stream separation

| Stream | Always holds | Never holds |
| --- | --- | --- |
| `stdout` | Primary command result (one compact JSON object in JSON mode, or text output such as a table, detail block, bare ID, short acknowledgment, log slice, or patch) | Errors, warnings, progress lines, prompts, empty-list prose (`No workloads.`), truncation hints, or `next:` suggestions |
| `stderr` | Diagnostics (`error: <code>: <message>` or one JSON error object), warnings (`warning: ...`), progress, prompts, empty-list notes, continuation hints (`Use --after ...`), and next-step hints (`next: ...`) | Primary results (except remote process `stderr` on attached `workload` commands and split-stream text `logs`) |

**Failing commands with a structured result.** Most failed commands leave `stdout` empty (`ux-cli-human-012`, `ux-cli-human-013`). The kinds `check`, `result`, and `wait` produce a structured failure result, so they write that bounded result to `stdout` and their diagnostic to `stderr`: `check` writes its findings report, `result` writes the non-succeeded launch record, and `wait` writes the run states on failure or timeout.

**Terminal safety.** Any text originating outside the command-line tool (workload output, agent answers, worker names, labels, images) passes through terminal escaping (`cli.Escape` or `NewTerminalText`) whenever the target stream connects to a terminal, and writes raw bytes to pipes and files.

### Exit statuses

These rules don't add any new exit code to `errors-and-exit-codes-001`. Each kind maps its outcomes onto the existing classes:

| Status | Shared meaning across kinds |
| --- | --- |
| `0` | Success, help, empty `list` or `events`, idempotent `stop` on an ended target, passing `--dry-run`, `check` with no errors, `wait`/`result` where every ended run `Succeeded` |
| `1` | Usage or flag conflict (`usage`), `not-found`, safety refusal (`worker-has-workloads`, `worker-token-used`), `--dry-run` of a refused write, `check` error findings (`findings`), `cursor-expired`, `output-missing`, non-succeeded `wait`/`result`, timeout, uncertain write, or server failure |
| `2` | User interrupt (`SIGINT`/`SIGTERM`), declined confirmation prompt (`confirmation-declined`), or detaching from an interactive `shell` or `exec -it` |
| `3` | Content write refused by a check (`write-refused`) |
| `4` | Missing credentials or HTTP 401 (`missing-credentials`) |
| `75` | Content write whose target changed after read (`target-changed`) |
| `100` | `afaktup check` found a newer release (nothing on `stderr`) |
| `125` / `126` / `127` / child | Attached execution commands only (`workload run`, `exec`, `shell`, `attach`), documented in `--help` |

## Contract for later streaming

Live streaming isn't designed in this RFC. Any later RFC that adds `--follow` or `--watch` has to keep these invariants so existing scripts and agents don't break.

- **Snapshot stays the default.** Without `--follow` or `--watch`, `logs` and `events` always finish in one bounded read and never block. Agent mode never enables streaming automatically.
- **Reserved flag names.** Use `--follow` (`-f`) only for byte/log streams (`logs`) and `--watch` (`-w`) only for state-change streams (`events`). Never swap or alias the two.
- **Bounded starting window.** `logs --follow` starts from the same `--tail` or `--offset` window rather than dumping unbounded history. `events --watch` starts from `--after CURSOR` (or current server position when omitted) and documents its starting point.
- **JSON stream format.** Streaming in JSON mode emits Newline-Delimited JSON (NDJSON) as one compact JSON object per line, flushed at once, with `schema_version` on every record (or on a documented header record). `stderr` keeps reconnect notices and errors separate from `stdout`.
- **Resume and gap honesty.** Reconnection resumes from the last delivered byte offset or event cursor. A lost byte range or expired cursor reports an explicit gap marker or `cursor-expired` with exit `1`.
- **Clean client exit.** `SIGINT`, `SIGTERM`, or a dropped connection ends the local streaming command with exit `2` (on interrupt) or `1` (on unrecoverable drop) and never stops the remote workload or agent.

## Comparison with Docker, `kubectl`, and `gh`

This comparison checks each claim against `docker <cmd> --help` (Docker 29.9.0), `gh <cmd> --help` and `gh help exit-codes` (`gh` 2.103.3), and the official Kubernetes `kubectl` reference pages (`kubernetes.io/docs/reference/kubectl/generated/`).

| Tool | How it keeps a kind uniform | What afakt adopts | What afakt rejects |
| --- | --- | --- | --- |
| **Docker** | Management groups (`container`, `volume`, `network`) share `ls`, `-f/--filter`, `--format` (table, `json`, Go template), `-q/--quiet`, and `--no-trunc`. `logs` has `-f/--follow`, `-n/--tail` (default `"all"`), `--since`, and `--until`. `events` streams by default until `--until`. `rm` takes `-f/--force`, and `stop` takes `-s/--signal` and `-t/--timeout` | Docker's execution verbs for `workload`, `--tail` and `--follow` on `logs`, `--force` for overriding safety refusals | Unbounded `"all"` default on `logs`, streaming-by-default on `events`, Go-template `--format`, `-q` for bare IDs |
| **`kubectl`** | Verb-first grammar (`kubectl <verb> <type> [name]`) shares `-o/--output`, `-l/--selector`, `--field-selector`, `--chunk-size` (default 500), and `--dry-run=none\|client\|server` across every resource. `logs` has `--tail` (default `-1`, or `10` with `-l`), `--limit-bytes` (default `0`), `--since`, and `-f/--follow`. `events` has `--for`, `--types`, `--watch`, and `--no-headers`. `delete` has `--dry-run`, `--force`, and `--ignore-not-found` | Consistent cross-resource flags, server-validated `--dry-run`, `--watch` on `events`, both line and byte caps on `logs` | Verb-first grammar (`go-cli-007` fixes `<noun> <verb>`), client-only `--dry-run=client`, unbounded defaults (`--tail=-1`, `--limit-bytes=0`) |
| **`gh`** | `<noun> <verb>` groups (`pr`, `issue`) share `list`, `view`, `create`, `delete`, `-L/--limit` (default 30), `--json <fields>` + `-q/--jq`, explicit per-field filter flags (`--state`, `--label`, `--author`), `--yes` on `delete`, `--dry-run` on `pr create`, and a shared exit-code spine (`0` success, `1` failure, `2` cancelled, `4` auth required) | `<noun> <verb>` with `list`/`view`/`create`/`delete`, default `--limit 30`, named filter flags (`--state`, `--label`), `--yes` for confirmations, and exit codes `0`/`1`/`2`/`4` | Requiring caller-selected field lists on `--json` (afakt uses fixed versioned schemas), `--dry-run` that can still push git changes (`ux-cli-agent-013` forbids writes) |

## Rule files and automated checks

Enforcement needs **both** a rules file in `docs/src/rules/design/` and automated Go tests over the command trees. Neither is enough on its own. Rules without tests drift during review, while tests without written rules don't explain why a rule exists or cover semantic guarantees.

1. **Rules file (`docs/src/rules/design/ux-cli-kinds.yaml`).** After the operator approves this RFC, move the [draft rules](kinds.md#draft-rules-by-kind) into `docs/src/rules/design/ux-cli-kinds.yaml` alongside `ux-cli-agent.yaml` and `ux-cli-human.yaml`, with `x-afakt-paths` pointing to `internal/cmd/af/`, `internal/cmd/afakt/`, `internal/modules/`, `internal/platform/cli/`, and `internal/cmdutil/`. Each rule keeps one checkable statement (`standards-004`) and cites either a test target or an inspection (`standards-007`).
2. **Command-tree test (`CheckTree` in `internal/platform/testutil/cli/tree.go`).** `CheckTree` already walks every binary's Cobra tree to enforce `go-cli-007`'s noun/verb vocabulary and `Use`/`Short` structure. Extend it with a kind checker driven by each leaf's verb (plus an optional `Annotations["afakt.kind"]` to distinguish attached `run` from async `run`, and an explicit allowlist for exceptions such as `af kb query`):
   - `list` leaves take `cobra.NoArgs`, register `--limit` with default `30`, inherit `--json`/`--plain`/`--format`, and don't register `-q` for IDs.
   - `view` leaves take one positional argument and inherit output flags.
   - `delete` leaves register `--dry-run` and inherit output flags.
   - `logs` leaves register `--tail`, `--offset`, and `--max-bytes` and inherit output flags.
   - `events` leaves register `--after` and `--limit` and inherit output flags.
   - `wait` leaves register `--timeout` and inherit output flags.
   - Every runnable leaf sets nonempty `Example` and `Exit status:` in `Long`, and keeps lowercase-hyphen long flag names (`ux-cli-human-003` to `ux-cli-human-005`).
3. **Manual page sync (`CheckPages` in `internal/platform/testutil/cli/pages.go`).** Keep running `CheckPages` on every binary, including `af-next` and `afakt-next`. Every flag and subcommand in code then matches its `.1.md` page.
4. **Reusable behavioral contract helpers (`internal/platform/testutil/cli/`).** Add small Go test helpers (`CheckListContract`, `CheckDeleteDryRunContract`, `CheckWriteOutputContract`) that each new command's package test runs against a fake server. Those helpers check that an empty list exits `0` with `[]` in JSON and empty `stdout` in text, and that `--limit 0` fails with `1` (`usage`). They also check that `--dry-run` doesn't write anything and matches the real run's exit status, and that `--yes --dry-run` fails with `1` (`usage`). Another helper checks that agent mode defaults writes to plain text while honoring `--json` with `schema_version`.
5. **Code review inspection.** Code review handles the rest. Reserve manual inspection for properties a static tree check can't test, such as never logging secret values, preserving `Idempotency-Key` across real HTTP retries, and not modifying remote state on `wait` timeout.
