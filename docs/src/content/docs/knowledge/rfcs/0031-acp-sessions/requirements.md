---
type: RFC Page
title: Proposed requirements
description: Draft requirements in docs/src/requirements/ for what Agent Client Protocol sessions and `af agent send` promise, with their conditions and verification tests.
x-afakt-id: 01mb82fgqdftk8k862taaa5221
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, security]
sidebar: {label: Requirements, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Proposed requirements

These draft requirements live under `docs/src/requirements/` with status `draft` and move to `approved` with the code of their step. Words in bold are the fields of `x-afakt-ears`.

Existing approved and draft requirements that continue to bind without change:

- [`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml): the server never sends an interrupted turn's message again.
- [`messages-in-order`](../../../../../requirements/server/messages-in-order.yaml): the server delivers messages to the agent in arrival order, including messages sent with `--interrupt`.
- [`transcript-without-gaps`](../../../../../requirements/server/transcript-without-gaps.yaml): a returning viewer continues after its last entry.
- [`message-sender-recorded`](../../../../../requirements/server/message-sender-recorded.yaml): the server records the sender from the authenticated caller.
- [`conversation-stored-before-shown`](../../../../../requirements/server/conversation-stored-before-shown.yaml): updates commit before viewers see them.
- [`repeated-request`](../../../../../requirements/server/repeated-request.yaml): repeated requests with one `Idempotency-Key` return the original record or `422` on mismatch.
- [`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml): terminal output escapes control sequences and directional characters before display.

## For the server

In each row below, `system` is `server`, and Agent Client Protocol (ACP) refers to the harness protocol.

| File in `server/` | Condition | What the server does | Shown by |
| --- | --- | --- | --- |
| [`acp-hostile-input.yaml`](../../../../../requirements/server/acp-hostile-input.yaml) | **If** an Agent Client Protocol (ACP) adapter sends a line over 768 KiB, invalid UTF-8, nesting over 64 levels, duplicate keys, a schema violation, or a foreign session ID | refuse the frame without panicking, record a distinct protocol error, and end that adapter without affecting any other session | Hostile stand-in adapter runs all malformed frame cases and a fuzz target while a second session completes |
| [`acp-control-events-kept.yaml`](../../../../../requirements/server/acp-control-events-kept.yaml) | **While** an ACP adapter floods output past the output stream cap | keep every control event of the session (`created`, `prompt`, `permission`, `answered`, `turn_end`, `interrupted`, and `ended`) intact | Adapter emits 14,700 updates per second past the output cap, and every control record remains readable |
| [`acp-fenced-owner.yaml`](../../../../../requirements/server/acp-fenced-owner.yaml) | **When** another server takes over a session's owner lease at a higher epoch | refuse every database write, transcript append, and adapter input write from the stale owner | Racing server instances contend for one session on SQLite and PostgreSQL. The stale epoch fails every write while the higher epoch succeeds |
| [`acp-cancel-deadline.yaml`](../../../../../requirements/server/acp-cancel-deadline.yaml) | **If** an ACP adapter doesn't end its turn within 45 seconds of the first `session/cancel` (after one repeat at 0.5 seconds) | end the adapter and record the launch failure as `CancelIgnored` | Stand-in adapter ignores `session/cancel`, dies at 45 seconds with `CancelIgnored`, and queued messages remain intact |
| [`acp-permission-fenced.yaml`](../../../../../requirements/server/acp-permission-fenced.yaml) | **If** an ACP adapter sends a permission request outside a prompted turn, for an unknown or completed tool call, with malformed options, or for another session | refuse the request with `cancelled`, record `permission_refused`, and never answer any request with an `always` option where a single-use option applies | Hostile stand-in sends each invalid permission case (including during an unsolicited turn) and a disguised `allow_always` option, and none succeeds |
| [`acp-message-text-readable.yaml`](../../../../../requirements/server/acp-message-text-readable.yaml) | **When** an accepted message ends as `DeliveryUnknown`, `Interrupted`, or `Failed` | serve its original text through the single-message route without sending it to the harness again | Server crashes after recording `Delivering`, restarts with the message in `DeliveryUnknown`, and `GET .../messages/{messageID}` returns the exact original text |
| [`acp-task-close-race.yaml`](../../../../../requirements/server/acp-task-close-race.yaml) | **When** a task's last turn ends while a `POST /messages` request arrives | decide in one transaction whether the message starts the next turn or receives `409 RunClosed` | Concurrent senders race turn completion 100 times on SQLite and PostgreSQL, and every `202` message runs |
| [`acp-worker-restart-survives.yaml`](../../../../../requirements/server/acp-worker-restart-survives.yaml) | **When** `afakt-worker` restarts during a running ACP turn | keep the turn running without interruption or lost bytes while the restarted worker takes over the supervisor | Worker restarts mid-turn in a real workload and the turn finishes with a complete transcript |

## For the command-line tool

In each row below, `system` is `agent commands`.

| File in `command-line-tool/agent-commands/` | Condition | What the command does | Shown by |
| --- | --- | --- | --- |
| [`agent-send-idempotent.yaml`](../../../../../requirements/command-line-tool/agent-commands/agent-send-idempotent.yaml) | **When** `af agent send` loses the server's answer after sending a request | retry with the same `Idempotency-Key` so the server neither stores a second message nor cancels a second turn | Proxy drops the first `202` response on a `send --interrupt`, the command-line tool retries, and one message and one cancel exist |
| [`agent-send-unchanged.yaml`](../../../../../requirements/command-line-tool/agent-commands/agent-send-unchanged.yaml) | **When** a caller gives `af agent send` text with `-p`, `-f`, or standard input | send that text unchanged and refuse calls that supply both or neither | Text containing quotes, line breaks, and a leading hyphen arrives unchanged across all three input paths |
