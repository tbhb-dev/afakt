---
type: RFC Page
title: Turns, permissions, and send
description: Turn and message state machines, `af agent send` with its route and exit codes, recovering accepted messages, interrupts in arrival order, turn deadlines, and unattended permission handling.
x-afakt-id: 01mb82fgpxfa0vea6srxcg7cqh
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, cli]
sidebar: {label: "Turns, permissions, and send", order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Turns, permissions, and send

A running agent task takes further messages with `af agent send`. This page defines the turn lifecycle, the message state machine, `af agent send` and its HTTP routes, interrupts, deadlines, and permission requests. It covers tasks first and notes where conversations differ.

## Turn lifecycle

One Agent Client Protocol (ACP) launch runs one prompted turn at a time. Turn 1 of a task uses `spec.prompt`, while each later turn pulls the next stored message from the queue in arrival order.

**Protocol rules for the session owner,** established by the `send` trial across Claude Code, Codex, and `agy`:

1. **Never send `session/prompt` while another `session/prompt` is unanswered.** Concurrent prompts caused Claude Code and `agy` to mix the second prompt into the running turn or end the first turn ahead of time.
2. **Never send `session/prompt` between `session/cancel` and the cancelled prompt's response.** `agy` dropped prompts sent in that gap 10 of 10 times. Always wait for the open `session/prompt` response (or for `CancelIgnored` teardown and a fresh launch) before writing the next prompt.
3. **Never rely on one `session/cancel` sent right behind `session/prompt`.** In a workload, `agy` lost 5 of 20 and 4 of 20 cancels sent 0 ms behind `session/prompt`. The turn then ran to its end. With a second `session/cancel` sent after 0.5 s, 0 of 40 got lost. A `session/cancel` arriving with no active turn is harmless across all three harnesses.

| Turn state | Meaning | Leaves to |
| --- | --- | --- |
| `Delivering` | The server committed the turn start and is writing `session/prompt` to the adapter | `Running` (first `agent_message_chunk` or `tool_call`, unless overlapping an unsolicited turn), `Cancelling` (`--interrupt`, stop, or time limit before receipt), `Cancelled`, `Completed`, or `Failed` (direct `session/prompt` response), `Failed` (afakt ends the adapter for a fatal error), `Interrupted` (owner, tunnel, adapter, or VM lost) |
| `Running` | The adapter accepted the prompt and works on the turn | `Cancelling`, `Cancelled` (the adapter answered `cancelled` without a `session/cancel`), `Completed`, `Interrupted`, `Failed` |
| `Cancelling` | The server sent `session/cancel` (repeating once after 0.5 s if still open) and waits up to 45 s for the adapter to finish the turn | `Cancelled`, `Completed` (the adapter finished the turn before the cancel took effect), `Failed` (`refusal`, error answer, or fatal error), `Interrupted` (`CancelIgnored` after 45 s, or owner, tunnel, adapter, or VM lost) |
| `Completed` | The adapter answered `session/prompt` with `end_turn`, `max_tokens`, or `max_turn_requests` | Terminal |
| `Cancelled` | The adapter answered `session/prompt` with `cancelled` | Terminal |
| `Interrupted` | afakt lost the owner, tunnel, guest, or adapter mid-turn, ended an adapter that ignored a cancel, or the model provider [stopped the turn](security-and-limits.md#distinct-failure-reasons). The agent may have acted, so afakt doesn't resend the prompt. [A task's `spec.prompt`](ownership-and-restarts.md#loading-a-session-in-a-new-launch) in a new conversation is the exception | Terminal |
| `Failed` | The adapter answered `session/prompt` with `refusal` or an error, or a protocol violation, a stall timeout, `TranscriptFull`, or `TranscriptStoreFull` ended the turn | Terminal |

**When has the adapter taken a message?** ACP answers `session/prompt` only when the turn finishes, with no earlier acknowledgement, and `session/update` notifications have no prompt ID. The `send` trial showed that a first `session/update` doesn't prove receipt. Codex sends `session_info_update` and (on turn 1) `available_commands_update` before issuing the model request, and Claude Code's `session_info_update` can trail the previous turn.

**Delivery rule.** Only a `session/update` with `agent_message_chunk` or `tool_call`, or the `session/prompt` response itself, moves the turn to `Running` and the message to `Delivered`. Metadata updates (`session_info_update`, `available_commands_update`, mode, or config updates) leave the turn in `Delivering`. If an unsolicited Claude Code turn was already running when `session/prompt` went out (see [Background commands and unsolicited turns](#background-commands-and-unsolicited-turns)), the owner keeps the message in `Delivering` until `session/prompt` settles so a trailing chunk from the unsolicited turn doesn't confirm receipt falsely.

**Effect on `DeliveryUnknown`.** Ignoring metadata updates widens the `Delivering` window to cover the whole wait before the first text chunk or tool call (including provider latency and pre-output thinking). If the server crashes or loses ownership during that window, the message ends in `DeliveryUnknown` rather than falsely recording `Delivered` and `Interrupted` from a pre-request or trailing `session_info_update`. Because the harness may still have received the prompt and started a model call during that wait, `DeliveryUnknown` still never auto-resends ([`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml)), and callers recover the text through `GET .../messages/{messageID}`.

## Message states

Tasks and conversations share one `agent_messages` store and one set of message states:

| State | Meaning |
| --- | --- |
| `Queued` | Stored and waiting for its turn in arrival order |
| `Delivering` | The server recorded delivery before writing `session/prompt`, so a restart can't send it twice |
| `Delivered` | The adapter took the message and its turn is running |
| `Answered` | Its turn finished with `Completed` |
| `Interrupted` | Its turn ended `Cancelled` or `Interrupted` after delivery: by `--interrupt`, `stop`, a time limit, an ignored cancel, a crash, a lost owner or tunnel, a provider's limit or outage, or a `cancelled` answer that nobody asked for. afakt never resends it |
| `Failed` | Its turn ended `Failed` after delivery, for one of the causes in [the turn table](#turn-lifecycle). afakt never resends it |
| `DeliveryUnknown` | Its turn ended `Interrupted` or `Failed` while the message was still `Delivering`, before any frame confirmed receipt. afakt never resends it |
| `Refused` | The run closed or failed before afakt began delivering the message |

### Recovering a lost message

An earlier draft omitted message text from every read route. If the server crashed between recording `Delivering` and writing `session/prompt`, the message ended in `DeliveryUnknown` and callers had no way to read its text back.

**Stored message text is readable on demand,** and afakt never resends an interrupted or unconfirmed message ([`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml)):

1. On `POST /messages`, the server stores the message text in `AFAKT_CONTENT` and records its reference on the `agent_messages` row before answering `202`. Stored text remains until someone [deletes the task or conversation](storage.md#what-deletes-a-transcript).
2. Reading `GET /api/v1/agent-tasks/{id}/messages` (used by `view`) returns metadata only (`messageID`, `seq`, `state`, `sender`, `createdAt`, `interrupt`), keeping lists compact.
3. Calling `GET /api/v1/agent-tasks/{id}/messages/{messageID}` returns one message **with its `text`** (up to the prompt size limit) to any caller with read access to the task. Conversations expose `GET /api/v1/agent-conversations/{id}/messages/{messageID}` in the same way.
4. Running `af agent view ID --message MESSAGE_ID` prints that message's metadata and text (or JSON with `--json`). When a caller sees `DeliveryUnknown`, `Interrupted`, or `Failed` in `view` or `wait`, they can inspect the workspace and read back the exact text to decide whether to send it again.

## `af agent send`

```console
$ af agent send agent_01mb7f0000e008000000000000 -p "Run the unit tests before you edit more."
agent_message_01mb7f0000e008000000000002
next: af agent wait agent_01mb7f0000e008000000000000
```

```sh
af agent send ID (-p TEXT | -f FILE) [--interrupt]
```

- **`ID`** names an agent, a task, a conversation, or one of its launches. The server resolves it to the run.
- **Text.** `-p TEXT` or `-f FILE`, matching `run`, because [a shared flag keeps one meaning across commands](../../../../../rules/design/ux-cli-human.yaml). `-f -` reads standard input. A call takes one of the two and not both. The text arrives unchanged and follows the [prompt limits](../../engineering/architecture/agents/spec/fields.md#fields-of-the-agent-spec): non-empty valid UTF-8, no NUL byte, up to 256 KiB (184 KiB for `agy`).
- **`--interrupt`** cancels the running turn (including a harness-started turn) before waiting messages run. See [Interrupts](#interrupts).

The `--help` entry for `--interrupt` states plainly what keeps running:

```text
--interrupt  Cancel the running turn before waiting messages run. Does not undo file edits or stop background or setsid processes; only stopping the workload ends those.
```

`send` returns as soon as the server stores the message. It doesn't wait for delivery or completion and takes no `--wait` flag: `wait` reports the end. Standard output prints only the message ID, and standard error prints the `next:` hint. With `--json`, standard output receives one JSON object:

```json
{"schema_version":"v1","message":{"messageID":"agent_message_01mb7f0000e008000000000002","agentID":"agent_01mb7f0000e008000000000000","seq":2,"state":"Queued","interrupt":false},"hint":"af agent wait agent_01mb7f0000e008000000000000"}
```

### HTTP routes and responses

| Route | Purpose |
| --- | --- |
| `POST /api/v1/agent-tasks/{id}/messages` | Store a message for a task, and request cancel when `interrupt: true` |
| `GET /api/v1/agent-tasks/{id}/messages` | List messages of a task in `seq` order, without `text` |
| `GET /api/v1/agent-tasks/{id}/messages/{messageID}` | Read one message with its `text` |

`POST /api/v1/agent-tasks/{id}/messages` accepts `{"text": "…", "interrupt": false}` with an `Idempotency-Key` header:

| Status | Code / body | When |
| --- | --- | --- |
| `202` | Stored message object | The server stored the message, or already stored it under the same `Idempotency-Key` |
| `400` | `InvalidRequest` | Empty text, invalid UTF-8, NUL byte, unknown field, or text over the harness prompt limit |
| `401` | `Unauthenticated` | Missing or invalid credentials |
| `403` | `NotAllowed` | The caller doesn't have write permission on the task |
| `404` | `LaunchNotFound` | No task, agent, or launch matches `{id}` |
| `507` | `TranscriptStoreFull` or `ContentStoreFull` | The [room for transcripts](storage.md#a-full-store) or [for texts](storage.md#how-much-room) is full |
| `409` | `RunClosed`, `RunHeadless`, `MessagesUnsupported`, or `TooManyMessages` | Refused by run state or queue cap, as below |
| `422` | `IdempotencyConflict` | The `Idempotency-Key` belongs to a request with different text or `interrupt` value ([`repeated-request`](../../../../../requirements/server/repeated-request.yaml)) |

### Run state matrix

| Run state | `POST /messages` result |
| --- | --- |
| Queued, or adapter starting | Stores the message (`Queued`). The task's `spec.prompt` still runs as turn 1 |
| Waiting for the transcript store | Stores the message (`Queued`). It runs once [the disk has room](storage.md#a-disk-with-little-free-room) |
| A turn is running | Stores the message (`Queued`). It runs after any earlier waiting message, never merged into the current turn |
| Between two launches (after a crash, `AgentStalled`, `CancelIgnored`, `SessionOwnerLost`, or a provider's limit or outage) | Stores the message (`Queued`). The new launch runs it in order after its continuation prompt |
| Intake closed, ending, ended, or stopped | Refuses with `409 RunClosed` and hint `af agent result ID` |
| Mode `Headless` (even while queued) | Refuses with `409 RunHeadless` |
| Harness hasn't passed ACP conformance trials | Refuses with `409 MessagesUnsupported` |

At most **16 messages** may sit in `Queued` for one run. A seventeenth gets `409 TooManyMessages`, and the server stores nothing on any refusal.

### Interrupts

**Departure from earlier session drafts.** Both an earlier session draft and an earlier `send` draft let `--interrupt` jump ahead of every queued message. That contradicts the approved requirement [`messages-in-order`](../../../../../requirements/server/messages-in-order.yaml), which requires delivering messages to the agent in arrival order.

**The rule:**

- `send --interrupt` stores the message at the **end of the queue** with the next `seq` number and records a cancel request against the running turn.
- If a prompted turn is `Delivering` or `Running` (and not already `Cancelling`), the session owner enters `Cancelling` and sends ACP `session/cancel` at once. If `session/prompt` remains unanswered after **0.5 s**, it sends one second `session/cancel`.
- Once that turn settles (as `Cancelled`, as `Completed`, or after the 45-second `CancelIgnored` stop and continuation launch), the session owner delivers waiting messages in strict `seq` order. It never writes the next `session/prompt` before the cancelled prompt's response arrives.
- If an **unsolicited turn** (started by Claude Code when a background command finishes) runs while no prompted turn is open, the session owner sends `session/cancel` and repeats it once after 0.5 s if updates continue. Once updates stop for 1 s (bounded by the 45-second `CancelIgnored` deadline), it records `turn_end` (`cancelled`) and delivers waiting messages in strict `seq` order.
- When no earlier message waits (the common case), the interrupting message runs next. When earlier messages do wait, they run first so a correction never arrives ahead of the instruction it changes.
- A second `--interrupt` arriving while a turn is already `Cancelling` stores its message at the next `seq` without starting another cancel cycle. Once the next turn starts, a later `--interrupt` can cancel that turn.
- When no turn (prompted or unsolicited) is open (for example while queued, between launches, or quiet idle), the server stores the message without sending a cancel. If an unsolicited turn finishes as `session/cancel` goes out, the extra cancel is harmless on all three harnesses. A quiet self-started turn can [look closed](#background-commands-and-unsolicited-turns) while it still runs.

**Side effects and processes after a cancel:**

- **File edits and side effects stay.** Cancelling a turn never reverts files or external actions the agent already changed.
- **A cancel ends the agent's turn and nothing more.** It doesn't promise that every process the turn started has exited. In the `send` trial, `setsid` children (in Codex, `agy`, and Claude Code inside a workload) and earlier background commands kept running after `session/cancel`. Because everything in the virtual machine already counts as hostile, afakt doesn't add process control inside it. Such a process can go on holding ports or writing in `/workspace` (and `/mnt/workload/output`) during the next turn, so the next prompt can meet files that change under it. It ends on its own, when the container's cgroup closes, or with the virtual machine at the latest. Whoever wants everything ended stops the workload.
- **Rule for the build: a finished cancel never means the workspace is at rest.** Nothing on `afakt-server` or `afakt-workload` may take a settled `session/cancel` as a sign that the workspace stopped changing. The supervisor takes the patch of a run only at the run's end, once the main container exits ([The patch in the first part](../../engineering/architecture/workspaces/contents.md#the-patch-in-the-first-part), RFC-0026).
- **Cut-off answer text differs by harness.** After a cancel cuts off an answer, Claude Code keeps the cut-off text in its conversation context, while Codex and `agy` forget it. Follow-up prompts shouldn't assume Codex or `agy` remembers what it streamed before the cancel.

### Concurrent senders and authority

Each message gets its own turn, and afakt keeps separate messages apart. The server sets `sender` from the authenticated caller rather than from message text ([`message-sender-recorded`](../../../../../requirements/server/message-sender-recorded.yaml)). An agent's message can't count as a person's approval, widen the task's rights or time limit, or request `root` on a task.

### Repeated requests and exit statuses

`af agent send` generates one `Idempotency-Key` per invocation. After a broken HTTP response or network timeout, the command-line tool retries with the same key and receives the same `202` message object even if the run closed in the meantime. A retry never triggers a second `session/cancel`. If the command-line tool still can't confirm the result after its retry budget, it prints `send-unconfirmed` with hint `af agent view ID` and exits `1`. Running `af agent send` a second time creates a second message with a new key.

| Exit status | Meaning |
| --- | --- |
| `0` | Server stored the message |
| `1` | Refusal (`400`/`403`/`409`/`422`/`507`), `launch-not-found`, `server-unreachable`, or `send-unconfirmed` |
| `2` | Local interrupt (`SIGINT`/`SIGTERM`), which may leave the message stored |
| `4` | Missing or invalid credentials (`401`) |

## Turn deadlines and ignored cancels

These independent timers bound every ACP run. While a run [waits for the transcript store](storage.md#a-disk-with-little-free-room), only the task's and the conversation's time limits run:

| Timer | Scope | Default | On expiry |
| --- | --- | --- | --- |
| Task `spec.timeLimit` | Whole task running time | 30 m (1 m to 6 h) | Send `session/cancel`, close intake, mark `Queued` messages `Refused`, end adapter, end task `TimedOut` (`TimeLimit`) |
| Conversation `spec.turnTimeLimit` | One conversation turn | 30 m (1 m to 2 h) | Send `session/cancel`. The turn ends `Cancelled` and its message `Interrupted`. The conversation goes on with its `Queued` messages |
| Silent-turn deadline | Time with zero valid ACP frames from the adapter during a running turn | 20 m | End adapter (`Failed`, reason `AgentStalled`) and mark turn `Failed`. A task continues if `interruptionLimit` allows |
| Ignored-cancel deadline | Time after first `session/cancel` without a `session/prompt` response | 45 s | End adapter (`Failed`, reason `CancelIgnored`), mark turn `Interrupted` |

**The largest time limits.** RFC-0026 raises a task's largest `timeLimit` from 2 hours to 6, and doesn't change the default of 30 minutes. It doesn't cover conversations, so `turnTimeLimit` stays at most 2 hours. On `main`, a run takes at most 2 hours, and the [agent spec](../../engineering/architecture/agents/spec/fields.md) still says 2 hours for a task.

A conversation has no `interruptionLimit`. After `AgentStalled` or `CancelIgnored`, including a cancel from `turnTimeLimit`, it keeps its `Queued` messages and starts a new launch for the next one, as [after a crash](../../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash).

**Why 20 minutes for silent turns?** Codex and `agy` allow up to 960 seconds (16 minutes) for one Model Context Protocol (MCP) tool call ([Tools from the gateway](../../engineering/architecture/agents/spec/rendering.md#tools-from-the-gateway)), and a long build or test command may run without printing output for more than 10 minutes. Setting the silent-turn deadline to 20 minutes avoids ending honest tool calls while catching wedged adapters well before the 6 hours that a task may take at most. A silent background command in `agy` also trips this limit because `agy` keeps its turn open until the background command ends.

**Why 45 seconds for ignored cancels?** Normal cancels settled in at most 0.068 s in the `send` trial. With the harness frozen (tried once outside a workload), `claude-agent-acp` hit its own internal 30-second forced-cancel timer (`dist/v1/acp-agent.js:121`) and returned `cancelled` at 30.004 s, whereas Codex and `agy` gave no answer within 60 s. Setting afakt's deadline to 45 s leaves 15 s of headroom past `claude-agent-acp`'s forced cancel so afakt doesn't race it into `CancelIgnored`, while still bounding wedged Codex and `agy` adapters. When that 45-second timer expires after the 0.5-second repeat, the session owner skips graceful waiting and ends the adapter, finishing the launch `Failed` with reason `CancelIgnored`. The turn is `Interrupted`. For a task, `CancelIgnored` counts against `interruptionLimit` (default `1`). With a retry left, the task starts a new launch under its `continuationPolicy` and keeps all `Queued` messages behind the continuation prompt. Without one, the task ends `Failed` (`Interrupted`) and marks every `Queued` message `Refused`.

## Background commands and unsolicited turns

The `send` trial exposed three distinct harness behaviors when an agent leaves a command running in the background. Because ACP `session/update` notifications have no prompt ID, afakt can only tell them apart by time:

| Harness | What happens when a background command runs or finishes | How afakt handles it |
| --- | --- | --- |
| **Claude Code** | The prompted turn ends while the background command runs. When the background command later finishes, Claude Code starts a turn of its own with no `session/prompt`. A prompt sent meanwhile waits, and its turn output includes the tail of Claude's own turn. A `session/cancel` stops the self-started turn | Open an unsolicited turn record (`origin: "harness"`, `message_id: null`) and let `--interrupt` cancel it. Refuse permission requests inside it, and flag any non-interrupt prompt that overlaps it |
| **Codex** | The prompted turn ends while the background command runs. When it finishes between turns, Codex sends a `tool_call_update` without opening a turn or taking a prompt | Check and append the `tool_call_update` to the output stream as an idle update, leaving earlier message results intact |
| **`agy`** | The prompted turn remains open until the background command ends | Treat the turn as `Running` until `session/prompt` returns. Queued messages wait behind it, and a long or silent background command hits the 20-minute `AgentStalled` or `spec.timeLimit` deadline unless the caller runs `--interrupt` or `stop` |

**Rules for a Claude Code unsolicited turn:**

1. **Recording.** When no prompted turn is open and an `agent_message_chunk` or `tool_call` update arrives, the session owner appends `unsolicited_turn` to the control stream (`origin: "harness"`, `message_id: null`) and tags later updates with its `turn_seq`. The hostile-input caps, such as the 768 KiB line cap and the 256 events/s rate cap, apply to it. When updates stop for a 2-second quiet settle window, or when cancelled, superseded by a prompted turn, or ended by shutdown, the owner appends `turn_end` (`origin: "harness"`).
2. **Interrupting it.** `af agent send --interrupt` sends `session/cancel` and repeats it once after 0.5 s if updates continue. Once updates stop for 1 s (up to 45 s `CancelIgnored`), the owner closes the unsolicited turn as `Cancelled` and delivers queued messages cleanly.
3. **Permission requests inside it.** Refuse every `session/request_permission` outside a prompted `Running` turn with `cancelled` and record `permission_refused` (`no_prompted_turn`). Unattended tasks run Claude Code in `bypassPermissions` anyway, and refusing unprompted permission requests keeps the permission fence strict against rogue or unexpected background actions.
4. **A message sent meanwhile (without `--interrupt`).** Sending `session/prompt` without `--interrupt` lets Claude Code finish its background follow-up and then answer the new prompt rather than cancelling background work the caller didn't interrupt. Because updates have no prompt ID, updates before `session/prompt` belong to the unsolicited turn record. Updates after `session/prompt` belong to the prompted turn, with `overlapWithUnsolicitedTurn: true` on both the turn and its result. The server keeps the message in `Delivering` until `session/prompt` settles so trailing unsolicited chunks don't falsely confirm receipt, and callers know the turn's output may begin with the tail of Claude's own turn. Callers who want a clean separation pass `--interrupt`.

**Limits of these rules.**

- **The owner refuses permission requests of an overlapping prompt.** Its turn is `Delivering` until `session/prompt` settles. In that time, the owner refuses every permission request, also those for the new prompt's own work. Unattended launches run Claude Code in `bypassPermissions`, so this mainly affects a conversation with a writer.
- **A quiet self-started turn looks closed.** A tool call or a provider wait without updates for more than 2 seconds closes the record while Claude Code still works. A `send --interrupt` in that gap doesn't send a cancel, and its message waits behind the self-started work as an overlapping prompt. A second `--interrupt`, once that message's turn is `Delivering`, sends the cancel.

## The end of a task

Unlike a conversation, a task never idles between turns. When a turn ends with `Completed` or `Cancelled`, one database transaction selects the next step:

1. Query the lowest `seq` message in state `Queued` for this task.
2. If a message exists, leave intake open and start its turn.
3. If none exists, mark the task's message intake `Closed`.

Any concurrent `POST /messages` runs against the same row lock. Either it commits before `Closed` (so the task takes that message for the next turn) or after `Closed` (so `send` receives `409 RunClosed`). This race never drops an accepted message.

After closing intake, the owner ends the adapter cleanly (`endTaskInput`) and the dispatcher collects `/mnt/workload/output` and the workspace patch or archive. Because collection follows intake close, `view` can show `Running` or `Stopping` for a task whose `send` already returns `RunClosed`.

**Background commands at the end of a task.** A task doesn't wait for background commands after its last prompted turn ends and intake closes. Calling `endTaskInput` ends the adapter (container PID 1), and container teardown (sending `SIGTERM` and then `SIGKILL` on the container cgroup after the 10-second shutdown deadlines if a background child keeps the adapter open) kills every background and `setsid` process before workspace patch and output collection. Agents running in ACP tasks must wait for any background command whose result they need before ending their turn. On `agy`, where a background command keeps the turn open, the task can't close intake until the background command exits. An idle background server or watcher trips the 20-minute `AgentStalled` deadline or `spec.timeLimit` unless the agent stops it or a caller interrupts or stops the task.

A `stop`, `spec.timeLimit`, or any non-recoverable turn failure (such as `ProtocolOversize`, `ProtocolError`, `AgentUnresponsive`, `TranscriptFull`, `TranscriptStoreFull`, `HarnessRefusedSetting`, or a `refusal` answer, which ends the task `Failed` with `HarnessFailed`) closes intake and marks all `Queued` messages `Refused` as it ends the task. A crash (also `AdapterExited` or `RelayLost`), `SessionOwnerLost`, `AgentStalled`, or `CancelIgnored` keeps `Queued` messages for the continuation launch while retries remain under `interruptionLimit`. When none remain, the task ends `Failed` (`Interrupted`) and marks them `Refused`. A [provider's limit or outage](security-and-limits.md#distinct-failure-reasons) keeps them too, and doesn't count against the limit.

## Permission requests

When an adapter sends `session/request_permission`, the session owner handles it in four strict steps:

1. **Fence and check.** Verify a **prompted** turn is `Running` (refusing requests between turns or during an unsolicited harness-started turn), `sessionId` matches the bound `acp_session_id`, `toolCallId` belongs to an open `tool_call` announced in this turn, `requestId` isn't already pending, pending count is below 16, and `options` has 1 to 8 valid entries ([Hostile input and limits](security-and-limits.md#permission-request-fencing)). Any failure records `permission_refused` and answers `cancelled`.
2. **Apply launch policy.** Unattended tasks set the harness's unattended mode at startup so normal workspace tools don't prompt. If a request arrives anyway and no writer holds the lease, apply the launch's unattended rule.
3. **Route to the writer.** If a client holds the [writer lease](../../terms/writer-lease.md) (conversations with an attached writer), append a `permission` control event and wait for an `answer` with the current `writer_epoch`, matching `requestId`, and valid `optionId`. On writer takeover, re-emit all pending requests under the new `writer_epoch`.
4. **Fallback when nobody answers.** Without a writer lease holder, the session owner sends the launch default at once. When a writer disconnects, releases the lease, or lets the 5-minute lease expire without answering, the session owner sends the launch default for all pending requests so a turn never hangs.

**Cancelling also closes each open request.** Whenever the session owner sends `session/cancel`, it answers each open permission request of that turn with `cancelled`, as ACP asks, although all three harnesses coped without in the `send` trial.

**Unattended defaults per harness.** In the `send` trial, cancelling a turn with an open permission request ended the turn without running the tool across all three harnesses (20 of 20 each):

| Harness | Startup mode | Default when no writer answers | Status |
| --- | --- | --- | --- |
| Claude Code | `bypassPermissions` | `cancelled` | Unattended mode suppressed prompts in trials. No trial has answered a mid-turn permission request with `cancelled` on real Claude Code |
| Codex | Full-access mode | `cancelled` | Full-access mode suppressed prompts in trials. Answering a mid-turn permission request with `cancelled` on real Codex remains untried |
| `agy` | Untried: `default`, `accept-edits`, `auto`, or `plan`. Step 10 tests `auto` | `cancelled`, or the rule below if `agy` still asks | Asked twice per task in earlier VMs, and rejecting a write ended the run on an older version |

**Rule for `agy`.** Test `agy acp` with `session/set_mode` set to `auto` in the Step 10 conformance suite. If `auto` suppresses permission requests in workloads, `agy` uses `cancelled` as its fallback like Claude Code and Codex. Should `agy` still emit `session/request_permission` during unattended tasks, add an explicit launch rule for `agy` that picks an `allow_once` option (and **never** an `allow_always` option) when no writer holds the lease, because the microVM, Landlock, and host egress policies enforce the actual security boundary and `agy` already refuses `allowedCommands`. Never answer any harness with `allow_always` where a single-use option was meant.

## Differences between tasks and conversations

[Agent execution](../../engineering/architecture/agents/execution.md#more-work-for-an-agent) planned messages for conversations only. Tasks share the same `agent_messages` table, states, and session owner, with five intentional differences:

| Aspect | Conversation | Task |
| --- | --- | --- |
| Message when no launch is open | Starts a new launch | Waits during an automatic continuation, otherwise `409 RunClosed` |
| Mode `Headless` | Queues message for the next headless launch | Refuses with `409 RunHeadless` |
| Between turns with an empty queue | Waits idle, then suspends after `idleTimeout` | Closes intake atomically and ends the task |
| `root` on a message | Allowed (starts a new instance if it differs) | Refused (`400`) |
| Output collection | Collects `/mnt/workload/output` after each `Completed` turn (skipped on `Cancelled` turns) and attaches it to the `Answered` message ([Results](harnesses-and-results.md#results-of-a-task-and-a-conversation)) | Collects `/mnt/workload/output` and workspace patch/archive once after the last turn |
