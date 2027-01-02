---
type: RFC
title: Agent sessions and agent send
description: How afakt-server drives Claude Code, Codex, and agy over the Agent Client Protocol inside a workload, and how `af agent send` sends messages to a running task.
x-afakt-id: 01mb82fgpqfd593mkww1ytcvg6
x-afakt-label: RFC-0031
x-afakt-rfc-status: approved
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

**The operator approved this RFC,** and nobody has built its design yet.

On `main`, afakt runs Claude Code, Codex, and Antigravity (`agy`) only in print mode (`Headless`), where each launch reads one prompt on standard input and takes no further messages. Neither `internal/` nor `images/workload-agents/` contains any Agent Client Protocol (ACP) client or adapter code yet. This RFC designs how `afakt-server` drives all three harnesses over ACP inside a workload, and how `af agent send` gives a running task further messages.

1. **The session owner runs in `afakt-server`.** `afakt-workload-proxy` and `afakt-guest-agent` copy bytes on two-way task tunnels and never parse ACP. `afakt-worker` stays outside the byte path. The proxy opens the streams to the server, with a [right of its own](transport.md#the-proxys-right-to-the-streams) that's proposed.
2. **Each harness runs unaltered as the container's PID 1.** Claude Code runs through `claude-agent-acp`, Codex through `codex-acp`, and `agy` through `agy acp`. Closing standard input ends the adapter and stops the workload.
3. **Messages follow strict arrival order.** `af agent send` stores each message in the server before returning, and `--interrupt` cancels the running turn (including a harness-started turn) without jumping the queue. It leaves file edits and background processes intact. Callers can read back the text of any message that ends as `DeliveryUnknown`, `Interrupted`, or `Failed`.
4. **Fencing protects both the server and clients.** An owner lease and `owner_epoch` in the database fence the session owner, while the writer lease and `writer_epoch` fence attached clients. The transcripts of all sessions share two streams of a fixed size, one for control events and one for output, so output floods can't evict control events. A transcript has no size cap for now, and the server records how large each one grew.
5. **Restarts follow what stopped.** A worker restart doesn't interrupt a turn, because the workload and its proxy keep running. A server restart still marks a running turn as `Interrupted` and ends the instance, because the ACP client runs in the server.
6. **Every byte from an adapter counts as hostile input.** Size, UTF-8, depth, schema, rate, and permission checks protect the server, backed by a negative test suite and a per-harness conformance suite.

**Scope.** Tasks come first. Conversations appear only where they share the session owner and `session/load`. `Headless` stays supported as an explicit mode and refuses messages.

**Trial basis.** A single-run `send` trial ran on Linux `x86-64` under Cloud Hypervisor and outside a workload against a made-up provider and credentials, with unaltered Claude Code `2.1.352` (`claude-agent-acp` `0.120.1`), Codex `0.180.0` (`codex-acp` `2.18.0`), and `agy acp` `1.6.4`, using a vsock stand-in wrapper for live standard input because `afakt-server` on `main` can't pass live standard input into a workload yet. Its findings set the protocol rules, deadlines, delivery detection, background-command handling, and build steps below. [Harnesses, usage, and tests](harnesses-and-results.md#what-the-send-trial-proved-and-what-stays-untried) records what stays untried.

## Settled rulings

These rulings apply to every page in this RFC:

- Every harness runs over ACP by default once this RFC takes effect, Codex included. `Headless` remains supported and refuses messages.
- A running agent task takes further messages with `af agent send`.
- The ACP client runs in `afakt-server`, and the worker and proxy only relay bytes.
- A workload keeps running when its worker stops, and a restarted worker takes over the supervisors that it started.
- afakt never alters a harness. It runs the vendor's unaltered program and puts the token in place outside the workload.
- A server that takes over a session during a turn marks the turn as `Interrupted` and never sends that message again ([`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml)). A task's own `spec.prompt` is [the one exception](ownership-and-restarts.md#loading-a-session-in-a-new-launch), where the new conversation doesn't hold the task.
- The server delivers messages to the agent in the order in which they arrived ([`messages-in-order`](../../../../../requirements/server/messages-in-order.yaml)). This departs from an earlier session draft that let `--interrupt` jump ahead of queued messages.
- Every change replaces the old way in the same pull request, without backwards compatibility code ([`changes-001`](../../../../../rules/engineering/changes.yaml)).

## Settled points

The linked page has the reasons for each point.

| Point | What holds | Page |
| --- | --- | --- |
| A task's `spec.prompt` after a takeover | A server that takes over a task's session during the first turn sends `spec.prompt` again only where the new conversation doesn't hold the task (`Memory`, `None`, or a failed `session/load`). [The design for tasks](../../engineering/architecture/agents/tasks-and-conversations.md#continuation-policy) does so, and [`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml) allows it. afakt never sends a queued message again | [Ownership and restarts](ownership-and-restarts.md#loading-a-session-in-a-new-launch) |
| Go ACP client | A thin internal client behind a small `acp.Client` interface, and no wrapper around `coder/acp-go-sdk`, because afakt uses seven outbound and two inbound methods and needs strict duplicate-key, UTF-8, depth, and schema checks on hostile input | [Transport and adapters](transport.md#go-acp-client) |
| Text of a `DeliveryUnknown`, `Interrupted`, or `Failed` message | afakt keeps it in `AFAKT_CONTENT`. A caller reads it with `GET /api/v1/agent-tasks/{id}/messages/{messageID}` (and `af agent view ID --message MESSAGE_ID`), and the list route has no text | [Turns, permissions, and send](turns-and-messages.md#recovering-a-lost-message) |
| `--interrupt` and queued messages | It doesn't jump ahead. afakt cancels the running turn and then delivers waiting messages in arrival order, which meets `messages-in-order` | [Turns, permissions, and send](turns-and-messages.md#interrupts) |
| Conversation output after a cancelled turn | afakt doesn't collect `/mnt/workload/output` for a `Cancelled` turn. It collects after `Completed` turns, on idle suspension, and at instance end, and never treats per-turn output after a cancel as an at-rest snapshot | [Harnesses, usage, and tests](harnesses-and-results.md#results-of-a-task-and-a-conversation) |
| When the adapter took a prompt (`Delivering -> Delivered`) | Only on the first `agent_message_chunk`, `tool_call`, or `session/prompt` response, never on metadata updates (`session_info_update`, `available_commands_update`). `DeliveryUnknown` covers the whole wider window before output | [Turns, permissions, and send](turns-and-messages.md#turn-lifecycle) |
| A silent turn | afakt ends it after 20 minutes without a valid ACP frame, which is above the 16-minute timeout for Model Context Protocol (MCP) tools | [Turns, permissions, and send](turns-and-messages.md#turn-deadlines-and-ignored-cancels) |
| An ignored `session/cancel` | afakt repeats `session/cancel` once after 0.5 seconds if the turn hasn't settled, and ends the adapter 45 seconds after the first one, which clears `claude-agent-acp`'s 30-second forced-cancel timer | [Turns, permissions, and send](turns-and-messages.md#turn-deadlines-and-ignored-cancels) |
| A turn that Claude Code starts itself after a background command | afakt records it as an `unsolicited_turn` and refuses any `session/request_permission` inside it (`cancelled`). `--interrupt` cancels it. Any other prompt sent meanwhile gets a flag that says it overlaps the turn | [Turns, permissions, and send](turns-and-messages.md#background-commands-and-unsolicited-turns) |
| Background commands at the end of a task | A task doesn't wait for them, and `agy` doesn't get a cleanup of its own. The task closes intake and ends the adapter (and its container cgroup) after the last turn. With `agy`, where a background command keeps the turn open, the 20-minute silent-turn deadline, `spec.timeLimit`, or a caller's `--interrupt` or `stop` applies | [Turns, permissions, and send](turns-and-messages.md#the-end-of-a-task) |
| Live workload standard input | A generic `workloads` step (Step 2) bridges `afakt-server` over `serverlink` through `afakt-workload-proxy` to `main`'s guest `taskInput`, `endTaskInput`, and `taskOutput` streams, before the ACP session owner | [Steps to build](steps.md#ordered-build-plan) |
| Permission requests of an unattended `agy` task | Step 10 tests `agy` mode `auto`. If `agy` still asks in a workload, a narrow unattended rule answers `allow_once` (never `allow_always`) when no writer holds the lease and no `allowedCommands` restriction applies | [Turns, permissions, and send](turns-and-messages.md#permission-requests) |
| A worker restart during a turn | It doesn't interrupt the turn. The workload proxy connects directly to the server, and the turn goes on while the worker restarts and takes over the supervisor | [Ownership and restarts](ownership-and-restarts.md#restarts-during-a-turn) |
| A server restart during a turn | It interrupts the turn and ends the instance, because reattaching to a live adapter mid-turn without its JSON-RPC state risks deadlocks and duplicate side effects | [Ownership and restarts](ownership-and-restarts.md#restarts-during-a-turn) |
| Control events during an output flood | They go into a control stream apart from the output stream, because JetStream enforces byte caps per stream rather than per subject | [Hostile input and limits](security-and-limits.md#control-events-and-output-floods) |
| Streams of sessions | All sessions share the two streams. NATS sets each stream's size aside, so a stream for each session would leave room for five sessions in the built-in store that `main` has. The server caps each session's control events, and measures each transcript | [Storage and room](storage.md#why-not-a-stream-for-each-session) |
| A size cap on a transcript | None for now, to learn how much agents use. The server records the size of each turn's and session's transcript, and a later limit can rest on those numbers | [Storage and room](storage.md#no-size-cap) |
| Deleting a transcript | Only deleting its task or conversation does that. When the room is full, afakt takes no new ACP work until somebody deletes one | [Storage and room](storage.md#what-deletes-a-transcript) |
| A disk with little free room (proposed) | With less than 10 GiB free, the server refuses new launches. Running ones wait and say so. The server doesn't remove what it stored | [Storage and room](storage.md#a-disk-with-little-free-room) |
| Sizes of the session streams and the built-in store | 256 MiB for control events and 1 TiB for output. The built-in store's size is the sum of its parts, and the part for logs follows draft RFC-0030 | [Storage and room](storage.md#how-much-room) |
| Raw ACP standard output | It doesn't also go into workload output storage. Container standard error goes there, and the session owner writes checked ACP envelopes to the session transcript | [Transport and adapters](transport.md#boundary-with-workload-output-and-streaming) |
| The source of usage and spend | The LLM gateway, tagged with the active turn on the server. Per-prompt ACP usage is only informational fallback metadata | [Harnesses, usage, and tests](harnesses-and-results.md#usage-and-results) |
| Caps | 768 KiB per line, JSON depth 64, 10 s write deadline, 100 ms or 64 KiB coalescing, 256 events/s rate cap, 4 MiB of control events for each session, and 16 pending permissions | [Hostile input and limits](security-and-limits.md#limits) |

## Pages

| Page | Covers |
| --- | --- |
| [Transport and adapters](transport.md) | ACP client placement, the byte path diagram, the boundary with workload output and streaming, starting and ending each adapter, image needs, deadlines, and the Go client choice |
| [Turns, permissions, and send](turns-and-messages.md) | Turn and message states, `af agent send`, HTTP routes and exit codes, message recovery, interrupts in arrival order, turn deadlines, unattended permission requests, and how tasks differ from conversations |
| [Ownership and restarts](ownership-and-restarts.md) | Session owner fencing, database and stream write order, server/worker/guest restarts during a turn, and `session/load` with `continuationPolicy` |
| [Transcript storage and room](storage.md) | The shared streams, who enforces each limit, how the server measures transcript sizes, the size of the built-in store, what happens when it or its disk is full, and what deletes a transcript |
| [Hostile input and limits](security-and-limits.md) | Threat model for adapter output, unified limits table, separate control stream, coalescing, permission fencing, and distinct failure reasons |
| [Harnesses, usage, and tests](harnesses-and-results.md) | One comparison table for Claude Code, Codex, and `agy`, what trials proved and left open, usage and results, the conformance suite, and the hostile-input suite |
| [Steps to build](steps.md) | Module layout, ordered steps of at most 400 added lines per pull request, what old code each step deletes, and architecture pages that each step updates |
| [Draft requirements](requirements.md) | Draft requirements in `docs/src/requirements/` for what this design promises, with verification tests |
