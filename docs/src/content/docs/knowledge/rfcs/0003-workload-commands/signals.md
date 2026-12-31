---
type: RFC Page
title: Signals
description: What Ctrl-C, SIGTERM, a closed terminal, and the leave keys do in each command, and which program keeps the time before it forces the end.
x-afakt-id: 01mawqpayvetn9rd300cw854yn
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-27T21:49:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      at: "2026-12-27T21:49:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T02:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Signals

## Events

| What happens | `exec` without a terminal | `shell` and `exec -t` | `run` without `-t` | `run -t` |
| --- | --- | --- | --- | --- |
| Ctrl-C | `INT`, and `KILL` 3 s later | A key. The terminal in the workload sends `INT` | Stop with `INT`, and `KILL` 10 s later | A key |
| A second Ctrl-C | `KILL` at once | A key | `KILL` at once, and the wait ends | A key |
| `SIGTERM` to afakt | `TERM`, and `KILL` 3 s later | Leaves. The command goes on (question 1) | Stop with `TERM`, and `KILL` 10 s later | As without `-t` |
| Closed terminal, or `SIGHUP` | The command goes on | The command goes on | After 30 s, stop with `TERM` | After 30 s, stop with `HUP` |
| Ctrl-P, then Ctrl-Q | Input | Leaves. The command goes on | Input | Leaves. The workload goes on (question 7) |
| `SIGKILL` to afakt | The command goes on | The command goes on | After 30 s, stop with `TERM` | After 30 s, stop with `HUP` |

`attach` follows the column of its command for the writer. For a reader, Ctrl-C ends only the view. Before a command has started, a first signal does what [`B7`](behaviors.md) says, and for `run` what `B2` says.

A `SIGHUP` isn't a signal to pass on. The command line ends, and the server notices that it's gone.

## One subscription for each command

Each command takes signals from `Interrupts` of `internal/platform/osdrivers/signals`, which has room for a first and a second one. It subscribes before its first request to the server. From that request on, it reads only that channel, and a signal doesn't cancel the requests.

`cmd/afakt-next` also cancels the context at the first signal, with `signal.NotifyContext`. That's enough for `list`. For these commands it isn't, because it drops every later signal, so a second Ctrl-C can't arrive.

**On Windows,** a Ctrl-C arrives as an interrupt, and a closing console as `SIGTERM`. Passing that on would end the command of an `exec` whose window somebody closed. The command line there counts a `SIGTERM` as a terminal that's gone (question 2).

## The timer for `KILL`

The command line says how long, and a program beside the workload keeps the time. A laptop can sleep or lose its network right after the first Ctrl-C.

| Command | Who keeps the time | How long |
| --- | --- | --- |
| `run` | The supervisor, as part of the stop | `terminationGrace`, 10 s without one |
| `exec` without a terminal | The guest, as part of the signal | `killAfter`, `3s` |
| A disconnect of `run` | The supervisor, after the server's 30 s | `terminationGrace` |

`run` has to end within 15 seconds of the first Ctrl-C, as [the approved requirement](../../../../../requirements/command-line-tool/workload-commands/run-command/run-interrupt.yaml) says. The grace period takes 10 of them.

## Changes to the API

Main doesn't have these fields yet. All names follow [`naming-004`](../../../../../rules/engineering/naming.yaml#naming-004).

| Where | Field | Meaning |
| --- | --- | --- |
| The body of a stop, `WorkloadStopRequest` | `signal`: `INT`, `TERM`, or `HUP` | The signal that the stop begins with. Without it, `TERM`, as today |
| The same body | `terminationGrace`, which exists | A later stop with a shorter time now shortens it |
| The server's route for a signal to a command | `signal`, and `killAfter`, from `0s` to `60s` | Send the signal, and `KILL` after that time. Without `killAfter`, no `KILL` follows |
| The guest's `POST /v1/tasks/{id}/signal` | `kill_after_ms` | The same, on the way to the guest |

A stop with a `signal` is the smallest change for `run`. Today, a stop already has a time, and the supervisor already sends `TERM` and then `KILL`. Along that path, the new field goes from the stop through the answer to the worker's report to the supervisor, which signals the guest. An `INT` needs nothing new in the guest, which gives it to the whole process group of a container's main process.

Another way is a signal call for the main process and a stop 10 seconds later. It makes two calls, and needs somebody to keep the time between them.

## A stop can arrive too late

The worker learns of a stop in the answer to its report. The server waits up to 10 seconds before it answers a report, and answers at once when something changes. But the worker starts its next report [at the soonest 10 seconds after the last one began](https://github.com/tbhb-dev/afakt/blob/55ce7551a6983fbd735dd4f334fce9ec929e6c70/internal/modules/workloads/internal/app/worker_reporter.go). After a quick answer, such as one with a new reservation, the worker waits out the rest of that time. A Ctrl-C then waits, and `run` can take up to 20 seconds. This comes from reading the code. No trial ran it, because no worker program exists yet.

Step 4 lets a worker send its next report at once after an answer with something new.

A worker that has lost its connection to the server doesn't get the stop at all. `run` then waits, and a second Ctrl-C ends the wait.
