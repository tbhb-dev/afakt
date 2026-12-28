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
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T06:50:00Z"
tags: [workloads, signals]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload commands

## Summary

1. **A signal counts in one way at a time.** Until afakt has found the workload, the end of the context stops the wait. From then on, afakt reads only the channel of signals.
2. **`exec` and `shell` start a command, and wait for its end once it runs.** After a signal, the wait for a canceled start and the wait for the answer to a `KILL` each get a time limit.
3. **`shell` has one loop.** It takes the shell's end, a failed write, the leave keys, a signal, and a terminal that's gone. The first of them decides what happens. If nobody takes the output, `shell` still ends. A terminal that's gone doesn't end the shell, and afakt doesn't send `KILL` then. A failed read of the terminal counts as a terminal that's gone, whatever its error, because on Linux a closed terminal sometimes fails the read with `EIO` instead of ending it.
4. **No file of `app/workload` imports `os` or `syscall`.** The driver turns each host signal into a `workload.Signal`, and the terminal takes the reader. A lint rule keeps it that way.

## Problem

`internal/app/workload` holds the use cases behind `afakt workload exec`, `shell` and `run`. Its tests pass. Even so, it takes each signal in two ways, and guards against cases that can't arise.

- **A signal arrives twice.** `signal.NotifyContext` ends the context, and the same signal waits in the channel. `begin` and `await` watch both, and their comments explain in which order the two can arrive. `begin` is a loop with three flags.
- **A wait can last without a limit.** After a signal during a start, `begin` waits for the start to end, and then for the answer to its `KILL`, until a second signal comes. After the leave keys, `shell` waits until somebody takes the rest of the shell's output.
- **`shell` works out from two contexts why it ended.** `killUnreachable` reads the causes of the caller's context and of the shell's own. `console` reports a failed input through a callback, and restores the terminal through a `sync.OnceValue`.
- **Host types run through every signature.** Each use case takes `<-chan os.Signal`, `guestSignal` maps `syscall.SIGTERM` to a guest signal, 137 comes from `syscall.SIGKILL`, and `Shell` takes an `*os.File` for its descriptor. Code for one host system belongs in that system's driver.
- **Some parts have no caller that needs them.** `run` sends its `KILL` through `time.AfterFunc` and records it in an atomic flag. Before step 1, `workspaceGuest` set one field, and the repository copy ran in a goroutine of its own, with a function of its own to stop it.

## Proposal

- [Behaviors](behaviors.md) lists what a person or a program can do, and what must hold afterward. Step 5 changes `B2`, and otherwise each step keeps every one of them true. The page also lists the requirements.
- [Signals](signals.md) describes the subscription for each call and the relay in the driver.
- [Commands](commands.md) describes `exec`, `shell`, `run` and `create --repo`, and the values that move to `internal/domain/workload`.
- [Parts kept and removed](parts.md) gives a line to each goroutine, timer, channel, state and check: the caller or case that needs it, or the reason that nothing does.
- [Alternatives and rulings](alternatives.md) gives the options set aside, with the reason for each, and the operator's rulings that bind the design.

The design builds on the `Service` of `app/workload`, which subscribes to signals once for each call.

## What changes

A trial built the five pull requests below, and each adds fewer than 400 lines of code. [The order of work](steps.md) lists their files and their sizes, and says what the trial ran. Each step needs the one before it. Main has step 1 and the `Service`. Step 2 is next.

1. **What goes:** `workspaceGuest`, `await`, the repository copy's goroutine, and a parameter of `whyKilled`.
2. **Domain values and signals:** `workload.Signal` in every signature, the relay in `driver/signals`, and `CheckCommand` and 137 in `domain/workload`.
3. **The terminal and the lint rule:** the terminal takes the reader, and `depguard` denies `os` and `syscall` in `app/workload`.
4. **`exec` and `shell`:** `begin`, `killWithin`, and the shell's loop, with the time limits.
5. **`run`:** a case of its loop sends the `KILL` 10 s after the first signal, also after a Ctrl-C.

On Linux, every step passed `af pr check` by itself. The end-to-end tests with a real guest, `lose-terminal` among them, passed at step 5.

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | Is the order of work right? Step 1 and the `Service` that step 2 needs are on main | Yes. Steps 2 to 5 follow, one at a time |
| 2 | Does a signal before the subscription need a test? [Signals](signals.md#a-signal-before-the-subscription) describes the order that could lose it | No. The next Ctrl-C still goes to the command, and a test would need a hook into `os/signal` |
