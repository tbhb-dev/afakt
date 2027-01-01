---
type: RFC
title: Shared rules for each kind of command
description: Proposes shared behavior, arguments, options, output, exit statuses, and automated checks for recurring command kinds across the afakt command-line tools.
x-afakt-id: 01mb7wfezze05adc90vs8wq96d
x-afakt-label: RFC-0028
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T05:50:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T05:50:00Z"
tags: [cli, design-system, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Shared rules for each kind of command

## Summary

Command verbs such as `list`, `view`, `create`, `delete`, `stop`, `logs`, and `events` repeat across `af` and `afakt`. Today each command group chooses its own defaults, pagination flags, dry-run behavior, and JSON output.

This Request for Comments (RFC) defines shared rules for each kind of command. The rules target agents first on `af`, which is the everyday program for agents and the operator, and apply to administration commands on `afakt` too. They extend the approved [agent](../../../../../rules/design/ux-cli-agent.yaml) and [human](../../../../../rules/design/ux-cli-human.yaml) command-line standards without restating them, and use the exit classes in [Errors and exit codes](../../../../../rules/engineering/errors-and-exit-codes.yaml).

1. **[Rules by kind](kinds.md)** specify what each command kind does and what it must not do, along with its arguments, options, output, and exit statuses.
2. **[Shared options and checks](shared.md)** settle limits, cursor paging, filters, output mode on writes, dry runs, write retries, stream separation, the contract for later streaming, comparison with other tools, and automated checks.
3. **One rules file and tree tests hold new commands to the contract.** After approval, the draft rules move into `docs/src/rules/design/ux-cli-kinds.yaml`, and `CheckTree` plus shared contract test helpers verify every command automatically.

## Problem

Inspecting `main` across `internal/cmd/`, `internal/modules/`, and the manual pages under `docs/src/content/docs/manual/reference/commands/`, alongside [RFC 0003](../0003-workload-commands/index.md) and RFC 0026, exposes drift inside every recurring kind.

- **List limits and paging disagree.** `workload list` in `afakt-next` defaults to 30 with a cap of 100, and pages with `--after`. `worker list` and `worker token list` default to 30 with no upper bound and slice locally. RFC 0026 proposes a default of 20 for `agent list`. Legacy `afakt workload list` adds `-q` for bare IDs, while no other `list` command does.
- **Write output contradicts the agent standard.** `ux-cli-agent-002` calls for short plain text for write acknowledgments in agent mode. On `main`, `workload create`, `secret create`, `llm profile create`, `worker token create`, and `agent run` call `ReadOutput`, which resolves agent mode to JSON. Meanwhile `worker token delete` and `workload stop` ignore `--json` on standard output, and `worker remove`, `cordon`, `uncordon`, and `label` ignore output flags altogether.
- **Dry runs disagree on exit status and availability.** `worker token delete --dry-run` exits `1` when a token is missing or used, matching `ux-cli-agent-012`. `worker remove --dry-run` prints that it wouldn't remove a busy worker and exits `0`. Legacy `workload delete` has no `--dry-run`.
- **`logs` splits into two incompatible designs.** `afakt-next workload logs` dumps all stored bytes with no limit and offers `--follow`. It lacks `--tail`, `--offset`, `--max-bytes`, and `--json`. RFC 0026 defines `af agent logs` as a bounded single read (200 lines and 64 KiB) with `--tail`, `--offset`, `--max-bytes`, and `--json`.
- **Verbs and envelope fields drift.** Workers use `remove` where workloads, agents, secrets, and worker tokens use `delete`. Config uses `show` where every other single-item read uses `view`. JSON envelopes mix `snake_case` (`next_after`) with `camelCase` (`timedOut`).

## The kinds today

This table inventories every recurring kind across `af`, `afakt`, `afakt-next`, [RFC 0003](../0003-workload-commands/index.md), and RFC 0026, from `main`'s code and manual pages.

| Kind | Groups on `main` and in proposals | Where groups differ today |
| --- | --- | --- |
| `list` | `workload list` (legacy and `afakt-next`), `worker list`, `worker token list`, `secret list` (draft page), `agent list` (RFC 0026), `kb query` | Default limit 30 vs 20 (`agent`) vs 8,000 bytes (`kb query`). Cap 100 on `afakt-next workload` vs uncapped elsewhere. `--after` only on `afakt-next workload`. `-q` only on legacy `workload`. `total` missing on `worker` and legacy `workload` JSON |
| `view` | `workload view` (legacy and `afakt-next`), `secret view` (draft page), `agent view` (RFC 0026), `config show` (stub) | Verb `show` on `config` vs `view` elsewhere. Draft `secret view` lists only `--json`. `afakt-next workload view` omits exit `2` from help. Legacy `workload view` hides the command behind `--show-command` |
| `create` | `workload create` (legacy and `afakt-next`), `secret create` (`afakt-next` and draft page), `llm profile create`, `worker token create` | `afakt-next` writes emit JSON in agent mode via `ReadOutput`. Plain output varies across bare ID, sentence, and paste block. `--dry-run` appears only in draft `secret create`. No `Idempotency-Key` on `main` |
| `update` | `secret update` and `secret rotate` (draft pages), `worker label`, `worker cordon`, `worker uncordon`, `worker join` | Draft `secret update`/`rotate` take `--dry-run` and `--json`. `worker` state changes omit both. `worker join` prompts interactively with `--yes` |
| `delete` | `workload delete` (legacy, plus planned `--force` and `prune`), `worker token delete`, `worker remove`, `secret delete` (draft page), `agent delete` (RFC 0026) | `worker` uses `remove` and adds `--limit`. Legacy `workload delete` lacks `--dry-run`. `worker remove --dry-run` exits `0` when blocked, while `worker token delete --dry-run` exits `1`. Neither prints JSON on standard output |
| `stop` | `workload stop` (`afakt-next`), `agent stop` (RFC 0026) | `workload stop` ignores `--json` on standard output. RFC 0026 specifies idempotent exit `0` when already ended |
| `run` (attached) | `workload run`, `exec`, `shell` (legacy and `afakt-next`), `workload attach` (RFC 0003) | Legacy `exec` and `shell` exit `1` for afakt errors instead of `125`. `afakt-next workload run` lacks `-t` and `--rm` on `main` |
| `run` (async) | `agent run` (`afakt-next` and RFC 0026) | `afakt-next agent run` outputs JSON in agent mode, omits `agentID` and `next:` hint, and never retries. RFC 0026 defaults to a bare ID with an `Idempotency-Key` and hints `af agent wait` |
| `logs` | `workload logs` (`afakt-next`), `agent logs` (RFC 0026) | `workload logs` prints unbounded split streams with `--follow`, and omits `--tail`, `--offset`, `--max-bytes`, and `--json`. `agent logs` bounds output to 200 lines and 64 KiB with `--json`, without `--follow` |
| `events` | `agent events` (RFC 0026) | None on `main` yet. RFC 0026 proposes bounded one-shot reads with `--after`, `--limit 100`, and `cursor-expired` |
| `wait` | `agent wait` (RFC 0026), planned `workload wait` | None on `main` yet. RFC 0026 proposes 1 to 100 IDs, `--any`, `--timeout`, and JSON output on non-zero exit |
| `result` and `diff` | `agent result` (`afakt-next` and RFC 0026), `agent diff` (RFC 0026), planned `workload diff` | `agent result` splits streams in text and exits `0` only on `Succeeded`. `diff` isn't built yet |
| `check` | `af kb check`, `af pr check`, `afakt config check`, `afaktup check` | Hook flag differs: `af kb check --format hook` vs `af pr check --hook`. `afaktup check` exits `100` when an update exists |

Commands outside these kinds don't represent resource operations: `version`, daemon starters (`afakt server start`, `afakt worker start`), installer commands (`afaktup install`, `update`, `service enable`, `service disable`), knowledge-base utilities (`af kb assemble`, `export`, `generate-id`), `afakt secret reveal`, and harness hook commands (`af agent check-command`). Those commands follow `ux-cli-agent`, `ux-cli-human`, and `errors-and-exit-codes` directly.

## Scope and settled ground

- **Two programs, one standard.** `af` is the everyday program for agents and the operator, and `afakt` is for administration. These rules bind both programs and put agents first.
- **Automatic agent mode.** `af` and `afakt` switch to agent mode automatically when they detect a harness (`ux-cli-agent-001`).
- **Approved standards don't change without notice.** `ux-cli-agent`, `ux-cli-human`, and `errors-and-exit-codes` remain in force. Where a proposed rule touches an approved rule, it appears below as an open question rather than an unrecorded override.
- **Docker verbs remain on `workload`.** `workload` keeps Docker's verbs (`run`, `exec`, `shell`, `attach`, `stop`, `logs`), while `view` names single-record inspection across every group.
- **No backwards compatibility.** Under the [changes rule](../../../../../rules/engineering/changes.yaml), a command that changes to match this RFC replaces its old spelling or flag in the same change, with no alias.
- **Streaming waits for its own RFC.** [Shared options and checks](shared.md#contract-for-later-streaming) records what a later `--follow` or `--watch` design has to preserve.

## Changes for RFC 0003 and RFC 0026

This RFC doesn't edit [RFC 0003](../0003-workload-commands/index.md) or RFC 0026. Once the operator approves this RFC, those proposals adjust as follows.

| Proposal | Adjustments to match these rules |
| --- | --- |
| [RFC 0003](../0003-workload-commands/index.md) (Workload commands) | Bound `workload logs` to 200 lines and 64 KiB by default, add `--tail`, `--offset`, `--max-bytes`, and `--json`, and align `--follow` with the streaming contract. Add `--dry-run` and `--json` to `workload delete`. Support `--json` on `workload stop` and return `0` when already stopped. Drop `-q` from `workload list`. Keep `run`, `exec`, `shell`, and `attach` as the attached-execution kind |
| RFC 0026 (Agent commands) | Raise `agent list` default `--limit` from 20 to 30 (max 100) and add `--after` paging (`next_after`) beside the `events` cursor. Use `snake_case` for top-level command-line JSON envelope keys (`timed_out`, `next_offset`) while keeping embedded API objects in `camelCase`. Cap `agent events --limit` at 500. Support `--json` uniformly on `agent run`, `stop`, and `delete` (including `dry_run: true`). Replace its placeholder note on command types with a reference to this RFC |

## Open questions

The table lists each open decision with the **proposed** recommendation used across this RFC.

| Question | Proposed recommendation | What another choice changes |
| --- | --- | --- |
| **Default `--limit` for `list`:** 30 or 20? | **30 default, 100 max**, matching `afakt-next workload list`, `worker list`, `worker token list`, `tables.mdx`, and `gh` | Picking 20 changes `WorkloadListLimit`, all existing `list` commands on `main`, and the command-line table guide |
| **JSON on writes (`ux-cli-agent-002` and `ux-cli-agent-008`):** require `--json` on every write, and default writes to plain text in agent mode? | **Yes.** Keep `ux-cli-agent-002` (short plain text default for writes in agent mode), add a `WriteOutput` helper so writes don't inherit `ReadOutput`'s JSON default, and require `--json` on every write including `--dry-run` | Defaulting writes to JSON in agent mode amends `ux-cli-agent-002` and breaks direct shell ID capture (`ID=$(af agent run ...)`) |
| **Agent detection (`ux-cli-agent-001`):** add the Antigravity environment variable? | **Yes.** Amend `ux-cli-agent-001` and `IsAgent` to recognize `ANTIGRAVITY_AGENT` beside `AI_AGENT`, `CLAUDECODE`, and `CODEX_THREAD_ID` | Without it, `agy` sessions have to pass `--json` manually on every read |
| **`worker remove` vs `worker delete`:** unify on `delete`? | **Rename `worker remove` to `worker delete`** with no alias (`changes-001`). Every resource then uses `delete` | Keeping `remove` adds a second deletion verb to `CheckTree` as a documented exception for detaching a remote peer |
| **Command-line JSON envelope casing:** `snake_case` envelope + `camelCase` API objects, or `camelCase` everywhere? | **`snake_case` for top-level JSON keys in the envelope** (`schema_version`, `total`, `next_after`, `cursor`, `more`, `dry_run`, `timed_out`, `next_offset`, `hint`, `exit_code`) and **`camelCase` for embedded API objects** | Using `camelCase` for new envelope keys leaves `schema_version` and `exit_code` as the only `snake_case` fields and changes `afakt-next workload list`'s `next_after` |
| **Explicit `--idempotency-key` flag on writes:** expose a flag or keep keys internal? | **Automatic per-invocation `Idempotency-Key` (`must`), plus optional `--idempotency-key KEY` (proposed) on `create` and async `run`** for cross-invocation retry after uncertain results | Keeping keys internal-only omits the flag and requires callers to check `list` before retrying after a process crash |
| **`--dry-run` on `create` and `update` (`ux-cli-agent-012`):** mandatory or optional? | **Mandatory on `delete` and confirmed writes (`ux-cli-agent-012`), optional on `create` and `update`** where the server runs real pre-write checks (such as `secret create`) | Making `--dry-run` mandatory on every `create` and `update` forces server endpoints and client code for simple creates that have no side-effect preview |

## Pages

| Page | Covers |
| --- | --- |
| [Rules by kind](kinds.md) | Contract for each recurring command kind (behavior, limits, arguments, options, output, exit statuses) and draft rule text |
| [Shared options and checks](shared.md) | Limits, paging, filters, output modes, dry runs, write retries, streams and exit codes, streaming contract, comparison with Docker/`kubectl`/`gh`, and automated checks |
