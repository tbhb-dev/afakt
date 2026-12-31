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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T03:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T07:45:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T16:42:00Z"
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T19:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Signals

## Events

| What happens | `exec` without `-it` | `shell` and `exec -it` | `run` without `-it` | `run -it` |
| --- | --- | --- | --- | --- |
| Ctrl-C | `INT`, and `KILL` 3 s later | A key. The terminal in the workload sends `INT` | Stop with `INT`, and `KILL` 10 s later | A key |
| A second Ctrl-C | `KILL` at once, and `exec` returns within 2 s | A key | `KILL` at once, and the wait ends within 2 s | A key |
| `SIGTERM` to afakt | `TERM`, and `KILL` 3 s later | Leaves. The command goes on | Stop with `TERM`, and `KILL` 10 s later | As without `-it` |
| Closed terminal, or `SIGHUP` | The command goes on | The command goes on | After 30 s, stop with `TERM`, or with `HUP` with `-t` | After 30 s, stop with `HUP` |
| Ctrl-P, then Ctrl-Q | Input, with `-i` | Leaves. The command goes on | Input, with `-i` | Leaves. The workload goes on |
| `SIGKILL` to afakt | The command goes on | The command goes on | After 30 s, stop with `TERM`, or with `HUP` with `-t` | After 30 s, stop with `HUP` |

**A Ctrl-C is a key only with `-i` and `-t` together,** because without `-i`, afakt [doesn't send keys](../../../../../requirements/command-line-tool/workload-commands/terminal-in-workload.yaml). With `-t` alone, it's a signal, as without a terminal.

**In `attach`,** the writer's Ctrl-C does what a column says: one of `exec` for a command, and one of `run` for a main process. The server's answer says whether there's a terminal and an input, which picks the column. With both, a `SIGTERM` leaves, for a main process as for a command, and the instance goes on, because the design [doesn't change anything when somebody leaves an `attach`](../../engineering/architecture/workloads/command-execution.md#detach-from-a-command). Without both, the writer's `SIGTERM` does what the column says. A closed terminal or a `SIGKILL` of `attach` only ends the view, and so does a reader's Ctrl-C.

**If the server never answers,** a person still gets their terminal back:

- In `exec` without `-it`, a first Ctrl-C returns after at most 4 s, and a second one within 2 s.
- In `run` without `-it`, `run` goes on waiting after a first Ctrl-C, and a second one returns within 2 s.
- With `-it`, a Ctrl-C is a key, which then doesn't arrive. Ctrl-P and then Ctrl-Q return without an answer from the server.
- In `attach`, the writer has the same as in the column that it follows. A reader's Ctrl-C works without the server.

## Before a command runs

Until the command runs, a Ctrl-C is a signal, also with `-it`. A `SIGTERM` does the same.

| Command | When | First Ctrl-C | Second Ctrl-C |
| --- | --- | --- | --- |
| `run` | Before it asks for a workload | Returns. There's no workload | None, because `run` has returned |
| `run` | It waits for the server's answer | Waits for the answer, then stops the instance and deletes the workload | Ends the wait. `run` says that a workload may exist, and names `afakt workload list` |
| `run` | It has the ID, and the command hasn't started | Stops the instance and deletes the workload | Waits at most 2 s for the server to take a stop with `0s`. If `run` hasn't deleted the workload, it says that the workload may still exist, with its ID |
| `exec`, `shell` | Before it asks for a command | `no command was started in the workload` | None, because it has returned |
| `exec`, `shell` | It waits for the server's answer | Waits at most 2 s for the answer. With the ID, it goes on as in the next row. Without it, `stopped waiting: the command may have run in the workload` | Ends the wait, with that same message |
| `exec`, `shell` | It has the ID, and the command hasn't started | Sends `KILL` and waits at most 2 s. Then it says `stopped waiting: the command may have run in the workload` | Ends the wait, with that same message |
| `attach` | Before the server's answer | Ends `attach`, which doesn't send a signal | None, because it has returned |

`exec` and `shell` return within 4 seconds, as the [draft requirement](../../../../../requirements/command-line-tool/workload-commands/interrupted-start.yaml) asks. `run` waits longer for the answer, because it has to [delete what it created](../../../../../requirements/command-line-tool/workload-commands/run-command/run-interrupted-start.yaml).

A `SIGHUP` isn't a signal to pass on. The command line ends, and the server notices that it's gone.

## One subscription for each command

Each command takes signals from `Interrupts` of `internal/platform/osdrivers/signals`, which has room for a first and a second one. It subscribes before its first request to the server. From that request on, it reads only that channel, and a signal doesn't cancel a request that creates a workload or a command.

`cmd/afakt-next` also cancels the context at the first signal, with `signal.NotifyContext`. That's enough for `list`. For these commands it isn't, because it drops every later signal, so a second Ctrl-C can't arrive.

**On Windows,** a Ctrl-C arrives as an interrupt, and a closing console as `SIGTERM`. Passing that on would end the command of an `exec` whose window somebody closed. The command line there counts a `SIGTERM` as a terminal that's gone.

## The timer for `KILL`

The command line says how long, and a program beside the workload keeps the time. A laptop can sleep or lose its network right after the first Ctrl-C.

| Command | Who keeps the time | How long |
| --- | --- | --- |
| `run` | The supervisor, as part of the stop | `terminationGrace`, 10 s without one |
| `exec` without `-it` | The guest, as part of the signal | `killAfter`, `3s` |
| A disconnect of `run` | The supervisor, after the server's 30 s | `terminationGrace` |

`run` has to end within 15 seconds of the first Ctrl-C, as [`run-interrupt`](../../../../../requirements/command-line-tool/workload-commands/run-command/run-interrupt.yaml) says. The grace period takes 10 of them.

## Changes to the API

Main's API doesn't have these yet, although its use case that creates a workload takes a request key. All names of fields follow [`naming-004`](../../../../../rules/engineering/naming.yaml#naming-004).

| Where | Field | Meaning |
| --- | --- | --- |
| The body of a stop, `WorkloadStopRequest` | `signal`: `INT`, `TERM`, or `HUP` | The signal that the stop begins with. Without it, `TERM`, as today |
| The same body | `terminationGrace`, which exists | A later stop with a shorter time now shortens it |
| The server's route for a signal to a command | `signal`, and `killAfter`, from `0s` to `60s` | Send the signal, and `KILL` after that time. Without `killAfter`, no `KILL` follows |
| The guest's `POST /v1/tasks/{id}/signal` | `kill_after_ms` | The same, on the way to the guest |
| The server's answer to `attach` | `tty` and `stdin`, named as in the [spec](../../engineering/architecture/workloads/spec/fields.md#fields-of-a-container) | Whether the command or main process has a terminal, and whether it takes input |
| The requests that create a workload and a command | The header `Idempotency-Key` | A repeat with the same key [returns the first result](../../engineering/architecture/08-crosscutting-concepts.md#idempotency-and-concurrency), so a lost answer doesn't lose the ID |

A stop with a `signal` is the smallest change for `run`. Today, a stop already has a time, and the supervisor already sends `TERM` and then `KILL`. Along that path, the new field goes from the stop through the answer to the worker's report to the supervisor, which signals the guest. An `INT` needs nothing new in the guest, which gives it to the whole process group of a container's main process.

Another way is a signal call for the main process and a stop 10 seconds later. It makes two calls, and needs somebody to keep the time between them.

## A stop can arrive too late

The worker learns of a stop in the answer to its report. The server waits up to 10 seconds before it answers a report, and answers at once when something changes. But the worker starts its next report [at the soonest 10 seconds after the last one began](https://github.com/tbhb-dev/afakt/blob/d4338b98636508aa9c4d6e228c58b06e9cae45a8/internal/modules/workloads/internal/app/worker_reporter.go). After a quick answer, such as one with a new reservation, the worker waits out the rest of that time. A Ctrl-C then waits, and the `run` of step 5 can take up to 20 seconds. This comes from reading the code. No trial ran it.

Step 4 lets a worker send its next report at once when the answer to an accepted report has a higher control number. An answer without anything new still gets the wait.

A worker that has lost its connection to the server doesn't get the stop at all. `run` then waits, and a second Ctrl-C ends the wait.
