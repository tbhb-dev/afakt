---
type: RFC Page
title: Parts kept and removed
description: Each timer, goroutine, and state of the command line, the server, and the guest, with the case that needs it, and what goes.
x-afakt-id: 01mawqpb0dfg8bctxpj1ggpm9h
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
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T06:50:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T02:35:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T03:30:00Z"
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T19:50:00Z"
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T20:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Parts kept and removed

The command line and the server are two programs. Each has its own parts. Existing names come from the remaining local code in `internal/modules/workloads/internal/app`, and from the old tree in `internal/app/workload` where the new tree no longer has them. `startGrace` and `exitWait` are new names in this RFC. [Commands](commands.md#packages) says where the parts go.

## Command line

| Part | The case that needs it |
| --- | --- |
| The subscription to signals, with room for two | A second signal means more than the first |
| The goroutine that copies the input | Standard input can block without end, and the loop must still take a signal |
| `endDue`, 0.1 s, and the check for a waiting signal | Ctrl-C also ends the program before `exec` in a pipe, and the signal must count before the end of the input |
| `stopped` in the input reader | After a signal or a lost connection, no input goes |
| The goroutine that sends the signal | The request must not hold up a second signal |
| The wait for the end after a signal, 4 s for `exec` | A server or guest that doesn't answer must not keep the person waiting |
| `startGrace`, 2 s | An interrupted start can go on, and the person pressed Ctrl-C only once |
| The wait for the server after a second signal, 2 s | A server that never answers mustn't keep the person waiting |
| The key of a request that creates a workload or a command | A lost answer mustn't make a second one, and the command line needs the ID |
| The key watch for Ctrl-P Ctrl-Q | The leave keys can arrive in more than one read |
| The queue of writes to the stream, 1,024 reads | The leave keys must work while the command takes no input |
| `exitWait`, 0.25 s | A shell that ends right before the person leaves still gives its status |
| The restore that waits for the reader | The reader must stop first, or it takes the person's next keys |
| The wait for a resize, at most 500 ms | A send can block while nothing takes it, and the terminal still has to come back |
| The recover and the panic | The terminal gets its mode back after a panic |
| The position, and the 30 s to connect again | A short break mustn't lose output or end a command |

## Server

| Part | The case that needs it |
| --- | --- |
| The command's ID and record, made before the start | The audit record comes first, and a signal before the stream needs an ID |
| One stream to the guest for each command | More than one person can watch, and the guest allows only three extra streams |
| One writer for each command | Two people's keys would mix in a shell |
| The wait of 60 s for a silent guest | `exec` and `shell` must fail in place of waiting without end |
| The 30 s for the client of a foreground `run`, with a `Ping` every 10 s | A short break of the network doesn't stop the command, and a client that vanished does |
| The mark of a stop, with its time | The worker can be away when somebody presses Ctrl-C |
| A short wait for the main process's end before it sends a 137 | The command can end before the server hears why |

## Supervisor and guest

| Part | The case that needs it |
| --- | --- |
| The supervisor's timer for `terminationGrace` | A command that ignores the stop's signal |
| The guest's timer for `killAfter` | A command that ignores Ctrl-C, when the client has gone to sleep |

## Removed, and why nothing needs it

| Part | Why nothing needs it |
| --- | --- |
| `Local.Enter` and `enter` | The server knows from its records whether a workload takes commands, and refuses the request if it doesn't |
| The life pipe from the command line to the supervisor | The command line doesn't start the supervisor. The server counts the 30 s. The worker's own pipe to its supervisor is another thing |
| `Local.Exited` and the poll of the main process's exit record in `whyKilled` | The command line can't read that record. The main process's end comes to the server through the supervisor and worker, and a command's end comes through the workload proxy. The server sends the reason with the command's end |
| `interruptGrace` in the command line | The guest keeps the time |
| `killTimer` and `killed` of `mainWait` | The stop has the time, and the server records that it came from a stop |
| The `KILL` after the leave keys (gone from the new tree with `killUnreachable`, still in `internal/app/workload`) | Whoever leaves a shell doesn't end it. In `workload_shell.go`, `killWait` now only bounds the wait for the last resize on restore |
| `errTerminalRead` against `errLeft` | Both leave, so nothing tells them apart |
| The `KILL` after a failed write to the shell (gone from the new tree, still in `internal/app/workload`) | A failed write is a lost connection, and the command line connects again |
| `running`, from `context.WithoutCancel` for the guest's stream | The command doesn't depend on the client's stream |
| The scripts for `create --repo` (`sendRepository` and `killFailedCopy` remain only in `internal/app/workload`) | The guest fills the workspace before the first container starts |
| `Attached.Close` (`AttendHeadless` and `removeLimit` remain only in `internal/app/workload`) | A launch goes through the server, and no program attends it over a pipe. What's left goes with the switch |
