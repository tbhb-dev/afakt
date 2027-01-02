---
type: RFC Page
title: Ownership and restarts
description: Session owner fencing, database and stream write order, what happens when the server, worker, or guest restarts during a turn, and how a new launch loads an earlier session.
x-afakt-id: 01mb82fgq0fmn917ssdhhdhhaa
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, workloads]
sidebar: {label: Ownership and restarts, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Ownership and restarts

## Session owner and fencing

One `afakt-server` process at a time manages an Agent Client Protocol (ACP) session ([session owner](../../terms/session-owner.md)). Separate leases protect server ownership and interactive client writes:

| Lease | Held by | Fence | Lifetime | Protects |
| --- | --- | --- | --- | --- |
| [Owner lease](../../terms/owner-lease.md) | One `afakt-server` process | `owner_epoch` in `agent_sessions` (monotonic integer) | 30 s, renewed every 10 s | Limits database writes, transcript appends, and adapter input for a session to one server |
| [Writer lease](../../terms/writer-lease.md) | One attached client (`af agent attach`, web UI, or chat bridge) | `writer_epoch` in `agent_sessions` (monotonic integer) | 5 m of writer inactivity, or disconnect / `release` | Limits interactive prompts, cancels, and permission answers to one client |

### Database fencing and takeover

Earlier takeover trials used a local file lock on one host. Nobody has tried database fencing in SQLite and PostgreSQL yet, so Step 4 adds a dedicated multi-owner test.

To claim ownership of a session, a server runs one conditional update:

1. Check that no current owner holds a valid lease (`owner_id IS NULL` or `owner_lease_until < now`).
2. Atomically set `owner_id` to this server's run ID and increment `owner_epoch` while setting `owner_lease_until = now + 30 s`.
3. Every later database write from this owner (including `acp_session_id`, message and turn states, permission answers, and task intake close) checks `WHERE owner_epoch = ?` and stops ownership if zero rows change.
4. Every JetStream append includes `owner_epoch` in the envelope and sets `Nats-Expected-Last-Subject-Sequence` for the session's subject in a [shared stream](storage.md#shared-streams). If another owner appended first, the stale owner's append fails and the owner stops at once.
5. On takeover of an active launch, the new owner ends the old instance (preventing the old owner from writing further bytes to a surviving adapter) before starting a continuation launch when policy calls for one.

`af agent send` doesn't take the writer lease. It verifies the caller's write permission on the task or conversation, then stores the message in `agent_messages` and wakes the session owner.

### What's stored before what

This write order prevents crashes from losing accepted messages or repeating a delivered prompt, and ensures viewers never see unwritten output ([`conversation-stored-before-shown`](../../../../../requirements/server/conversation-stored-before-shown.yaml)):

| Event | Committed first | Side effect second |
| --- | --- | --- |
| Accept `POST /messages` | Store message text in `AFAKT_CONTENT`, then insert `agent_messages` row (`Queued`, `seq`, `sender`, `idempotency_key`) | Return `202` and wake the session owner |
| Open ACP session | Receive `session/new` response, then store `acp_session_id` in `agent_sessions` (`WHERE owner_epoch = ?`) | Apply mode, model, and effort, then send first prompt |
| Start a turn | Store the prompt text in `AFAKT_CONTENT`, update `agent_messages.state = Delivering` (fenced by `owner_epoch`), record that text's reference for the turn, and append a `prompt` event with it to the control stream (only when no earlier `session/prompt` is unanswered) | Write `session/prompt` JSON line to adapter standard input |
| Adapter emits update | Check line, coalesce, and append to the output stream (fenced by the expected sequence of the session's subject) | Transition `Delivering -> Delivered` only on the first `agent_message_chunk` or `tool_call` (when no unsolicited turn was already active, and otherwise on the `session/prompt` response) and send to attached viewers |
| Adapter requests permission | Check and fence request (prompted `Running` turn only), insert row in `agent_session_permission_requests`, and append `permission` to the control stream | Notify writer or apply unattended fallback |
| Turn ends | Append `turn_end` to the control stream, then in one fenced transaction update the message to `Answered` (or `Interrupted`, `Failed`, or `DeliveryUnknown`), record usage, and either select the next `Queued` message or mark task intake `Closed` | Start next turn, or call `endTaskInput` to end the adapter |

## Restarts during a turn

Today's architecture ([A lost session owner](../../engineering/architecture/agents/execution.md#a-lost-session-owner)) marks a running ACP turn as `Interrupted` and ends the instance whenever ownership breaks. Workloads now keep running when `afakt-worker` stops, and a restarted worker takes over running supervisors ([Supervision](../../engineering/architecture/workloads/supervision.md#adoption)). Each restart case gets its own rule.

| Component that restarts | What happens to a running ACP turn | Why | Proven versus unproven |
| --- | --- | --- | --- |
| **`afakt-worker`** | **Continues uninterrupted** | `afakt-workload` and `afakt-workload-proxy` keep running when the worker stops, and the proxy maintains a direct proxy-server connection to `afakt-server`. The worker isn't in the ACP byte path. On restart, it takes over running supervisors with a higher worker `run` | **Proven (without ACP):** supervisors kept running across worker stops on Linux (20 of 20 systemd runs) and macOS (7 of 7 and 80 of 80 runs), plus Windows breakaway tests. **Unproven:** a worker restart during a live ACP turn with any real harness |
| **`afakt-server` (session owner)** | **The turn is `Interrupted`, its message too (`DeliveryUnknown` if still `Delivering`), and the instance ends** | The ACP client runs in `afakt-server`. When the server exits, its in-flight JSON-RPC request table, pending permission correlation, and partial line buffers disappear. Reattaching mid-turn risks deadlocked permissions or mis-correlated frames, and [`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml) forbids sending the turn's message again, apart from a task's `spec.prompt` in a new conversation | **Proven (in trials):** ending the owner with `SIGKILL` mid-turn on Claude Code and Codex in VMs let a replacement owner record `interrupted` and start a fresh adapter with `session/load`. **Unproven:** full `afakt-server` restarts with embedded Temporal and NATS, plus Windows reconnect end-of-file behavior and `agy` takeover |
| **`afakt-guest-agent` (same `boot_id`)** | **Continues if no standard input write failed, and otherwise marks `Interrupted` and ends the instance** | Under s6, containers, shims, and `tasklog` keep running across a guest-agent crash. The proxy reconnects and calls `taskOutput` from the last byte offset. Output replays cleanly. A turn whose owner finished writing `session/prompt` before the drop continues unless an input write failed or the guest fails to return within 30 s (or crashes 3 times in 10 minutes, ending the instance as `Lost`) | **Proven (without ACP):** `containerd` restarts kept containers running on macOS `arm64`, and stand-in crash tests reconnected. **Unproven:** guest-agent crash during a real ACP turn on any hypervisor, and s6 crash recovery on Linux Cloud Hypervisor and Windows Hyper-V |
| **Guest VM / kernel crash or reboot (new `boot_id`)** | **The turn is `Interrupted`, its message too (`DeliveryUnknown` if still `Delivering`), and the instance ends `Lost`** | The adapter process and container memory are gone. Surviving disks stay on the host as the crash left them, and a new launch continues on those disks | **Proven:** new `boot_id` ends the instance as `Lost` in the control API design. **Unproven:** real ACP harness recovery after a hard VM stop during a turn |

**Server restart between turns.** When no turn is running (an idle conversation), a server restart still ends the old adapter cleanly (`Succeeded`) so the next message starts a fresh adapter and calls `session/load`. Keeping idle-adapter reattachment out of the first version avoids reconstructing negotiated `initialize` and config-option state across server processes.

**Windows note.** In earlier takeover trials on Windows, restarting one server gave the guest no end of stream and left its relay reconnecting. Before enabling ACP on Windows workers, verify that `afakt-workload-proxy` detects server teardown via HTTP/2 `PING` deadlines on the proxy-server connection and cleans up or re-registers cleanly.

## Loading a session in a new launch

When a new launch continues an agent (after a crash, `SessionOwnerLost`, `AgentStalled`, `CancelIgnored`, a provider's limit or outage, an idle suspension expiry, or a conversation profile change that keeps the same harness), afakt restores conversation state according to [`spec.continuationPolicy`](../../engineering/architecture/agents/tasks-and-conversations.md#continuation-policy):

1. **Always use `session/load`, never `session/resume`.** `session/load` is standard ACP, and all three harnesses accepted it in virtual machine trials.
2. **Same harness and `Session` policy.** Mount the workload's existing home and workspace disks, start a fresh adapter, send `initialize`, then call `session/load` with the stored `acp_session_id` and `cwd: "/workspace"`.
3. **Suppress replayed updates.** During `session/load`, adapters replay prior `session/update` notifications. The session owner checks them against hostile-input caps (so a corrupted history file can't crash the server) and drops them without appending to the output stream, because the server's transcript already holds them. Once `session/load` returns, the owner appends one `loaded` event to the control stream.
4. **Reapply mode, model, and effort.** Call `session/set_mode` and `session/set_config_option` after `session/load` and read the values back, because adapters don't persist unattended mode across processes and a conversation's profile may have changed model or effort.
5. **Fallback when `session/load` fails.** A hard VM crash can leave a harness session file that wasn't synced unreadable, or a provider can refuse loading a session under another account ([Between two accounts](../../engineering/architecture/agents/tasks-and-conversations.md#between-two-accounts)). If `session/load` returns an error, the owner falls back to `session/new` and writes a plain-text transcript file of prior turns into `/mnt/workload/input` (or an agreed read-only path) for the continuation prompt. For a task, that prompt also repeats `spec.prompt` beside the interruption notice. A transcript has [no size cap](storage.md#no-size-cap). The file grows with the session, and nobody has tried a large one. **Proposed: afakt keeps the file as long as the instance that reads it.** It goes with that instance's input disk, because [each instance gets its input anew](../../engineering/architecture/workloads/input-output.md#input), and the server doesn't keep a copy of its own past that. For a later launch that needs the file, the owner writes a new one from the transcript.
6. **Different harness, `Memory`, or `None`.** No harness can load another harness's conversation. On a harness change (conversations only, because a task's profile never changes), afakt keeps earlier harness files in the home folder and calls `session/new` with a transcript file of the turns the new harness hasn't seen. With `Memory`, afakt skips `session/load` and calls `session/new` while keeping harness notes. With `None`, afakt removes harness conversation and note files from the home folder before calling `session/new`.

**Continuation prompt for tasks.** After an interruption (`SessionOwnerLost`, `AgentStalled`, `CancelIgnored`, a crash, or a provider's limit or outage), a task that goes on starts its continuation launch with one system-generated continuation prompt telling the agent that the prior turn stopped and instructing it to inspect the workspace before acting. A task goes on while `interruptionLimit` allows, and after a provider's limit or outage also without a retry left. With `Memory` or `None`, the server sends `spec.prompt` again, because the new conversation doesn't hold the task. The task [starts over with its own prompt](../../engineering/architecture/agents/tasks-and-conversations.md#continuation-policy), among the files that it had already changed. afakt never resends a queued message after an interruption of its turn. Any messages queued before the interruption remain in `Queued` and run in arrival order after that continuation turn completes.

**The task's prompt.** [`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml) says never to send an interrupted turn's message again, with one exception. The server may send a task's own `spec.prompt` again where the new conversation doesn't hold the task. The message of a task's first turn is `spec.prompt`. When a server takes over the session during that turn, [the design for tasks](../../engineering/architecture/agents/tasks-and-conversations.md#continuation-policy) sends it again with `Memory` or `None`, and after a failed `session/load`. Wherever this RFC says that afakt never resends an interrupted prompt, this exception applies.

**What trials proved about `session/load`:**

- Fresh adapter process in the **same VM**: all three harnesses accepted `session/load` and recalled earlier turns once each. At a crash boundary with Claude Code and Codex, `session/load` acceptance passed, without testing semantic recall there.
- Fresh VM with **restored home and workspace disks**: recall passed for Claude Code only. Codex and `agy` still need fresh-VM restore recall tests in the conformance suite.
- **Prompt after `session/load`**: seen for Claude Code and Codex after owner replacement. Nobody has tried it after `session/load` in the three-harness run, or for `agy`. The `send` trial didn't test server restarts or `session/load`.
