---
type: RFC Page
title: Messages to a run
description: Proposes agent send, which gives a running task a further message, and says what ends such a task and what each harness still has to show.
x-afakt-id: 01mb7stka8eshas9etrdv6np2k
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T04:58:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T04:58:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:00:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli]
sidebar: {label: Messages to a run, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Messages to a run

**A running agent task takes messages, with `af agent send`.** The rest of this page is a proposal for how. It covers tasks only, and not what `send` does for a conversation.

A message needs a run over the [Agent Client Protocol](https://agentclientprotocol.com/) (ACP), where afakt stays connected to the harness and can give it another prompt. A run in print mode (`Headless`) gets one prompt and takes no further input. `main` has no ACP code yet.

## `af agent send`

```console
$ af agent send agent_01mb7f0000e008000000000000 -p "Run the unit tests before you edit more."
agent_message_01mb7f0000e008000000000002
next: af agent wait agent_01mb7f0000e008000000000000
```

```sh
af agent send ID (-p TEXT | -f FILE) [--interrupt]
```

- **`ID`** is one agent or launch. The message goes to the run, whichever launch the ID names.
- **Text.** `-p TEXT` or `-f FILE`, as for `run`, because [a flag means the same in every command](../../../../../rules/design/ux-cli-human.yaml). `-f -` reads standard input. A call takes one of the two, and not both. The text arrives unchanged, and has the [limits of a prompt](../../engineering/architecture/agents/spec/fields.md#fields-of-the-agent-spec).
- **`--interrupt`** cancels the current turn first. See [Interrupts](#interrupts).

`send` returns once the server has **stored** the message. It doesn't wait for the harness to get it or to answer, and has no option that does: [`wait`](wait-and-events.md#af-agent-wait) reports the end. Standard output has only the message's ID. With `--json`, it gets one object:

```json
{"schema_version":"v1","message":{"messageID":"agent_message_01mb7f0000e008000000000002","agentID":"agent_01mb7f0000e008000000000000","state":"Queued","interrupt":false},"hint":"af agent wait agent_01mb7f0000e008000000000000"}
```

### HTTP responses

`send` uses `POST /api/v1/agent-tasks/{id}/messages`, where `{id}` names the task's agent or one of its launches (proposed).

| Response | When |
| --- | --- |
| `202` with the message | The server has stored it, or already had it under the same `Idempotency-Key` |
| `400` | No text, or text over the limit of a prompt |
| `401` | Missing credentials |
| `404` | `launch-not-found` |
| `409` | `run-closed`, `run-headless`, `messages-unsupported`, or `too-many-messages`, as below |
| `422` | The key belongs to a request with other content, as for [a repeated creation](../../../../../requirements/server/repeated-request.yaml) |

### The state of a run

| Run | `send` |
| --- | --- |
| Queued, or its harness is starting | Stores the message. The first turn is still the run's prompt |
| A turn runs | Stores the message. It gets the **next turn**, after any message that waits already, and adds nothing to the current one |
| Between two launches, after a crash or a provider's limit | Stores the message. The new launch gets it after its own first prompt |
| Ending, ended, or stopped | Refuses with `run-closed`. The hint is `af agent result ID` |
| In print mode, also while queued | Refuses with `run-headless` |
| With a harness that hasn't [passed its trials](#harness-abilities) | Refuses with `messages-unsupported` |

At most 16 messages wait for one run. One more gets `too-many-messages`. After a refusal, the server doesn't have the message.

### The state of a message

[`view`](commands.md#af-agent-list-view-stop-and-delete) lists each message of a run with its ID, state, sender, time, and whether it interrupts, but without its text. It reads `GET` on the same route, which returns no text either (proposed). The states are those of a conversation's message, plus `Delivering` and `DeliveryUnknown`:

| State | Meaning |
| --- | --- |
| `Queued` | It waits for its turn |
| `Delivering` | afakt has begun to hand it to the harness. The server records this before it writes the prompt, so no restart sends it twice |
| `Delivered` | The harness has taken it |
| `Answered` | Its turn ended with an answer |
| `Interrupted` | Its turn didn't finish, for example because of an interrupt or a crash. The agent may have acted on it. afakt doesn't send it again |
| `DeliveryUnknown` | afakt lost the session, for example in a restart, before it saw the harness take the message, so nobody knows whether the agent got it. As with `Interrupted`, the text isn't sent again |
| `Refused` | The run ended before afakt began to hand it over |

**When has the harness taken a message?** ACP answers [`session/prompt`](https://agentclientprotocol.com/protocol/prompt-turn) only when the turn ends, and has no earlier receipt. Proposed: the first `session/update` of that turn counts, or else the answer. Which updates each adapter sends first is untried. A sender sees `DeliveryUnknown` in `view` and in the count of `wait`, and decides whether to send the text again.

### Interrupts

`--interrupt` makes the server send [`session/cancel`](https://agentclientprotocol.com/protocol/prompt-turn) for the turn that runs when it stores the message. That message is next. It goes ahead of every message that waits without the option, even one that arrived hours earlier. Should no turn run at that moment, there's nothing to cancel. Careful: a cancel doesn't restore files that the turn had half changed.

**A harness that ignores the cancel leaves the turn running.** What then? After 30 seconds, afakt ends the harness. The launch ends as `Failed` with the reason `CancelIgnored`, and the task [continues as after a crash](../../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash), with the message still waiting. This counts against `interruptionLimit`, which is 1 by default. With none left, the task fails with `Interrupted`, and the message is `Refused`.

### Two senders

Each message gets its own turn, and afakt never merges two. Those with `--interrupt` go first. Within each of the two groups, the order in which the server stored them counts. What about two interrupts? During a pending cancel, a second one doesn't cancel again. Later it can, and then it cancels the turn of the first, also if another sender wrote that one.

For each sender, the server keeps the same record as for [the starter](programs-and-plan.md#the-starter-of-a-run). No message from an agent counts as a person's approval. Messages change neither the task's rights nor its time limit, and they can't ask for root.

### A repeated request

`send` gives its request an `Idempotency-Key`. After a broken answer, it sends the request again with that key, and gets the same message, also if the run has closed meanwhile. Such a repeat never cancels a second turn. If the result is still in doubt, the error is `send-unconfirmed` with the hint `af agent view ID`. **A second `send` that a caller types is a second message.**

### Exit statuses

`0` once the server has stored the message. `1` for a refusal, `launch-not-found`, `server-unreachable`, or `send-unconfirmed`. `2` for an interrupt of the command, which may leave the message stored. `4` for missing credentials.

## The end of a task

Proposed: when a turn ends, the server takes the next waiting message. **If none waits, it closes the run to messages, and the task ends.** Unlike a conversation, a task doesn't wait idle for a further one.

What if a message arrives at that moment? One transaction in the server decides. If it stores the message first, that message gets the next turn. After the close, `send` gets `run-closed`. This race never loses a message that `send` accepted. afakt collects the results after it closes the run, so `view` can still show `Running` for a run that refuses messages.

A waiting message follows a turn that succeeded or that an interrupt cancelled. A `stop`, the time limit, or a turn that fails for any reason but a crash or a provider's limit ends the task, and each waiting message becomes `Refused`. The turns share one time limit. After a crash or a provider's limit, waiting messages go to the new launch. A launch that starts a new conversation doesn't get the earlier messages again.

[`wait`](wait-and-events.md#the-end-of-a-run) returns after the last turn, and counts the messages without an answer. [`events`](wait-and-events.md#af-agent-events) has nothing for a message or a turn. [`result`](results.md#af-agent-result) gives the answer of the last turn.

## Differences from conversations

The architecture pages [give messages to conversations only](../../engineering/architecture/agents/execution.md#more-work-for-an-agent). A task's messages use the same store and states, with these differences:

| Case | Conversation, as planned there | Task |
| --- | --- | --- |
| The conversation or task doesn't have an open launch | The message starts one | No message starts one. It waits for a continuation, or the server refuses it |
| Print mode | The message waits for the next launch | Refused |
| Between turns, without a message | The instance waits, and afakt suspends it later | The task ends |
| `root` on a message | Allowed | Not allowed |

## Harness abilities

Treat this section as unverified here. What's known comes from trials outside any afakt server, and this repository has no record of them. In a comparison of the three harnesses, `session/cancel` cancelled a running turn, and the adapter closed it with a cancelled result. Claude Code also took a second prompt in one ACP session.

| Harness | Over ACP | Cancel of a running turn | Second turn |
| --- | --- | --- | --- |
| Claude Code | Adapter `claude-agent-acp` | Tried | Tried |
| Codex | Adapter `codex-acp` | Tried | No trial says plainly that it took one |
| `agy` | Built in, as `agy acp` | Tried | Not shown |

Before a build offers `send` for a harness, it tries these in a workload, with the versions of the image:

- a second turn after one that ended, which is new for Codex and `agy`, and a repeat for Claude Code
- a further prompt after a cancelled turn, in the same session
- how long a cancel takes while a tool runs, to check the 30 seconds

ACP has a price. A restart of the server [interrupts the running turn](../../engineering/architecture/agents/execution.md#a-lost-session-owner), while a run in print mode goes on.
