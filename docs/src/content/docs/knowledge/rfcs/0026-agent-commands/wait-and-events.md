---
type: RFC Page
title: Wait and events
description: How agent wait ends, what it prints, how each harness uses it, what happens on a silent worker, and the one-time read of events.
x-afakt-id: 01mb7fhfjjeb88p6yr2mhf6rks
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T02:05:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T02:05:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T04:58:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:00:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli, events]
sidebar: {label: Wait and events, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Wait and events

This page is a proposal. `wait` is the one way to learn that a run has ended.

## `af agent wait`

```sh
af agent wait ID... [--any] [--timeout DURATION] [--unreachable-after DURATION]
```

It takes 1 to 100 IDs of agents or launches. Without `--any`, it returns once every run is over. With `--any`, it returns once one of them is over.

### The end of a run

**A run is over when its task has its result,** which means that the server has recorded an outcome and starts no further launch. Suppose that a crash or a provider's limit interrupts a task. [afakt then continues it](../../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash) in a new launch, and `wait` goes on with that one, also if it got the ID of the first launch. In the answer, `launchID` is the launch that ended last.

**A [waiting message](messages.md#the-end-of-a-task) keeps the run going,** so `wait` returns after its last turn.

**Only an outcome from the server is an end.** A time-out, a lost connection, or an error of the server never becomes one.

![An agent session starts a run, and gets the launch ID once the server accepts it. Next, the session starts the wait command in the background, which reads the state of the run from the server. While nothing changes, the server keeps that request open. During a restart of the server, the request ends without an answer, and the command line asks again. After the worker has reported the end of the run, the next read returns the outcome. The command then exits, its harness reports the exit to the session, and the session reads the result.](./wait.d2)

| Case | Behavior of `wait` |
| --- | --- |
| An end before `wait` started | Returns at once, because it reads the current state and doesn't need a cursor |
| A queued run, without a harness yet | Goes on waiting. A queued launch has a reason, such as `AccountAtLimit`, which shows in a time-out |
| More than one ID | Returns once each run is over, even if one of them failed before the others ended |
| `--any` | Returns once one is over, with the state of every ID. The caller leaves the ended ones out of its next `wait`, or that one returns at once |
| `--timeout` passes | Exits `1` with `wait-timed-out` and each state. It doesn't record or stop anything. Without the option, `wait` has no limit of its own |
| A broken connection, or a server restart | Asks again, with growing pauses, for up to 5 minutes without an answer, and never past `--timeout`. Then it exits `1` with `server-unreachable` and the command to run again |
| No connection at the first request | Fails at once with `server-unreachable` |
| An ID without a record on the server | Exits `1` with `launch-not-found`. A [restart can lose records](../../engineering/architecture/agents/execution.md#a-launch-on-main), and the message warns that the agent may have run. It doesn't start one again |
| A run whose worker stops reporting | See [A silent worker](#a-silent-worker) |
| Ctrl+C or `SIGTERM` | Exits `2` with the IDs, and the runs go on |
| A second `wait` for the same run | Gets the same answer, because reading doesn't consume it |

Note that `wait --timeout` limits the wait, and `run --timeout` limits the run.

Proposed: the server keeps each read open until the state changes or a short limit passes. An end then arrives soon, without a stream of requests. The run's output isn't part of the answer.

### Output

An agent gets one object of bounded size on standard output, also when the exit status isn't `0`. Each entry has fixed fields, without any text that an agent wrote.

```json
{"schema_version":"v1","timedOut":false,"runs":[{"id":"agent_launch_01mb7f0000e008000000000001","agentID":"agent_01mb7f0000e008000000000000","launchID":"agent_launch_01mb7f0000e008000000000001","state":"Ended","outcome":"Succeeded","reason":"","exitCode":0,"unansweredMessages":0},{"id":"agent_launch_01mb7f0000e008000000000004","agentID":"agent_01mb7f0000e008000000000005","launchID":"agent_launch_01mb7f0000e008000000000004","state":"Running","outcome":"","reason":"","exitCode":null,"unansweredMessages":1}]}
```

`state`, `outcome`, and `reason` are those of [a launch](../../engineering/architecture/agents/spec/states.md). The answer and the files come from [`result`](results.md#af-agent-result). With `--plain`, each run is one line.

`unansweredMessages` counts the [messages](messages.md#the-state-of-a-message) that aren't `Answered`, and [`view`](commands.md#af-agent-list-view-stop-and-delete) shows which. It doesn't change the exit status. A `Succeeded` run has no `Queued` or `Refused` message, but can have an `Interrupted` one.

### Exit statuses

| Status | Meaning |
| --- | --- |
| `0` | Each run `Succeeded`. With `--any`, at least one is over, and each one that's over `Succeeded` |
| `1` | A run ended another way, the wait timed out, a worker stopped reporting, an ID is unknown, or the server didn't answer |
| `2` | Interrupted |
| `4` | Missing credentials |

A harness reports only the status and the output. The error line on standard error gives the case as a code: `launch-failed`, `launch-timed-out`, `launch-cancelled`, `launch-lost`, `launch-refused`, `worker-unreachable`, `wait-timed-out`, `server-unreachable`, or `launch-not-found`. If more than one applies, the first in that order goes into the line.

**`Succeeded` doesn't mean that the agent did its task.** The outcome only says how the launch ended. [`result`](results.md#reliance-on-a-result) has what the agent handed back.

## Use in an agent session

A session starts its runs, then starts `wait` as a **background command** of its harness, and goes on with its work. The harness tells the session when the command exits.

One `wait --any` can watch every run of a session. That's one background command, and not one for each run:

```sh
af agent wait agent_launch_01mb7f0000e008000000000001 agent_launch_01mb7f0000e008000000000004 --any
```

| Harness | Evidence about the exit of a background command |
| --- | --- |
| Claude Code | It reports the exit to the session |
| `agy` | In one headless run of `agy` 1.6.7, a command went to the background, the turn ended, and `agy` got the exit status and output after that. Nobody has tried an interactive session |
| Codex | Nobody has tried whether an idle session learns of it. Until a trial does, don't count on it. Run `wait --timeout` within the turn, and repeat it until the runs are over |

Running `wait` again is always safe, because it returns at once for runs that are over. That covers a harness that ends a background command after a time, and a session that lost track. A new session that doesn't know the IDs can find them with `af agent list --session ID` or `--label`.

## A silent worker

**Open.** A coordinating session must not forget a run that has to start again elsewhere. Yet a worker can stop reporting after it has claimed a run. In the planned design, the launch then shows [`WorkerUnreachable`](../../engineering/architecture/agents/spec/states.md#states) after a minute and doesn't end, because the server [doesn't start a second copy](../../engineering/architecture/workloads/scheduling.md#failures). A `wait` that only looks for ends could wait for days.

### Recommendation

- **`wait` returns** once the worker hasn't reported for 10 minutes (proposed). It does so also without `--any` and while other runs go on. Such a run shows `state: "Unreachable"` without an outcome, under the code `worker-unreachable`. If the caller knows that the computer is asleep, it can set a longer limit with `--unreachable-after`.
- **Commands in the answer.** Its `hint` is `af agent stop ID`. For ending the run, the message also has `afakt workload delete --force WORKLOAD`, and it says that a new `af agent run` starts the work again.
- **Alarm.** The server raises one. A [fault page](../../engineering/faults/worker-silent.md) exists already, and the [list of faults without an alarm](../../engineering/architecture/alarms/faults-without-alarm.md#without-effect-until-a-later-part) puts off this decision until the scheduler places work. For its form, see the [alarm definitions](../../engineering/architecture/alarms/definitions.md).
- **No automatic second copy.**

`af agent stop` doesn't end such a run. A worker only learns of the recorded stop from the answer to its next report, and the launch shows `Stopping` until then. [`delete --force`](../../engineering/architecture/workloads/scheduling.md#commands-for-workers) of its workload ends it as `Lost` with the reason `Unconfirmed`. That loses its output, and the worker deletes its disks once it comes back. Nobody has built that command yet. `main` has [`afakt worker remove --force`](../../../manual/reference/commands/afakt/afakt-worker-remove.1.md), which loses every workload of that worker.

The architecture pages leave ending such a run to a person, and the recommendation keeps that. A session runs `af agent stop`, which ends the old copy when its worker returns, and tells the operator. Then, if two copies can't do harm, it starts a new run.

### Automatic new start

The other choice is that the server starts the run again by itself after a longer limit, such as an hour. That changes the scheduling page. Both copies can then run, because a worker program can stop while its workload [goes on](../0003-workload-commands/behaviors.md). The cost is the model quota twice, two answers and patches for one task, and possibly a repeated action outside through a credential, such as a call to GitHub's API. Only the time limit of the old copy, which the supervisor enforces, bounds it.

## `af agent events`

Reads changes of state after a cursor, once.

```console
$ af agent events --after h1:4820 --session SESSION_ID
{"schema_version":"v1","cursor":"h1:4822","more":false,"events":[{"cursor":"h1:4822","time":"2030-01-01T00:00:00Z","agentID":"agent_01mb7f0000e008000000000000","launchID":"agent_launch_01mb7f0000e008000000000001","state":"Ended","outcome":"Succeeded","reason":"","exitCode":0}]}
```

- **One bounded read.** It returns at most 100 events by default, takes `--limit`, `--session`, and `--label`, and doesn't wait for more. `more` says that the next read has further events. A `--watch` option belongs to the later work on streaming.
- **Source.** The events are the [agent launch events](../../terms/agent-launch-event.md) that the architecture pages plan to commit with each [change of a launch](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database). Each one has IDs, a state, and codes, but no prompt or output. Neither an unreachable worker nor a [message](messages.md) or turn is a change of state, so none makes an event. With messages, a run ends only after its last turn. Only an ignored cancel adds one, when afakt ends that launch as `CancelIgnored`.
- **Cursor.** It's opaque, and `list --json` gives the first one.
- **Order.** Each event gets its position from one counter row, which the transaction updates as its last write. A plain database sequence hands out numbers before the commit, and a reader could pass a number that appears later.
- **Store.** The read doesn't use NATS, whose [stream](../../engineering/architecture/events/delivery.md#streams) keeps events for at most 24 hours.
- **Expiry.** A cursor from a restored or replaced database gets HTTP 410. The command exits `1` with `cursor-expired` and the hint `af agent list --json`, and never starts over without saying so.
