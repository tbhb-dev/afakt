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

One Agent Client Protocol (ACP) launch runs one turn at a time. Turn 1 of a task uses `spec.prompt`, while each later turn pulls the next stored message from the queue in arrival order.

| Turn state | Meaning | Leaves to |
| --- | --- | --- |
| `Delivering` | The server committed the turn start and is writing `session/prompt` to the adapter | `Running` (first valid `session/update`, `session/request_permission`, or response), `DeliveryUnknown` (owner or tunnel lost before receipt) |
| `Running` | The adapter accepted the prompt and works on the turn | `Cancelling`, `Completed`, `Interrupted`, `Failed` |
| `Cancelling` | The server sent `session/cancel` and waits up to 30 s for the adapter to finish the turn | `Cancelled`, `Failed` (`CancelIgnored` after 30 s), `Interrupted` (owner or VM lost) |
| `Completed` | The adapter answered `session/prompt` with `end_turn`, `max_tokens`, or `max_turn_requests` | Terminal |
| `Cancelled` | The adapter answered `session/prompt` with `cancelled` | Terminal |
| `Interrupted` | The owner, guest, or adapter died mid-turn. The agent may have acted, so afakt never resends the prompt | Terminal |
| `Failed` | A protocol violation, stall timeout, ignored cancel, output budget limit, or adapter error ended the turn | Terminal |

**When has the adapter taken a message?** ACP answers `session/prompt` only when the turn finishes, with no earlier acknowledgement. **Proposed:** the first valid `session/update`, `session/request_permission`, or `session/prompt` response with this session's `acp_session_id` transitions the turn from `Delivering` to `Running` and the message from `Delivering` to `Delivered`. The running `send` trial checks which `session/update` each adapter emits first.

## Message states

Tasks and conversations share one `agent_messages` store and one set of message states:

| State | Meaning |
| --- | --- |
| `Queued` | Stored and waiting for its turn in arrival order |
| `Delivering` | The server recorded delivery before writing `session/prompt`, so a restart can't send it twice |
| `Delivered` | The adapter took the message and its turn is running |
| `Answered` | Its turn finished with `Completed` |
| `Interrupted` | Its turn ended by `--interrupt`, `stop`, crash, or owner loss after delivery. afakt never resends it |
| `DeliveryUnknown` | The server lost the session while the message was `Delivering`, before any frame confirmed receipt. afakt never resends it |
| `Refused` | The run closed or failed before afakt began delivering the message |

### Recovering a lost message

An earlier draft omitted message text from every read route. If the server crashed between recording `Delivering` and writing `session/prompt`, the message ended in `DeliveryUnknown` and callers had no way to read its text back.

**Proposed solution.** Keep the approved rule that afakt never resends an interrupted or unconfirmed turn ([`interrupted-turn`](../../../../../requirements/server/interrupted-turn.yaml)), and make stored message text readable on demand:

1. On `POST /messages`, the server stores the message text in `AFAKT_CONTENT` and records its reference on the `agent_messages` row before answering `202`. Stored text remains until someone deletes the task or conversation.
2. Reading `GET /api/v1/agent-tasks/{id}/messages` (used by `view`) returns metadata only (`messageID`, `seq`, `state`, `sender`, `createdAt`, `interrupt`), keeping lists compact.
3. Calling `GET /api/v1/agent-tasks/{id}/messages/{messageID}` returns one message **with its `text`** (up to the prompt size limit) to any caller with read access to the task. Conversations expose `GET /api/v1/agent-conversations/{id}/messages/{messageID}` in the same way.
4. Running `af agent view ID --message MESSAGE_ID` prints that message's metadata and text (or JSON with `--json`). When a caller sees `DeliveryUnknown` or `Interrupted` in `view` or `wait`, they can inspect the workspace and read back the exact text to decide whether to send it again.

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
- **`--interrupt`** cancels the running turn before waiting messages run. See [Interrupts](#interrupts).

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
| `400` | `invalid-request` | Empty text, invalid UTF-8, NUL byte, unknown field, or text over the harness prompt limit |
| `401` | `unauthenticated` | Missing or invalid credentials |
| `404` | `launch-not-found` | No task, agent, or launch matches `{id}` |
| `409` | `run-closed`, `run-headless`, `messages-unsupported`, or `too-many-messages` | Refused by run state or queue cap, as below |
| `422` | `idempotency-conflict` | The `Idempotency-Key` belongs to a request with different text or `interrupt` value ([`repeated-request`](../../../../../requirements/server/repeated-request.yaml)) |

### Run state matrix

| Run state | `POST /messages` result |
| --- | --- |
| Queued, or adapter starting | Stores the message (`Queued`). The task's `spec.prompt` still runs as turn 1 |
| A turn is running | Stores the message (`Queued`). It runs after any earlier waiting message, never merged into the current turn |
| Between two launches (after a crash, `CancelIgnored`, `SessionOwnerLost`, or provider limit) | Stores the message (`Queued`). The new launch runs it in order after its continuation prompt |
| Intake closed, ending, ended, or stopped | Refuses with `409 run-closed` and hint `af agent result ID` |
| Mode `Headless` (even while queued) | Refuses with `409 run-headless` |
| Harness hasn't passed ACP conformance trials | Refuses with `409 messages-unsupported` |

At most **16 messages** may sit in `Queued` for one run. A seventeenth gets `409 too-many-messages`, and the server stores nothing on any refusal.

### Interrupts

**Departure from earlier session drafts.** Both an earlier session draft and an earlier `send` draft let `--interrupt` jump ahead of every queued message. That contradicts the approved requirement [`messages-in-order`](../../../../../requirements/server/messages-in-order.yaml), which requires delivering messages to the agent in arrival order.

**Proposed rule:**

- `send --interrupt` stores the message at the **end of the queue** with the next `seq` number and records a cancel request against the running turn.
- If a turn is running and not already `Cancelling`, the session owner sends ACP `session/cancel` for that turn.
- Once that turn ends (as `Cancelled` or after the ignored-cancel stop), the session owner delivers waiting messages in strict `seq` order.
- When no earlier message waits (the common case), the interrupting message runs next. When earlier messages do wait, they run first so a correction never arrives ahead of the instruction it changes.
- A second `--interrupt` arriving while a turn is already `Cancelling` stores its message at the next `seq` and doesn't send a duplicate `session/cancel` for the same turn. Once the next turn starts, a later `--interrupt` can cancel that turn.
- When no turn is running (for example while queued or between launches), the server stores the message and doesn't send a cancel.
- Cancelling a turn doesn't revert file edits or side effects that the turn already performed.

### Concurrent senders and authority

Each message gets its own turn, and afakt keeps separate messages apart. The server sets `sender` from the authenticated caller rather than from message text ([`message-sender-recorded`](../../../../../requirements/server/message-sender-recorded.yaml)). An agent's message can't count as a person's approval, widen the task's rights or time limit, or request `root` on a task.

### Repeated requests and exit statuses

`af agent send` generates one `Idempotency-Key` per invocation. After a broken HTTP response or network timeout, the command-line tool retries with the same key and receives the same `202` message object even if the run closed in the meantime. A retry never triggers a second `session/cancel`. If the command-line tool still can't confirm the result after its retry budget, it prints `send-unconfirmed` with hint `af agent view ID` and exits `1`. Running `af agent send` a second time creates a second message with a new key.

| Exit status | Meaning |
| --- | --- |
| `0` | Server stored the message |
| `1` | Refusal (`400`/`409`/`422`), `launch-not-found`, `server-unreachable`, or `send-unconfirmed` |
| `2` | Local interrupt (`SIGINT`/`SIGTERM`), which may leave the message stored |
| `4` | Missing or invalid credentials (`401`) |

## Turn deadlines and ignored cancels

These independent timers bound every ACP run:

| Timer | Scope | Default | On expiry |
| --- | --- | --- | --- |
| Task `spec.timeLimit` (or conversation `spec.turnTimeLimit`) | Whole task running time (or one conversation turn) | 30 m (1 m to 2 h) | Send `session/cancel`, close intake, mark `Queued` messages `Refused`, end adapter, end task `TimedOut` (`TimeLimit`) |
| Silent-turn deadline (proposed) | Time with zero valid ACP frames from the adapter during a running turn | 20 m | End adapter (`Failed`, reason `AgentStalled`) and mark turn `Failed`. A task continues if `interruptionLimit` allows |
| Ignored-cancel deadline (proposed) | Time after `session/cancel` without a `session/prompt` response | 30 s | End adapter (`Failed`, reason `CancelIgnored`), mark turn `Interrupted` |

**Why 20 minutes for silent turns?** Codex and `agy` allow up to 960 seconds (16 minutes) for one Model Context Protocol (MCP) tool call ([Tools from the gateway](../../engineering/architecture/agents/spec/rendering.md#tools-from-the-gateway)), and a long build or test command may run without printing output for more than 10 minutes. Setting the silent-turn deadline to 20 minutes avoids ending honest tool calls while catching wedged adapters well before a 2-hour task limit.

**Ignored cancel behavior.** If an adapter ignores `session/cancel` for 30 seconds (pending measurement of real tool-call cancel latency in the running trial), the session owner skips graceful waiting and ends the adapter. The launch finishes `Failed` with reason `CancelIgnored`. For a task, `CancelIgnored` counts against `interruptionLimit` (default `1`). If a retry remains, the task starts a new launch under its `continuationPolicy`. All `Queued` messages remain queued for delivery after the continuation prompt. If no retry remains, the task ends `Failed` (`Interrupted`) and every `Queued` message becomes `Refused`.

## The end of a task

Unlike a conversation, a task never idles between turns. When a turn ends with `Completed` or `Cancelled`, one database transaction selects the next step:

1. Query the lowest `seq` message in state `Queued` for this task.
2. If a message exists, leave intake open and start its turn.
3. If none exists, mark the task's message intake `Closed`.

Any concurrent `POST /messages` runs against the same row lock. Either it commits before `Closed` (so the task takes that message for the next turn) or after `Closed` (so `send` receives `409 run-closed`). This race never drops an accepted message.

After closing intake, the owner ends the adapter cleanly (`[255, 0]`) and the dispatcher collects `/mnt/workload/output` and the workspace patch or archive. Because collection follows intake close, `view` can show `Running` or `Stopping` for a task whose `send` already returns `run-closed`.

A `stop`, `spec.timeLimit`, or any non-recoverable turn failure (such as `ProtocolError`, `OutputBudgetExceeded`, or `HarnessRefusedSetting`) closes intake and marks all `Queued` messages `Refused` as it ends the task. A crash, `SessionOwnerLost`, `CancelIgnored`, or provider limit keeps `Queued` messages for the continuation launch while retries remain under `interruptionLimit`.

## Permission requests

When an adapter sends `session/request_permission`, the session owner handles it in four strict steps:

1. **Fence and check.** Verify a turn is `Running`, `sessionId` matches the bound `acp_session_id`, `toolCallId` belongs to an open `tool_call` announced in this turn, `requestId` isn't already pending, pending count is below 16, and `options` has 1 to 8 valid entries ([Hostile input and limits](security-and-limits.md#permission-request-fencing)). Any failure records `permission_refused` and answers `cancelled`.
2. **Apply launch policy.** Unattended tasks set the harness's unattended mode at startup so normal workspace tools don't prompt. If a request arrives anyway and no writer holds the lease, apply the launch's unattended rule.
3. **Route to the writer.** If a client holds the [writer lease](../../terms/writer-lease.md) (conversations with an attached writer), append a `permission` control event and wait for an `answer` with the current `writer_epoch`, matching `requestId`, and valid `optionId`. On writer takeover, re-emit all pending requests under the new `writer_epoch`.
4. **Fallback when nobody answers.** Without a writer lease holder, the session owner sends the launch default at once. When a writer disconnects, releases the lease, or lets the 5-minute lease expire without answering, the session owner sends the launch default for all pending requests so a turn never hangs.

**Unattended defaults per harness:**

| Harness | Startup mode | Default when no writer answers | Status |
| --- | --- | --- | --- |
| Claude Code | `bypassPermissions` | `cancelled` | Unattended mode suppressed prompts in trials. The `cancelled` reaction on real Claude Code is untried |
| Codex | Full-access mode | `cancelled` | Unattended mode suppressed prompts in trials. The `cancelled` reaction on real Codex is untried |
| `agy` | Open (`default`, `accept-edits`, `auto`, `plan`) | Open (see below) | In VM trials `agy` asked twice per task, and rejecting a write on an older version ended the run |

**Proposed rule for `agy`.** First test `agy acp` with `session/set_mode` set to `auto` in the running trial. If `auto` suppresses permission requests in workloads, `agy` uses `cancelled` as its fallback like Claude Code and Codex. Should `agy` still emit `session/request_permission` during unattended tasks, add an explicit launch rule for `agy` that picks an `allow_once` option (and **never** an `allow_always` option) when no writer holds the lease, because the microVM, Landlock, and host egress policies enforce the actual security boundary and `agy` already refuses `allowedCommands`. Never answer any harness with `allow_always` where a single-use option was meant.

## Differences between tasks and conversations

[Agent execution](../../engineering/architecture/agents/execution.md#more-work-for-an-agent) planned messages for conversations only. Tasks share the same `agent_messages` table, states, and session owner, with five intentional differences:

| Aspect | Conversation | Task |
| --- | --- | --- |
| Message when no launch is open | Starts a new launch | Waits during an automatic continuation, otherwise `409 run-closed` |
| Mode `Headless` | Queues message for the next headless launch | Refuses with `409 run-headless` |
| Between turns with an empty queue | Waits idle, then suspends after `idleTimeout` | Closes intake atomically and ends the task |
| `root` on a message | Allowed (starts a new instance if it differs) | Refused (`400`) |
| Output collection | Collects `/mnt/workload/output` after every turn and attaches it to the answered message | Collects `/mnt/workload/output` and workspace patch/archive once after the last turn |
