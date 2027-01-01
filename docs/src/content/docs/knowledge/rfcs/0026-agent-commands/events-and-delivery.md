---
type: RFC Page
title: Events and delivery
description: The monotonic database event history with opaque cursors, why command-line watching departs from NATS, transactional subscriptions, and per-harness session wake-ups.
x-afakt-id: 01mb7fhfjjeb88p6yr2mhf6rks
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T02:05:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T02:05:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, events]
sidebar: {label: Events and delivery, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Events and delivery

A coordinating session often starts five or ten agents at once. Polling each launch by ID wastes turns. Keeping one background wait command open per run leaks processes and breaks after a restart. afakt solves both problems with two layers: a monotonic filtered event history in the database, and an ack-gated wake-up bridge that reads that same history.

![On afakt-server, the agent dispatcher writes launch state, an event history row, a durable subscription, and an outbox row into the server database in one SQL transaction. The event history API queries filtered rows by cursor from that database and serves metadata-only events over HTTPS Server-Sent Events to the local wake-up bridge on the operator's computer. The bridge delivers wake-up notices to Claude Code over a Model Context Protocol channel and to Codex via codex queue, while agy uses a blocking wait return. Each session advances the cursor through the bridge only after reading the event. Separately, the outbox relay publishes change hints from the database to NATS AFAKT_EVENTS, which still notifies the web UI over WebSocket to reread.](./events-delivery.d2)

## The event history and its cursor

### Monotonic ordering across SQLite and PostgreSQL

Launch lifecycle transitions write a row into an `agent_event_history` table in the same database transaction as the launch state change. To assign `position`, the transaction increments a **single-row counter table** (`agent_event_counter`) as the **last write of the transaction** before `COMMIT`:

1. Both SQLite (write lock) and PostgreSQL (row-level exclusive lock on the counter row) serialize the counter increment right at commit time.
2. No earlier transaction can commit a lower `position` *after* a reader has already observed a higher `position`.
3. A reader polling `WHERE position > :cursor ORDER BY position ASC` never skips late-committing transactions.

**Why not the alternatives?**

- **Not a NATS sequence:** NATS `AFAKT_EVENTS` drops events after 24 hours or 256 MiB, and resets readers on embedded restarts. It also can't filter by starter or labels.
- **Not a plain database `SEQUENCE` or `AUTOINCREMENT`:** PostgreSQL allocates sequence values before commit. A slow transaction with sequence 100 commits after transaction 101, so a reader at cursor 101 permanently misses row 100.
- **Not UUIDv7:** timestamps collide and commit out of order across concurrent connections for the same reason.

### Opaque cursor token and history ID

The server wraps `(history_id, position)` into one opaque, server-wide cursor token such as `h1:4820` (or base64url encoding of the same fields). `history_id` is a random identifier created once per database initialization and rotated automatically if an operator restores a database backup. Callers treat the cursor as opaque and never parse or compare numbers across servers.

### History row schema

Rows store only metadata needed for routing and filtering, excluding prompts, answers, stderr, and free text from agents:

| Column | Purpose |
| --- | --- |
| `position` | Monotonic integer from the one-row counter |
| `occurred_at` | Commit timestamp in UTC |
| `agent_id`, `launch_id` | Target agent and launch IDs |
| `revision` | Launch record revision after the transition |
| `kind` | `launch.queued`, `launch.started`, `launch.ended`, `launch.needs_input`, or `launch.unreachable` |
| `state`, `outcome`, `reason`, `exit_code` | Current launch state and terminal fields |
| `needs_input` | Boolean flag when an Agent Client Protocol (ACP) turn waits on a permission or human question |
| `starter_principal`, `starter_harness`, `starter_session_id` | Who started the launch, used for `--owner` and `--session` filters |
| `labels` | Key-value labels set at launch creation, used for `--label` filters |

### Retention, expiry, and recovery

- **Retention:** history rows stay in the database as long as their launch record stays. Deleting a task or conversation deletes its history rows with it, and retention sweeps never orphan a live cursor without notice.
- **`410 cursor-expired`:** if a caller passes a cursor whose `history_id` doesn't match the current database (after a restore) or whose `position` falls below the server's retained floor, `GET /api/v1/agent-events` returns HTTP `410` with error code `cursor-expired`. The server **never** restarts without notice from 0 or from the present time.
- **Lossless recovery:** on `410 cursor-expired`, the caller runs `GET /api/v1/agent-launches` (`af agent list --json`) with the same filters. The server reads the current counter value **before** querying the rows and returns that `cursor` in the list response. The caller updates its view from the list and resumes `watch` from that cursor without missing transitions that happened during the list query.

### Departure from the events architecture draft

The [design for event delivery](../../engineering/architecture/events/delivery.md) proposes reading the NATS stream `AFAKT_EVENTS` to watch changes. **This RFC departs from that on purpose for agent watching:**

- `AFAKT_EVENTS` keeps only 24 hours or 256 MiB and evicts oldest messages under load.
- In embedded mode, every restart of `afakt-server` forces a `reset` on NATS readers.
- NATS subjects (`afakt.events.<project>.<kind>.<id>`) can't filter by starter session, owner, or launch labels without leaking every event to every watcher.

`AFAKT_EVENTS` keeps its job as the web UI's low-latency hint to reread, and webhooks may remain beside the cursor API for external integrations. The database history table is the authoritative source for `af agent watch`, `af agent wait`, and session wake-ups.

## Delivery into a session

Push delivery works as one more reader of `GET /api/v1/agent-events` backed by durable subscriptions.

### Transactional subscriptions

When a caller starts an agent (`POST /api/v1/agent-tasks` or `POST /api/v1/agent-conversations`) with session attributes present and without `--no-subscribe`, the server creates or updates a durable subscription for that session in the **same database transaction as the launch**:

- The subscription stores the target session (`harness`, `session_id`), filter criteria (defaulting to launches started by that session, or custom `--label` filters), and `acked_cursor`. When creating a new subscription, the server initializes `acked_cursor` to the position right before the new launch's `queued` row. When updating an existing subscription for a later launch, the server never moves `acked_cursor`: only an explicit acknowledgment moves `acked_cursor`. Earlier unread events remain behind it until the session acknowledges them.
- Because launch creation and subscription creation or update share one commit, a caller can never launch an agent and forget or fail to subscribe before the agent finishes.

### Ack-gated cursor and repeatable wake-ups

A wake-up is a knock on the door, never proof of delivery:

1. The local `af` wake-up bridge (`af agent channel` or background session listener) reads unread events after `acked_cursor`.
2. When one or more unread events match a session, the bridge sends one coalesced knock to that session (for example, `afakt event: 3 launches ended (agent_launch_01…, …); run af agent watch --ack sub_01…`).
3. **The server advances `acked_cursor` only when the session explicitly reads and acknowledges the events** (`af agent watch --ack SUB_ID` or the Model Context Protocol (MCP) `read_events` tool).
4. If the session crashed, missed the knock, or restarted, the unread events remain behind `acked_cursor` and repeat on the next delivery interval.

### Coalescing, rate limits, and prompt-injection hygiene

- **Coalescing:** if five launches end while a session is mid-turn, the bridge sends one coalesced notice instead of five knocks.
- **Rate limits:** at most one wake-up knock per 10 seconds per session, and at most 20 unacknowledged automated knocks before pausing until the session reads or a person intervenes.
- **Zero untrusted text:** a wake-up notice contains only structured afakt fields (event count, `agent_id`, `launch_id`, `state`, `outcome`, `reason`, `exit_code`, `needs_input`). It never includes agent stdout, stderr, answers, or error text from inside a workload, preventing indirect prompt injection into the coordinating session.
- **Explicit framing:** every wake-up arrives labeled as an afakt system event (never phrased as instructions from the operator). The receiving model treats it as status data.

### Wake-up mechanism by harness

Each harness offers a different way to wake an idle session on the operator's computer. Every claim below states the check behind it:

| Harness | Wake-up mechanism in v1 | Verified source | Behavior when idle or busy |
| --- | --- | --- | --- |
| **Claude Code** | Local MCP channel served by `af` (`af agent channel`), requiring `--dangerously-load-development-channels server:<NAME>` (research preview, operator's call whether the flag is acceptable) or an approved plugin. Fallback without the flag: one background `af agent wait --session <ID> --any` | Checked Anthropic's Claude Code channels documentation (`code.claude.com`, documentation only). `--channels` accepts only allowlisted or organization-approved plugins, while a custom local server requires `--dangerously-load-development-channels server:<NAME>` in an interactive session with startup confirmation | With the flag (or an approved plugin), pushes a structured channel notification into an idle session without polling, and the session calls the MCP `read_events` tool to advance `acked_cursor`. Without the flag, the session doesn't receive channel push notifications from the custom `af` server. Running one `af agent wait --session <ID> --any` in the background wakes an idle Claude Code session when the command exits, after which it reads and acknowledges events via `af agent watch --ack` |
| **Codex** | `codex queue --thread <CODEX_THREAD_ID> --message <TEXT> --resume` | Verified with `codex queue --help`, which has `--thread`, `--message`, `--resume`, and `--remote` in `codex-cli 0.180.0` on the operator's computer and in `0.171.0` on a Linux agent computer | Queues the notice for delivery at the end of the current turn. `--resume` wakes an idle thread on the local Codex daemon |
| **Antigravity (`agy`)** | One blocking `af agent wait --session <ID> --any` per session, moved by `agy` to a background task after its wait window (no external push hook exists yet) | Verified with `agy --help` and `agy server --help` (`1.6.7`, no external queue or push command), plus one headless run of `agy` 1.6.7 (`--no-server -p --output-format stream-json`), in which a 25-second shell command moved to a background task and the turn ended | Tried in that one headless run: when the command finished, `agy` woke after its turn had ended, with a high-priority system message containing the exit status and output. Whether an idle interactive session wakes is untried. One wait call replaces one background task per run. Native external push waits for upstream `agy` support |

**Claude Code custom channels are a research preview.** Anthropic's channels documentation (`code.claude.com`) restricts `--channels` to plugins on Anthropic's allowlist or an organization's `allowedChannelPlugins` list. Loading a custom local MCP channel server such as `af agent channel` requires starting interactive Claude Code with `--dangerously-load-development-channels server:<NAME>` and confirming the startup warning. Claude Code ignores the flag in non-interactive (`-p`) mode. A session started without that flag doesn't receive channel push notifications from `af`, so it falls back to running one `af agent wait --session <ID> --any` in the background (which works today because Claude Code wakes an idle session when a background command ends). Whether `--dangerously-load-development-channels server:<NAME>` is acceptable for everyday sessions is the operator's call.

### Fit with the Conversations RFC

[RFC 0016](../0016-conversations-screen/index.md) defines how server-hosted conversations wake when child work finishes. Those conversations read the **same** `agent_event_history` table and durable subscription rows inside the server, writing a quiet notice from afakt into the conversation's inbox without needing the local `af` wake-up bridge. This RFC leaves conversation-to-conversation messaging and operator attention lines entirely to RFC 0016.
