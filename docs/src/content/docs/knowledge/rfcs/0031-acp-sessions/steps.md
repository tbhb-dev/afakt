---
type: RFC Page
title: Steps to build
description: Where the Agent Client Protocol and send code goes under the module layout, ordered pull requests of at most 400 added lines each, what old code each step removes, and pages to update after approval.
x-afakt-id: 01mb82fgqafdy84r56y5rqxcn9
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, go]
sidebar: {label: Steps to build, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Steps to build

## Module layout

All new Go code belongs in the `agents` module and the shared API trees under [RFC-0018](../0018-module-layout/index.md#the-folders), with zero imports from `workloads` back into `agents`:

| Path | Owns |
| --- | --- |
| `images/workload-agents/` | Pinned `claude-agent-acp` and `codex-acp` layers beside the existing harness layers |
| `api/acp/v1/` | Embedded JSON Schemas for Agent Client Protocol (ACP) envelopes, `session/update`, `session/request_permission`, and RPC params and results |
| `api/agents/v1/` and `internal/httpapi/agents/` | `POST` and `GET /api/v1/agent-tasks/{id}/messages`, `GET /api/v1/agent-tasks/{id}/messages/{messageID}`, and matching conversation message routes |
| `internal/modules/agents/config.go` | Constants for all ACP timeouts, line/rate/byte caps, and lease durations |
| `internal/modules/agents/internal/adapters/acp/` | `acp.Client` interface and thin strict client built on afakt's `wire` and `wirecheck` scanners |
| `internal/modules/agents/internal/domain/` | Turn and message state transitions, arrival-order queue rules, atomic intake-close rules, permission fencing, and failure-reason mapping |
| `internal/modules/agents/internal/app/` | Session owner loop, message service, permission router, and takeover recovery with `session/load` |
| `internal/modules/agents/internal/store/` | SQLite and PostgreSQL migrations for `agent_sessions`, `agent_launch_sessions`, `agent_messages`, and `agent_session_permission_requests` |
| `internal/modules/agents/internal/cli/af/` | `af agent send` and `af agent view --message` |

## Prerequisites

- **Workloads two-way task tunnels** across the proxy-server and guest-proxy connections ([RFC-0019](../0019-workload-trust-boundary/steps.md) and the workload output-streaming RFC).
- **Task routes and database-backed agent launches** ([Order of work](../../engineering/architecture/agents/spec/steps.md#steps), step 4).
- **Running `send` trial results** folded into this RFC before flipping any harness to ACP.

## Ordered build plan

Each step splits into small pull requests of **at most 400 added lines of Go or Starlark code**. Following [`changes-001`](../../../../../rules/engineering/changes.yaml), every step deletes the old path it replaces in the same pull request. It doesn't leave transition flags, aliases, or fallback code behind.

| Step | Pull requests (<= 400 added lines each) | What it adds | What it deletes in the same change |
| --- | --- | --- | --- |
| **1. Adapters in the image** | 1a: pin `claude-agent-acp` and `codex-acp` in `images/workload-agents/`. 1b: image version test and `agy acp` Landlock loopback check | Both external ACP adapters in the agents image and verification that all three binaries start in a guest | None (net new adapters) |
| **2. Strict ACP wire client** | 2a: `api/acp/v1/` schemas and bounded `jsontext` line reader. 2b: `acp.Client` interface and thin RPC client. 2c: hostile-input negative suite and fuzz test | Panic-proof ACP framing, response correlation, schema checks, and a 10 s write deadline | None (no ACP client exists on `main`) |
| **3. Session and message store** | 3a: SQLite and PostgreSQL migrations for `agent_sessions`, `agent_launch_sessions`, `agent_messages`, and `agent_session_permission_requests`. 3b: repository with `owner_epoch` and `writer_epoch` fencing plus atomic intake close | Durable leases and fenced queue transitions with `AFAKT_CONTENT` refs | None (replaces no existing tables) |
| **4. Single-turn ACP session owner** | 4a: dual JetStream stream writer (control and coalesced output) with back-pressure and byte budget. 4b: session owner lifecycle (`initialize`, `session/new`, `set_mode`, `set_config_option`, one prompt, `[255, 0]` clean exit). 4c: wire `mode: ACP` in agent dispatcher and LLM gateway turn tagging | End-to-end single-turn ACP tasks with distinct failure reasons and gateway turn usage | Removes the temporary `400` refusal of `mode: ACP` for harnesses that pass Step 4's trial |
| **5. Message queue and `af agent send`** | 5a: `POST/GET .../messages` and `GET .../messages/{messageID}` routes with idempotency and sender recording. 5b: multi-turn drain loop and atomic close race in session owner. 5c: `af agent send` (without `--interrupt`) and `af agent view --message` | Queued follow-up turns in strict arrival order and recovery of `DeliveryUnknown` / `Interrupted` message text | Removes any placeholder refusal on the task message route |
| **6. Interrupts and deadlines** | 6a: `--interrupt` flag, `session/cancel`, and 30 s `CancelIgnored` stop. 6b: 20 m `AgentStalled` silent-turn deadline | Mid-turn cancellation preserving arrival order for queued messages, plus hung-turn protection | None |
| **7. Takeover and `session/load`** | 7a: server startup sweep and `owner_epoch` lease takeover marking running turns `Interrupted` and ending old instances. 7b: `session/load` with replay suppression plus continuation prompt and `continuationPolicy` fallback | Safe server restarts and task continuation after crashes or `CancelIgnored` | None |
| **8. Permission fencing and routing** | 8a: permission request checking with `toolCallId` tracking and the 16-pending cap. 8b: unattended harness rules (including settled `agy` rule) and writer-lease routing | Safe unattended and interactive permission handling | None |
| **9. Conformance and default flip** | 9a: per-harness conformance suite on Cloud Hypervisor, `vz`, and Hyper-V. 9b: flip default `mode` from `Headless` to `ACP` across server, command-line tool, tests, and docs | ACP as the default mode for all three harnesses. `Headless` remains an explicit mode | Removes the `Headless` default branch, its default-mode tests, and the temporary ACP refusal guards |
| **10. Conversation attach integration** | 10a: WebSocket endpoint that reads control and output streams with distinct slow-reader and evicted-cursor close codes. 10b: conversation `idleTimeout` and `af agent attach` | Live multi-viewer conversations sharing the same session owner and transcript | None |

## Architecture pages to update after approval

Once the operator approves this RFC, each step updates the architecture pages it touches in the same pull request (never before approval):

| Page | Update |
| --- | --- |
| [Agent execution](../../engineering/architecture/agents/execution.md) | Update the message rules so tasks accept `af agent send`, update the session design with the dual-stream transcript, and note that worker restarts don't interrupt ACP turns |
| [Tasks and conversations](../../engineering/architecture/agents/tasks-and-conversations.md) | Add the task message routes (`POST/GET .../messages` and `GET .../messages/{messageID}`) and update the note that tasks take no messages |
| [States of a launch](../../engineering/architecture/agents/spec/states.md) | Add the distinct ACP failure reasons (`AdapterExited`, `ProtocolOversize`, `ProtocolError`, `AgentStalled`, `AgentUnresponsive`, `CancelIgnored`, `OutputBudgetExceeded`, `TranscriptFull`, `RelayLost`) |
| [Rendering for each harness](../../engineering/architecture/agents/spec/rendering.md) | Update the ACP adapter table with pinned versions and trial results, plus the settled `agy` unattended mode |
| [Runtime view](../../engineering/architecture/06-runtime-view.md) | Clarify that `afakt-worker` restarts leave ACP turns running while `afakt-server` restarts interrupt them |
| [The conversations screen](../0016-conversations-screen/index.md) | Note that tasks now accept messages via `af agent send` while keeping the web screen's composer scoped as designed |
