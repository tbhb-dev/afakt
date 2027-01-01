---
type: RFC Page
title: Steps to build
description: Where the Agent Client Protocol and send code goes under the module layout, ordered pull requests of at most 400 added lines each, tests included, what old code each step removes, and which pages each step updates.
x-afakt-id: 01mb82fgqafdy84r56y5rqxcn9
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, go]
sidebar: {label: Steps to build, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Steps to build

## Module layout

All Agent Client Protocol (ACP) and send Go code belongs in the `agents` module and the shared API trees under [RFC-0018](../0018-module-layout/index.md#the-folders), while the generic live standard-input and output bridge belongs in the `workloads` module and `serverlink`, with zero imports from `workloads` back into `agents`:

| Path | Owns |
| --- | --- |
| `images/workload-agents/` | Pinned `claude-agent-acp` and `codex-acp` layers beside the existing harness layers |
| `api/workloads/v1/`, `internal/modules/workloads/`, `internal/modules/workloads/internal/adapters/supervisor/` | Live `stdin` container flag (mutually exclusive with static `stdinContent`) and server interface methods for opening a live main-process I/O stream |
| `internal/modules/workloads/afaktworkloadproxy/` and `internal/platform/serverlink/` | Generic byte bridge on requests that the proxy opens. It forwards live `stdin` writes and the end of the input from `afakt-server`'s response to `guestclient.Session.Input`, and streams `stdout` from `guestclient.Session.Output` to `afakt-server` |
| `internal/modules/identity/`, `internal/platform/spiffe/`, `api/workload/v1/`, `internal/httpapi/workload/` | The [token for the streams](transport.md#the-proxys-right-to-the-streams) (proposed), and the stream routes that take only it |
| `api/acp/v1/` | Embedded JSON Schemas for Agent Client Protocol (ACP) envelopes, `session/update`, `session/request_permission`, and RPC params and results |
| `api/agents/v1/` and `internal/httpapi/agents/` | `POST` and `GET /api/v1/agent-tasks/{id}/messages`, `GET /api/v1/agent-tasks/{id}/messages/{messageID}`, and matching conversation message routes |
| `internal/modules/agents/config.go` | Constants for all ACP timeouts, line, rate, and control-event caps, the disk floor, and lease durations |
| `internal/modules/agents/internal/adapters/nats/` and `internal/platform/events/nats/` | The transcript streams, their appends and purges, the size of the built-in store, and the free room of its disk |
| `internal/modules/agents/internal/adapters/acp/` | `acp.Client` interface and thin strict client built on afakt's `wire` and `wirecheck` scanners |
| `internal/modules/agents/internal/domain/` | Turn and message state transitions, single-prompt and cancel-wait invariants, unsolicited-turn handling, arrival-order queue rules, atomic intake-close rules, permission fencing, and failure-reason mapping |
| `internal/modules/agents/internal/app/` | Session owner loop, message service, permission router, and takeover recovery with `session/load` |
| `internal/modules/agents/internal/store/` | SQLite and PostgreSQL migrations for `agent_sessions`, `agent_launch_sessions`, `agent_session_turns`, `agent_messages`, and `agent_session_permission_requests` |
| `internal/modules/agents/internal/cli/af/` | `af agent send`, `af agent view --message`, the transcript sizes in `view`, and the command that deletes a task or a conversation |

## Prerequisites

- **What `main` already has for guest I/O.** Inside the guest, `afakt-guest-agent` (`api/guest/v1/`, `internal/httpapi/guest/streams.go`, and `tasks.go`) and `internal/guestclient/streams.go` already provide live streaming `taskInput`, explicit `endTaskInput`, and offset-based `taskOutput`, and `afakt-workload-proxy` already holds a `serverlink.Link` connection to `afakt-server`. Step 2 below adds what `main` lacks (a live `stdin` option on the containers that `afakt-server` starts, the proxy's right to the streams, and a `serverlink` bridge for live task streams) instead of treating it as an external prerequisite.
- **Task routes and database-backed agent launches** ([Order of work](../../engineering/architecture/agents/spec/steps.md#steps), step 4).
- **`af agent view` and `af agent wait`** (RFC-0026). No step here builds them. Step `5g` adds the transcript sizes to `view`. Step 6c adds the states of messages to both, and `--message` to `view`.
- **Delete routes** for tasks and conversations ([Routes](../../engineering/architecture/agents/tasks-and-conversations.md#routes)). `main` has none. Steps `6d` and `11d` add the transcript's part, and the route too if it's still missing. Step `6e` adds the `af` command.
- **Conversation routes** ([Routes](../../engineering/architecture/agents/tasks-and-conversations.md#routes)) for Step 11. No step here creates them.
- **The host log of draft RFC-0030 isn't a prerequisite,** and no step here waits for it. Whoever builds that log counts the ACP bridge's bytes there, to keep its positions right. The count is `total`, the `stdout` bytes of the process that the proxy has passed on to the session owner so far. A byte that the proxy sends again doesn't count twice. As that RFC proposes, the proxy reports it in `outputPassedOn`, and the supervisor moves the log's position on and writes a `PassedOn` gap.
- **Conformance coverage for untried paths** (macOS, Windows, `arm64`, real providers, `session/load`, `agy` mode and `thought_level`) in Step 10 before flipping any harness's default mode to ACP.

## Ordered build plan

Each step splits into small pull requests of **at most 400 added lines of Go or Starlark code, counting test files**. Following [`changes-001`](../../../../../rules/engineering/changes.yaml), every step deletes the old path it replaces in the same pull request. It doesn't leave transition flags, aliases, or fallback code behind.

| Step | Pull requests (<= 400 added lines each) | What it adds | What it deletes in the same change |
| --- | --- | --- | --- |
| **1. Adapters in the image** | 1a: pin `claude-agent-acp` (tried at `0.120.1`) and `codex-acp` (tried at `2.18.0`) in `images/workload-agents/`. 1b: image version test and `agy acp` Landlock loopback check | Both external ACP adapters in the agents image and verification that all three binaries start in a guest | None (net new adapters) |
| **2. Live workload standard input and output** | 2a: add a live-stdin flag to the workload container spec and claim receipt (`api/workloads/v1/`, `internal/modules/workloads/`, `supervisor.go`), mutually exclusive with static `stdinContent`. The container then starts with `stdin: true` and skips single-shot `sendInput`. 2b: add the proxy's [right to the streams](transport.md#the-proxys-right-to-the-streams) (proposed). The server issues the token for an instance that it started with a live input, also without a model account, and the supervisor gets it and hands it to the proxy. 2c: bridge live `taskInput`, `endTaskInput`, and `taskOutput` (`stdout`) between `afakt-server` and `afakt-guest-agent` through `afakt-workload-proxy` over `serverlink`, on [requests that the proxy opens](transport.md#who-opens-the-streams) and that take only that token (disconnects never call `endTaskInput`, and `stderr` remains on workload output storage). `2d`: expose live main-process I/O open, write, close-stdin, and read-stdout on the `workloads` server interface with an end-to-end Cloud Hypervisor test. The bridge also takes the server's confirmed `stdout` offset back to the proxy, which holds `outputEnd` until the server's offset reaches the end. | Live bidirectional standard input and output for any workload main container without a stand-in wrapper | `2b` replaces the supervisor's renewal that gets the proxy a token for models alone. Static `stdinContent` stays for `Headless` launches and one-shot workloads |
| **3. Strict ACP wire client** | 3a: `api/acp/v1/` schemas and bounded `jsontext` line reader. 3b: `acp.Client` interface and thin RPC client enforcing single in-flight `session/prompt` and wait-for-response after cancel. 3c: hostile-input negative suite and fuzz test | Panic-proof ACP framing, response correlation, schema checks, and a 10 s write deadline | None (no ACP client exists on `main`) |
| **4. Session and message store** | 4a: SQLite and PostgreSQL migrations for `agent_sessions`, `agent_launch_sessions`, `agent_session_turns`, `agent_messages`, and `agent_session_permission_requests`. 4b: repository with `owner_epoch` and `writer_epoch` fencing plus atomic intake close. It also records the text references of messages and turns. `4c`: the content sweep counts those references, so that it keeps the message texts that the transcript refers to. Without that, it deletes them after a day | Durable leases and fenced queue transitions with `AFAKT_CONTENT` refs | None (replaces no existing tables) |
| **5. Single-turn ACP session owner** | 5a: the [transcript streams](storage.md#shared-streams) with the purge permission that deleting needs on an outside NATS. The built-in store's limit goes from 1 GiB to the sum of its parts, and 1 TiB and 2 GiB cover them without `AFAKT_LOGS`. The step of draft RFC-0030 that makes `AFAKT_LOGS` adds its part. 5b: the stream writer (control and coalesced output) with expected subject sequences and back-pressure. It records the [size of each turn's and session's transcript](storage.md#the-size-of-a-transcript), and confirms each `stdout` offset after it stores the update. 5c: the cap of each session's control events. It also adds the size histograms, their log record, and a new owner's count of what the recorded sizes miss. `5d`: an alarm at 80% of a stream and `TranscriptStoreFull` past 90%. `5e`: the [check of the disk's free room](storage.md#a-disk-with-little-free-room), with its alarm, refusal, and wait. 5f: session owner lifecycle (`initialize`, `session/new`, `set_mode`, `set_config_option`, one prompt with `agent_message_chunk`/`tool_call`/response delivery detection, `endTaskInput` clean exit) over Step 2's live workload I/O bridge. `5g`: the transcript sizes in the task's route and `af agent view`. `5h`: wire `mode: ACP` in agent dispatcher and LLM gateway turn tagging | End-to-end single-turn ACP tasks with distinct failure reasons and gateway turn usage | Removes the temporary `400` refusal of `mode: ACP` for harnesses that pass Step 5's trial. 5a removes the 1 GiB of the built-in store |
| **6. Message queue and `af agent send`** | 6a: task `POST/GET .../messages` and `GET .../messages/{messageID}` routes with idempotency and sender recording. 6b: multi-turn drain loop and atomic close race in session owner (never sending a second `session/prompt` while one is open). 6c: `af agent send` (without `--interrupt`), `af agent view --message`, and the message states in `af agent view` and `wait`. `6d`: a deleted task's [transcripts go](storage.md#what-deletes-a-transcript). `6e`: an `af` command that deletes a task, and with it the transcript | Queued follow-up turns in strict arrival order and recovery of `DeliveryUnknown`, `Interrupted`, and `Failed` message text | Removes any placeholder refusal on the task message route |
| **7. Interrupts, unsolicited turns, and deadlines** | 7a: `--interrupt` flag (including help text on edits and `setsid`/background processes), `session/cancel` with 0.5 s repeat, wait-for-response guard, and 45 s `CancelIgnored` stop. 7b: record Claude Code unsolicited turns (`unsolicited_turn`) with overlap flagging and `--interrupt` cancellation, and pass through Codex idle `tool_call_update` events. 7c: 20 m `AgentStalled` silent-turn deadline | Mid-turn cancellation preserving arrival order, safe background-command handling across harnesses, and hung-turn protection | None |
| **8. Takeover and `session/load`** | 8a: server startup sweep and `owner_epoch` lease takeover marking running turns `Interrupted` (or `DeliveryUnknown`) and ending old instances. 8b: `session/load` with replay suppression plus continuation prompt and `continuationPolicy` fallback | Safe server restarts and task continuation after crashes or `CancelIgnored` | None |
| **9. Permission fencing and routing** | 9a: permission request checking (prompted `Running` turns only, refusing unsolicited turns) with `toolCallId` tracking and the 16-pending cap. 9b: unattended harness rules (including the [`agy` rule](turns-and-messages.md#permission-requests)) and writer-lease routing | Safe unattended and interactive permission handling | None |
| **10. Conformance and default flip** | 10a: per-harness conformance suite on Cloud Hypervisor, `vz`, and Hyper-V (covering macOS, Windows, `arm64`, real providers, `session/load`, background commands, and `agy` settings). 10b: flip default `mode` from `Headless` to `ACP` across server, command-line tool, tests, and docs | ACP as the default mode for all three harnesses. `Headless` remains an explicit mode | Removes the `Headless` default branch, its default-mode tests, and the temporary ACP refusal guards |
| **11. Conversation messages and attach** | 11a: conversation `POST/GET .../messages` and `GET .../messages/{messageID}` routes on the same message service. 11b: WebSocket endpoint that reads control and output streams, with a close code for a slow reader. It also adds the transcript sizes to the conversation's route. 11c: conversation `idleTimeout` and `af agent attach`. `11d`: a deleted conversation's transcripts go, and the command of `6e` deletes a conversation too | Conversation messages and live multi-viewer conversations sharing the same session owner and transcript | None |

**Step 10a makes Step 6 usable.** Step 6 builds `send`, but the server refuses it (`409 MessagesUnsupported`) for each harness until that harness passes the [conformance suite](harnesses-and-results.md#tests). Until then, only tests with a stand-in adapter use the queue.

## Architecture pages that each step updates

The architecture pages and [the conversations screen](../0016-conversations-screen/index.md) already describe the shared streams. For the rest, each step updates the pages that it touches in the same pull request:

| Page | Update |
| --- | --- |
| [Agent execution](../../engineering/architecture/agents/execution.md) | Update the message rules so tasks accept `af agent send`, and note that worker restarts don't interrupt ACP turns |
| [Tasks and conversations](../../engineering/architecture/agents/tasks-and-conversations.md) | Add the task message routes (`POST/GET .../messages` and `GET .../messages/{messageID}`) and update the note that tasks take no messages |
| [Later launches of an agent](../../engineering/architecture/agents/spec/later-launches.md) | Update the message section, which says that a task takes no messages |
| [States of a launch](../../engineering/architecture/agents/spec/states.md) | Add the distinct ACP failure reasons (`AdapterExited`, `ProtocolOversize`, `ProtocolError`, `AgentStalled`, `AgentUnresponsive`, `CancelIgnored`, `TranscriptFull`, `TranscriptStoreFull`, `ProviderLimit`, `ProviderUnavailable`, `RelayLost`), and `TranscriptDiskLow` and `WaitingForTranscriptStore` |
| [Rendering for each harness](../../engineering/architecture/agents/spec/rendering.md) | Update the ACP adapter table with pinned versions and trial results, plus the settled `agy` unattended mode |
| [Runtime view](../../engineering/architecture/06-runtime-view.md) | Clarify that `afakt-worker` restarts leave ACP turns running while `afakt-server` restarts interrupt them |
| [The conversations screen](../0016-conversations-screen/index.md) | Note that tasks now accept messages via `af agent send` while keeping the web screen's composer scoped as designed |
