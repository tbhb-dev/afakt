---
type: RFC Page
title: Shared options and output
description: Shared flags, output and exit statuses, and constraints on later streaming.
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
sidebar: {label: Shared options and output, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Shared options and output

## Bounds and continuation

| Read | Default | Bounds and continuation |
| --- | --- | --- |
| `list` | 30 records | `--limit` from 1 to 100, with opaque `--after` from `next_after` |
| `events` | 100 records | `--limit` from 1 to 500, with opaque `--after` from `cursor` |
| `logs` | 200 lines and 64 KiB | `--tail` of at least 1 line or `--offset` from byte 0. Apply `--max-bytes` from 1 byte to 1 MiB alongside either |

Zero and negative limits are usage errors. Page by cursor, without page numbers. An expired event cursor returns exit `1` and `cursor-expired`, with a hint to get a fresh cursor with `list --json`. Use explicit field flags for filters. Different flags intersect, repeated labels all match, and comma-separated enum choices match any listed value. Reject invalid filters with a usage error. Keep free-form filters local to `af kb query` and use pages or offsets for server-backed reads.

## Writes

The boolean `--dry-run` flag validates against the server when the write uses one. It runs without side effects and returns the same exit status as a write from the same starting state. JSON includes `dry_run: true`. It never prompts and rejects `--yes`. Where a command needs confirmation and can't prompt, refuse and name `--yes` and `--dry-run`. Use `--force` only to override a documented safety refusal and list the blockers when refusing.

Generate one `Idempotency-Key` for a non-idempotent write and reuse it on automatic retries. The proposed `--idempotency-key` lets callers supply that key on `create` and async `run`. On an uncertain outcome, exit `1` with `unknown-result` or `launch-unconfirmed` and a `list` or `view` hint. For revision-checked updates and deletes, send `If-Match` and retry a mismatch at most once, only if the change still applies to the re-read state.

## Output and exit status

Resolve output mode once under the agent rules. Inherit `--json`, `--plain`, and `--format human|plain|json` across groups. Structured reads default to compact JSON for agents. Writes default to plain acknowledgments and accept explicit JSON. JSON results include `schema_version`. The proposed command-line envelope uses `snake_case` around API objects with `camelCase` fields. Conflicting output flags fail with a text usage diagnostic.

Write results to standard output. Put progress, warnings, errors, prompts, and hints on standard error. On an outcome failure, `check`, `result`, and `wait` can write a bounded result alongside the diagnostic. Attached execution and split text logs can also carry process output on standard error. Screen external text for terminal control sequences on terminals and preserve raw text in pipes and files.

Use exit `0` for success, `1` for usage, refusal, failed outcomes or server failure, `2` for interrupts or declined confirmation, and `4` for missing credentials. Content writes use `3` when a check refuses the write and `75` when the target changed. Attached execution uses the [workload statuses](kinds.md#run).

## Contract for later streaming

Snapshots remain bounded by default, including in agent mode. Reserve `--follow` for logs and `--watch` for events. Start from the selected log window or event cursor, and document the default starting point. A watch without a cursor starts at the current server position. Reserve `-f` for following and `-w` for watching. JSON streams emit one compact object per line. Specify the schema version in each record or in a documented header. Flush each record and put reconnect notices on standard error. Resume from the last delivered offset or cursor. Report gaps or cursor expiry explicitly. An interrupt exits `2`, and an unrecoverable drop exits `1`. Both leave the remote run going.

## Effects on approved commands

Bound workload logs by default in human mode too. Apply the shared envelope casing and keep workload log following within the streaming contract. These changes affect [RFC 0003](../0003-workload-commands/index.md) and [RFC 0030](../0030-output-streaming/reading.md#af-workload-logs). Drop ID-only `-q` from workload lists. Provide JSON and a preview on delete. An already-ended stop succeeds and can report its result in JSON.

For [RFC 0026](../0026-agent-commands/index.md), raise the default limit on `agent list` from 20 to 30 and add list paging. Cap event reads at 500. Apply the shared JSON casing to envelopes and make JSON available on agent run, stop, and delete and its preview.
