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
3. **Messages follow strict arrival order.** `af agent send` stores each message in the server before returning, and `--interrupt` cancels the running turn without jumping the queue. Callers can read back the text of any message that ends as `DeliveryUnknown` or `Interrupted`.
4. **Fencing protects both the server and clients.** An owner lease and `owner_epoch` in the database fence the session owner, while the writer lease and `writer_epoch` fence attached clients. Control events go into their own stream so output floods can't evict them.
5. **Restarts follow what stopped.** A worker restart doesn't interrupt a turn, because the workload and its proxy keep running. A server restart still marks a running turn as `Interrupted` and ends the instance, because the ACP client runs in the server.
6. **Every byte from an adapter counts as hostile input.** Size, UTF-8, depth, schema, rate, and permission checks protect the server, backed by a negative test suite and a per-harness conformance suite.

**Scope.** Tasks come first. Conversations appear only where they share the session owner and `session/load`. `Headless` stays supported as an explicit mode and refuses messages.

**Unverified trial dependency.** A trial of `af agent send` with all three harnesses against fake model providers runs beside this draft. Sections that depend on its measurements include an open note so its results can enter before approval.

## Settled rulings

These rulings apply to every page in this proposal:

- Every harness runs over ACP by default once this RFC takes effect, Codex included. `Headless` remains supported and refuses messages.
- A running agent task takes further messages with `af agent send`.
- The ACP client runs in `afakt-server`, and the worker and proxy only relay bytes.
- A workload keeps running when its worker stops, and a restarted worker takes over the supervisors that it started.
- afakt never alters a harness. It runs the vendor's unaltered program and puts the token in place outside the workload.
- A server that takes over a session during a turn marks the turn as `Interrupted` and never sends that message again ([`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml)).
- The server delivers messages to the agent in the order in which they arrived ([`messages-in-order`](../../../../../requirements/server/messages-in-order.yaml)). This departs from an earlier session draft that let `--interrupt` jump ahead of queued messages.
- Every change replaces the old way in the same pull request, without backwards compatibility code ([`changes-001`](../../../../../rules/engineering/changes.yaml)).

## Decisions to make

This table lists every open choice, its recommendation, and the page that weighs the trade-offs.

| Choice | Recommendation | Page |
| --- | --- | --- |
| Go ACP client: wrap `coder/acp-go-sdk` or build a thin client on afakt's strict `wire` and `wirecheck` packages? | Build a thin internal client behind a small `acp.Client` interface, because afakt uses seven outbound and two inbound methods and needs strict duplicate-key, UTF-8, depth, and schema checks on hostile input | [Transport and adapters](transport.md#go-acp-client) |
| How does a caller recover the text of a `DeliveryUnknown` or `Interrupted` message? | Keep the text in `AFAKT_CONTENT` and expose `GET /api/v1/agent-tasks/{id}/messages/{messageID}` (and `af agent view ID --message MESSAGE_ID`) while keeping the list route free of text | [Turns, permissions, and send](turns-and-messages.md#recovering-a-lost-message) |
| Does `--interrupt` jump ahead of queued messages? | No. Cancel the running turn, then deliver waiting messages in arrival order to meet `messages-in-order` | [Turns, permissions, and send](turns-and-messages.md#interrupts) |
| How long may a turn go without sending a frame before afakt ends it? | 20 minutes without a valid ACP frame, above the 16-minute timeout for Model Context Protocol (MCP) tools | [Turns, permissions, and send](turns-and-messages.md#turn-deadlines-and-ignored-cancels) |
| How long does afakt wait after `session/cancel` before ending the adapter? | 30 seconds, subject to the running trial's measurement during active tool calls | [Turns, permissions, and send](turns-and-messages.md#turn-deadlines-and-ignored-cancels) |
| How does an unattended `agy` task handle `session/request_permission`? | Test `agy` mode `auto` first. If `agy` still asks in a workload, allow a narrow unattended rule that answers `allow_once` (never `allow_always`) when no writer holds the lease and no `allowedCommands` restriction applies | [Turns, permissions, and send](turns-and-messages.md#permission-requests) |
| Does a worker restart still interrupt a running ACP turn? | No. The workload proxy connects directly to the server. The turn goes on while the worker restarts and takes over the supervisor | [Ownership and restarts](ownership-and-restarts.md#restarts-during-a-turn) |
| Does a server restart still interrupt a running ACP turn and end the instance? | Yes. Reattaching to a live adapter mid-turn without its JSON-RPC state risks deadlocks and duplicate side effects | [Ownership and restarts](ownership-and-restarts.md#restarts-during-a-turn) |
| How do control events avoid eviction during agent output floods? | Store control events in a dedicated control stream separate from the capped agent-output stream, because JetStream enforces byte caps per stream rather than per subject | [Hostile input and limits](security-and-limits.md#control-events-and-output-floods) |
| Should ACP launches duplicate raw ACP standard output in workload output storage? | No. Store container standard error in workload output storage, and let the session owner write checked ACP envelopes to the session transcript | [Transport and adapters](transport.md#boundary-with-workload-output-and-streaming) |
| Which source is authoritative for usage and spend? | The LLM gateway, tagged with the active turn on the server. Record per-prompt ACP usage only as informational fallback metadata | [Harnesses, usage, and tests](harnesses-and-results.md#usage-and-results) |
| What are the caps for lines, rate, per-turn output, and pending permissions? | 768 KiB per line, JSON depth 64, 10 s write deadline, 100 ms or 64 KiB coalescing, 256 events/s rate cap, 16 MiB per-turn byte budget, 32 MiB output stream cap, and 16 pending permissions | [Hostile input and limits](security-and-limits.md#limits) |

## Pages

| Page | Covers |
| --- | --- |
| [Transport and adapters](transport.md) | ACP client placement, the byte path diagram, the boundary with workload output and streaming, starting and ending each adapter, image needs, deadlines, and the Go client choice |
| [Turns, permissions, and send](turns-and-messages.md) | Turn and message states, `af agent send`, HTTP routes and exit codes, message recovery, interrupts in arrival order, turn deadlines, unattended permission requests, and how tasks differ from conversations |
| [Ownership and restarts](ownership-and-restarts.md) | Session owner fencing, database and stream write order, server/worker/guest restarts during a turn, and `session/load` with `continuationPolicy` |
| [Hostile input and limits](security-and-limits.md) | Threat model for adapter output, unified limits table, separate control stream, coalescing, permission fencing, and distinct failure reasons |
| [Harnesses, usage, and tests](harnesses-and-results.md) | One comparison table for Claude Code, Codex, and `agy`, what trials proved and left open, usage and results, the conformance suite, and the hostile-input suite |
| [Steps to build](steps.md) | Module layout, ordered steps of at most 400 added lines per pull request, what old code each step deletes, and architecture pages to update after approval |
| [Proposed requirements](requirements.md) | Draft requirements in `docs/src/requirements/` for what this design promises, with verification tests |
