---
type: RFC Page
title: Wait and events
description: How agent wait ends, what it prints, how each harness uses it, and the one-time read of events.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:50:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T07:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T09:57:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli, events]
sidebar: {label: Wait and events, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Wait and events

This page is the approved design. `wait` is the one way to learn that a run has ended.

## `af agent wait`

```sh
af agent wait ID... [--any] [--timeout DURATION]
```

It takes 1 to 100 IDs of agents or launches. Without `--any`, it returns once every run is over. With `--any`, it returns once one of them is over.

### The end of a run

**A run is over when its task has ended,** and not when one launch does. The task has a state of its own in the server's database, apart from its launches. Only the task's outcome ends it.

Suppose that a provider's limit ends a launch, and the account resets at night. That launch has ended, and no launch that continues it exists yet. `wait` reads the task, so it goes on, and shows the run as `Queued` with a reason such as `AccountAtLimit`. [After a crash or a limit](../../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash), `wait` follows the new launch, also if it got the ID of the first one. In the answer, `launchID` is the newest launch.

**An old launch ID names its successor.** A read of a launch that another one continues shows that one's ID as `continuedBy`, in `view`, `list`, and `result`, as [`retried-launch`](../../../../../requirements/server/retried-launch.yaml) requires.

**Only what the server has recorded is an end.** A time-out, a lost connection, or an error of the server never becomes one.

![An agent session starts a run, and gets the launch ID once the server accepts it. Next, the session starts the wait command in the background, which reads the state of the run from the server. While nothing changes, the server keeps that request open. During a restart of the server, the request ends without an answer, and the command line asks again. At the end of the run, the worker sends the output and the patch, and reports the end. The read then returns the outcome. The command exits, its harness reports the exit to the session, and the session reads the result.](./wait.d2)

| Case | Behavior of `wait` |
| --- | --- |
| An end before `wait` started | Returns at once, because it reads the current state and doesn't need a cursor |
| A queued run, without a harness yet | Goes on waiting. A queued launch has a reason, such as `AccountAtLimit`, which shows in a time-out |
| A launch ends, and the task is still open | Goes on waiting, also between two launches |
| More than one ID | Returns once each run is over, even if one of them failed before the others ended |
| `--any` | Returns once one is over, with the state of every ID. The caller leaves the ended ones out of its next `wait`, or that one returns at once |
| `--timeout` passes | Exits `1` with `wait-timed-out` and each state. It doesn't record or stop anything. Without the option, `wait` has no limit of its own |
| A broken connection, or a server restart | Asks again, with growing pauses, for up to 5 minutes without an answer, and never past `--timeout`. Then it exits `1` with `server-unreachable` and the command to run again |
| No connection at the first request | Fails at once with `server-unreachable` |
| An ID without a record on the server | Exits `1` with `launch-not-found`. A [restart can lose records](../../engineering/architecture/agents/execution.md#a-launch-on-main), and the message warns that the agent may have run. It doesn't start one again |
| A run whose worker is down | Goes on waiting. See [While the worker is down](#while-the-worker-is-down) |
| Ctrl+C or `SIGTERM` | Exits `2` with the IDs, and the runs go on |
| A second `wait` for the same run | Gets the same answer, because reading doesn't consume it |

Note that `wait --timeout` limits the wait, and `run --timeout` limits the run.

**Long poll:** `wait` reads `GET /api/v1/agent-task-states?id=ID&id=ID&holdSeconds=30`. The server answers at once if one of the listed runs is over. Otherwise, it answers when one ends, or after the hold of at most 30 seconds, with the state of each. A `wait` for all runs leaves the ended IDs out of its next read. An end then arrives soon, without a stream of requests. The run's output isn't part of the answer.

### While the worker is down

**`wait` watches the workload, and not the worker.** A worker that's down is no reason for it to return. It returns when runs end, at `--timeout`, or without an answer from the server. When it answers anyway, the entry of an open launch says that its worker is down, for as long as that lasts: `reason: WorkerUnreachable`, as the [states of a launch](../../engineering/architecture/agents/spec/states.md#states) define it after a minute of silence. Rows of `view` and `list` say it too.

**Today, the server learns of a run's end only from its worker.** A run that ends while its worker is down shows as under way until the worker is back, and its end shows then. A `stop` waits for the worker too. How the server learns of an end without the worker comes with the work that keeps a workload running without its worker ([tbhb-dev/afakt#3242](https://github.com/tbhb-dev/afakt/pull/3242)), and this RFC doesn't design it.

`main` doesn't keep a workload running without its worker yet. The supervisor ends the virtual machine when its worker leaves, through the life pipe in [`serve.go`](../../../../../../../internal/modules/workloads/internal/adapters/vmprovider/serve.go). [Supervision](../../engineering/architecture/workloads/supervision.md#adoption) designs the other way.

### Output

An agent gets one object of bounded size on standard output, also when the exit status isn't `0`. Each entry has fixed fields, without any text that an agent wrote.

```json
{"schema_version":"v1","timedOut":false,"runs":[{"id":"agent_launch_01mb7f0000e008000000000001","agentID":"agent_01mb7f0000e008000000000000","launchID":"agent_launch_01mb7f0000e008000000000001","state":"Ended","outcome":"Succeeded","reason":"","exitCode":0},{"id":"agent_launch_01mb7f0000e008000000000004","agentID":"agent_01mb7f0000e008000000000005","launchID":"agent_launch_01mb7f0000e008000000000004","state":"Running","outcome":"","reason":"","exitCode":null}]}
```

`state`, `outcome`, and `reason` are those of the run, with the values of [a launch](../../engineering/architecture/agents/spec/states.md). The answer and the files come from [`result`](results.md#af-agent-result). With `--plain`, each run is one line.

### Exit statuses

| Status | Meaning |
| --- | --- |
| `0` | Each run `Succeeded`. With `--any`, at least one is over, and each one that's over `Succeeded` |
| `1` | A run ended another way, the wait timed out, an ID is unknown, or the server didn't answer |
| `2` | Interrupted |
| `4` | Missing credentials |

A harness reports only the status and the output. The error line on standard error gives the case as a code: `launch-failed`, `launch-timed-out`, `launch-cancelled`, `launch-lost`, `launch-refused`, `wait-timed-out`, `server-unreachable`, or `launch-not-found`. If more than one applies, the first in that order goes into the line.

**`Succeeded` doesn't mean that the agent did its task.** The outcome only says how the launch ended. [`result`](results.md#reliance-on-a-result) has what the agent handed back.

## Use in an agent session

A session starts its runs, then starts `wait` as a **background command** of its harness, and goes on with its work. The harness tells the session when the command exits.

One `wait --any` can watch every run of a session. That's one background command, and not one for each run:

```sh
af agent wait agent_launch_01mb7f0000e008000000000001 agent_launch_01mb7f0000e008000000000004 --any
```

No record of these observations is in this repository, so treat all three rows as unverified here.

| Harness | The exit of a background command |
| --- | --- |
| Claude Code | It reports the exit to the session |
| `agy` | In one headless run of `agy` 1.6.7, a command went to the background, the turn ended, and `agy` got the exit status and output after that. Nobody has tried an interactive session |
| Codex | Nobody has tried whether an idle session learns of it. Until a trial does, don't count on it. Run `wait --timeout` within the turn, and repeat it until the runs are over |

Running `wait` again is always safe, because it returns at once for runs that are over. That covers a harness that ends a background command after a time, and a session that lost track. A new session that doesn't know the IDs can find them with `af agent list --session ID` or `--label`.

## `af agent events`

Reads changes of state after a cursor, once.

```console
$ af agent events --after h1:4820 --session SESSION_ID
{"schema_version":"v1","cursor":"h1:4822","more":false,"events":[{"cursor":"h1:4822","time":"2030-01-01T00:00:00Z","agentID":"agent_01mb7f0000e008000000000000","launchID":"agent_launch_01mb7f0000e008000000000001","state":"Ended","outcome":"Succeeded","reason":"","exitCode":0}]}
```

- **One bounded read** of `GET /api/v1/agent-launch-events?after=CURSOR`. It returns at most 100 events by default, takes `--limit`, `--session`, and `--label`, and doesn't wait for more. `more` says that the next read has further events. A `--watch` option belongs to the later work on streaming.
- **Source.** The events are the [agent launch events](../../terms/agent-launch-event.md) that the architecture pages plan to commit with each [change of a launch](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database). Each one has IDs, a state, and codes, but no prompt or output. A worker that's down isn't a change of state, so it doesn't make an event. The end of a launch doesn't say that the run is over, because another launch can follow. [`wait`](#the-end-of-a-run) says that.
- **Cursor.** It's opaque, and `list --json` gives the first one.
- **Order.** Each event gets its position from one counter row, which the transaction updates as its last write. A plain database sequence hands out numbers before the commit, and a reader could pass a number that appears later.
- **Store.** The read doesn't use NATS, whose [stream](../../engineering/architecture/events/delivery.md#streams) keeps events for at most 24 hours.
- **Expiry.** A cursor from a restored or replaced database gets HTTP 410. The command exits `1` with `cursor-expired` and the hint `af agent list --json`, and never starts over without saying so.
