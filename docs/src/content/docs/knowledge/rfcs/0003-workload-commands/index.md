---
type: RFC
title: Workload commands
description: Lets exec, shell and run take each signal in one way, and keeps the host's packages out of app/workload.
x-afakt-id: 01mawqpaxqesrbfmf5v9pvr4ka
x-afakt-label: RFC-0003
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-27T21:49:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      at: "2026-12-27T21:49:00Z"
tags: [workloads, signals]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload commands

## Summary

1. **A signal counts in one way at a time.** Until afakt has found the workload, the end of the context stops the wait. From then on, afakt reads only the channel of signals.
2. **`exec` and `shell` start a command, and wait for its end once it runs.** A `KILL` that nobody waits for gets a time limit.
3. **`shell` has one loop.** It takes the shell's end, a failed write, the leave keys, a signal, and a terminal that's gone. A terminal that's gone doesn't end the shell, and afakt doesn't send `KILL` then. A failed read of the terminal counts as a terminal that's gone, whatever its error, because on Linux a closed terminal sometimes fails the read with `EIO` instead of ending it.
4. **No file of `app/workload` imports `os` or `syscall`.** The driver turns each host signal into a `workload.Signal`, and the terminal takes the reader. A lint rule keeps it that way.

## Problem

`internal/app/workload` holds the use cases behind `afakt workload exec`, `shell` and `run`. Its tests pass. Even so, it takes each signal in two ways, and guards against cases that can't arise.

- **A signal arrives twice.** `signal.NotifyContext` ends the context, and the same signal waits in the channel. `begin` and `await` watch both, and their comments explain in which order the two can arrive. `begin` is a loop with three flags.
- **A `KILL` can wait without a limit.** After a signal during a start that succeeds, `begin` sends `KILL` and waits for the answer until a second signal comes.
- **`shell` works out from two contexts why it ended.** `killUnreachable` reads the causes of the caller's context and of the shell's own. `console` restores the terminal through a callback and a `sync.OnceValue`.
- **Host types run through every signature.** Each use case takes `<-chan os.Signal`, `guestSignal` maps `syscall.SIGTERM` to a guest signal, 137 comes from `syscall.SIGKILL`, and `Shell` takes an `*os.File` for its descriptor. Code for one host system belongs in that system's driver.
- **Some parts have no caller that needs them.** `workspaceGuest` sets one field. `run` cancels its `KILL` through `time.AfterFunc` and an atomic flag. The repository copy runs in a goroutine of its own, with a function of its own to stop it.

## Proposal

- [Behaviors](behaviors.md) lists what a person or a program can do, and what must hold afterward. Each step keeps every one of them true.
- [Signals](signals.md) describes the subscription for each call and the relay in the driver.
- [Commands](commands.md) describes `exec`, `shell`, `run` and `create --repo`, and the values that move to `internal/domain/workload`.
- [Parts kept and removed](parts.md) gives a line to each goroutine, timer, channel, state and check: the caller or case that needs it, or the reason that nothing does.
- [Alternatives and rulings](alternatives.md) gives the options set aside, with the reason for each, and the operator's rulings that bind the design.

The design builds on the `Service` of `app/workload`, which subscribes to signals once for each call.

## What changes

A trial built the five pull requests below, and each adds fewer than 400 lines of code. [The order of work](steps.md) lists their files and their sizes, and says what the trial ran. Each step needs the one before it. Step 2 also needs the `Service`.

1. **What goes:** `workspaceGuest`, `await`, the repository copy's goroutine, and a parameter of `whyKilled`.
2. **Domain values and signals:** `workload.Signal` in every signature, the relay in `driver/signals`, and `CheckCommand` and 137 in `domain/workload`.
3. **The terminal and the lint rule:** the terminal takes the reader, and `depguard` denies `os` and `syscall` in `app/workload`.
4. **`exec` and `shell`:** `begin`, `killWithin`, and the shell's loop.
5. **`run`:** the `KILL` after `SIGTERM` becomes a case of its loop.

On Linux, every step passed `af pr check` by itself. The end-to-end tests with a real guest, `lose-terminal` among them, passed at step 5.

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | Is the order of work right? Step 2 needs the `Service` in `app/workload`, which main doesn't have yet | Yes. Step 1 can land now, and steps 2 to 5 follow the `Service` |
| 2 | Does a signal before the subscription need a test? [Signals](signals.md#a-signal-before-the-subscription) describes the order that could lose it | No. The next Ctrl-C still goes to the command, and a test would need a hook into `os/signal` |
