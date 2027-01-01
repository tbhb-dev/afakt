---
type: RFC
title: Agent sessions and agent send
description: Proposes how afakt-server drives Claude Code, Codex, and agy over the Agent Client Protocol inside a workload, and how `af agent send` sends messages to a running task.
x-afakt-id: 01mb82fgpqfd593mkww1ytcvg6
x-afakt-label: RFC-0031
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
tags: [agents, sessions, workloads]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent sessions and agent send

## Summary

On `main`, afakt runs Claude Code, Codex, and Antigravity (`agy`) only in print mode (`Headless`), where each launch reads one prompt on standard input and takes no further messages. Neither `internal/` nor `images/workload-agents/` contains any Agent Client Protocol (ACP) client or adapter code yet. This RFC designs how `afakt-server` drives all three harnesses over ACP inside a workload, and how `af agent send` gives a running task further messages.

1. **The session owner runs in `afakt-server`.** `afakt-workload-proxy` and `afakt-guest-agent` copy bytes on two-way task tunnels and never parse ACP. `afakt-worker` stays outside the byte path.
2. **Each harness runs unaltered as the container's PID 1.** Claude Code runs through `claude-agent-acp`, Codex through `codex-acp`, and `agy` through `agy acp`. Closing standard input ends the adapter and stops the workload.
3. **Messages follow strict arrival order.** `af agent send` stores each message in the server before returning, and `--interrupt` cancels the running turn (including a harness-started turn) without jumping the queue. It leaves file edits and background processes intact. Callers can read back the text of any message that ends as `DeliveryUnknown`, `Interrupted`, or `Failed`.
4. **Fencing protects both the server and clients.** An owner lease and `owner_epoch` in the database fence the session owner, while the writer lease and `writer_epoch` fence attached clients. The transcripts of all sessions share two streams of a fixed size, one for control events and one for output, so output floods can't evict control events.
5. **Restarts follow what stopped.** A worker restart doesn't interrupt a turn, because the workload and its proxy keep running. A server restart still marks a running turn as `Interrupted` and ends the instance, because the ACP client runs in the server.
6. **Every byte from an adapter counts as hostile input.** Size, UTF-8, depth, schema, rate, and permission checks protect the server, backed by a negative test suite and a per-harness conformance suite.

**Scope.** Tasks come first. Conversations appear only where they share the session owner and `session/load`. `Headless` stays supported as an explicit mode and refuses messages.

**Trial basis.** A single-run `send` trial ran on Linux `x86-64` under Cloud Hypervisor and outside a workload against a made-up provider and credentials, with unaltered Claude Code `2.1.352` (`claude-agent-acp` `0.120.1`), Codex `0.180.0` (`codex-acp` `2.18.0`), and `agy acp` `1.6.4`, using a vsock stand-in wrapper for live standard input because `afakt-server` on `main` can't pass live standard input into a workload yet. Its findings set the protocol rules, deadlines, delivery detection, background-command handling, and build steps below. [Harnesses, usage, and tests](harnesses-and-results.md#what-the-send-trial-proved-and-what-stays-untried) records what stays untried.

## Settled rulings

These rulings apply to every page in this proposal:

- Every harness runs over ACP by default once this RFC takes effect, Codex included. `Headless` remains supported and refuses messages.
- A running agent task takes further messages with `af agent send`.
- The ACP client runs in `afakt-server`, and the worker and proxy only relay bytes.
- A workload keeps running when its worker stops, and a restarted worker takes over the supervisors that it started.
- afakt never alters a harness. It runs the vendor's unaltered program and puts the token in place outside the workload.
- A server that takes over a session during a turn marks the turn as `Interrupted` and never sends that message again ([`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml)). Whether this covers a task's own `spec.prompt` is [an open choice](#decisions-to-make).
- The server delivers messages to the agent in the order in which they arrived ([`messages-in-order`](../../../../../requirements/server/messages-in-order.yaml)). This departs from an earlier session draft that let `--interrupt` jump ahead of queued messages.
- Every change replaces the old way in the same pull request, without backwards compatibility code ([`changes-001`](../../../../../rules/engineering/changes.yaml)).

## Decisions to make

This table lists every open choice, its recommendation, and the page that weighs the trade-offs.

| Choice | Recommendation | Page |
| --- | --- | --- |
| May a server that takes over a task's session during the first turn send `spec.prompt` again, although [`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml) says never to send that turn's message again? | Yes, but only where the new conversation doesn't hold the task (`Memory`, `None`, or a failed `session/load`), because [the design for tasks](../../engineering/architecture/agents/tasks-and-conversations.md#continuation-policy) already does so, and the requirement then says so. Never send a queued message again. With a no, such a task couldn't continue. It would end `Failed` (`Interrupted`) with its `Queued` messages `Refused`, and the design for tasks would change | [Ownership and restarts](ownership-and-restarts.md#loading-a-session-in-a-new-launch) |
| Go ACP client: wrap `coder/acp-go-sdk` or build a thin client on afakt's strict `wire` and `wirecheck` packages? | Build a thin internal client behind a small `acp.Client` interface, because afakt uses seven outbound and two inbound methods and needs strict duplicate-key, UTF-8, depth, and schema checks on hostile input | [Transport and adapters](transport.md#go-acp-client) |
| How does a caller recover the text of a `DeliveryUnknown`, `Interrupted`, or `Failed` message? | Keep the text in `AFAKT_CONTENT` and expose `GET /api/v1/agent-tasks/{id}/messages/{messageID}` (and `af agent view ID --message MESSAGE_ID`) while keeping the list route free of text | [Turns, permissions, and send](turns-and-messages.md#recovering-a-lost-message) |
| Does `--interrupt` jump ahead of queued messages? | No. Cancel the running turn, then deliver waiting messages in arrival order to meet `messages-in-order` | [Turns, permissions, and send](turns-and-messages.md#interrupts) |
| How does a conversation collect `/mnt/workload/output` after a cancelled turn? | Skip per-turn collection on a `Cancelled` turn (collect only after `Completed` turns, idle suspension, or instance end), and never treat per-turn output after a cancel as an at-rest snapshot | [Harnesses, usage, and tests](harnesses-and-results.md#results-of-a-task-and-a-conversation) |
| How does afakt decide that the adapter took a prompt (`Delivering -> Delivered`)? | Only on the first `agent_message_chunk`, `tool_call`, or `session/prompt` response, never on metadata updates (`session_info_update`, `available_commands_update`). Keep `DeliveryUnknown` honest across the wider pre-output window | [Turns, permissions, and send](turns-and-messages.md#turn-lifecycle) |
| How long may a turn go without sending a frame before afakt ends it? | 20 minutes without a valid ACP frame, above the 16-minute timeout for Model Context Protocol (MCP) tools | [Turns, permissions, and send](turns-and-messages.md#turn-deadlines-and-ignored-cancels) |
| How long does afakt wait after `session/cancel` before ending the adapter, and should it repeat the cancel? | 45 seconds (clearing `claude-agent-acp`'s 30-second forced-cancel timer), with one repeated `session/cancel` after 0.5 seconds if the turn hasn't settled | [Turns, permissions, and send](turns-and-messages.md#turn-deadlines-and-ignored-cancels) |
| How should afakt handle a Claude Code self-started turn after a background command? | Record it as an `unsolicited_turn`, refuse any `session/request_permission` inside it (`cancelled`), let `--interrupt` cancel it, and flag any non-interrupt prompt sent meanwhile as overlapping with it | [Turns, permissions, and send](turns-and-messages.md#background-commands-and-unsolicited-turns) |
| Should a task wait for background commands after its last turn, or add harness-specific cleanup for `agy`? | No. Tasks close intake and end the adapter (and its container cgroup) after the last turn. For `agy`, where a background command keeps the turn open, rely on the 20-minute silent-turn deadline, `spec.timeLimit`, or caller `--interrupt`/`stop` | [Turns, permissions, and send](turns-and-messages.md#the-end-of-a-task) |
| Which build step adds live workload standard input? | Add a dedicated generic `workloads` step (Step 2) bridging `afakt-server` over `serverlink` through `afakt-workload-proxy` to `main`'s existing guest `taskInput`, `endTaskInput`, and `taskOutput` streams before building the ACP session owner | [Steps to build](steps.md#ordered-build-plan) |
| How does an unattended `agy` task handle `session/request_permission`? | Test `agy` mode `auto` first. If `agy` still asks in a workload, allow a narrow unattended rule that answers `allow_once` (never `allow_always`) when no writer holds the lease and no `allowedCommands` restriction applies | [Turns, permissions, and send](turns-and-messages.md#permission-requests) |
| Does a worker restart still interrupt a running ACP turn? | No. The workload proxy connects directly to the server. The turn goes on while the worker restarts and takes over the supervisor | [Ownership and restarts](ownership-and-restarts.md#restarts-during-a-turn) |
| Does a server restart still interrupt a running ACP turn and end the instance? | Yes. Reattaching to a live adapter mid-turn without its JSON-RPC state risks deadlocks and duplicate side effects | [Ownership and restarts](ownership-and-restarts.md#restarts-during-a-turn) |
| How do control events avoid eviction during agent output floods? | Store control events in a control stream apart from the output stream, because JetStream enforces byte caps per stream rather than per subject | [Hostile input and limits](security-and-limits.md#control-events-and-output-floods) |
| May sessions share two streams, although [Agent execution](../../engineering/architecture/agents/execution.md#sessions-and-agent-start) records a stream for each session? | Yes. NATS sets each stream's size aside, so a stream for each session leaves room for five sessions in the built-in store. The server then enforces each session's limits. With a no, the store has to grow by 36 MiB for each session that's kept, and a full store takes no new session | [Storage and room](storage.md#why-not-a-stream-for-each-session) |
| What deletes a transcript, and when? | Only deleting its task or conversation. When the room is full, afakt takes no new ACP work until somebody deletes. The other choices are to remove the output of ended sessions, the oldest first, at 90%, which keeps prompts and approvals, or to delete by age. Either keeps new work starting without a person, but loses output that the design otherwise keeps until a delete | [Storage and room](storage.md#what-deletes-a-transcript) |
| How large are the session streams and the built-in store? | 256 MiB for control events, 2 GiB for output, and 12 GiB for the built-in store, which also holds the 8 GiB of logs of draft RFC-0030. Smaller streams take new work for a shorter time | [Storage and room](storage.md#how-much-room) |
| Should ACP launches duplicate raw ACP standard output in workload output storage? | No. Store container standard error in workload output storage, and let the session owner write checked ACP envelopes to the session transcript | [Transport and adapters](transport.md#boundary-with-workload-output-and-streaming) |
| Which source is authoritative for usage and spend? | The LLM gateway, tagged with the active turn on the server. Record per-prompt ACP usage only as informational fallback metadata | [Harnesses, usage, and tests](harnesses-and-results.md#usage-and-results) |
| What are the caps for lines, rate, per-turn output, and pending permissions? | 768 KiB per line, JSON depth 64, 10 s write deadline, 100 ms or 64 KiB coalescing, 256 events/s rate cap, 16 MiB per-turn byte budget, 4 MiB of control events and 32 MiB of output for each session, and 16 pending permissions | [Hostile input and limits](security-and-limits.md#limits) |

## Pages

| Page | Covers |
| --- | --- |
| [Transport and adapters](transport.md) | ACP client placement, the byte path diagram, the boundary with workload output and streaming, starting and ending each adapter, image needs, deadlines, and the Go client choice |
| [Turns, permissions, and send](turns-and-messages.md) | Turn and message states, `af agent send`, HTTP routes and exit codes, message recovery, interrupts in arrival order, turn deadlines, unattended permission requests, and how tasks differ from conversations |
| [Ownership and restarts](ownership-and-restarts.md) | Session owner fencing, database and stream write order, server/worker/guest restarts during a turn, and `session/load` with `continuationPolicy` |
| [Transcript storage and room](storage.md) | The shared streams, who enforces each limit, the size of the built-in store, what happens when it's full, and what deletes a transcript |
| [Hostile input and limits](security-and-limits.md) | Threat model for adapter output, unified limits table, separate control stream, coalescing, permission fencing, and distinct failure reasons |
| [Harnesses, usage, and tests](harnesses-and-results.md) | One comparison table for Claude Code, Codex, and `agy`, what trials proved and left open, usage and results, the conformance suite, and the hostile-input suite |
| [Steps to build](steps.md) | Module layout, ordered steps of at most 400 added lines per pull request, what old code each step deletes, and architecture pages to update after approval |
| [Proposed requirements](requirements.md) | Draft requirements in `docs/src/requirements/` for what this design promises, with verification tests |
