---
type: RFC Page
title: Parts kept and removed
description: Each goroutine, timer, channel, state and check of app/workload after the change, with the caller or case that needs it, and what goes.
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
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Parts kept and removed

## Kept, with who needs each one

| Part | In | The caller or case that needs it |
| --- | --- | --- |
| `async` | `exec.go` | Waiting beside a signal for a call that can hang: `Enter`, a start, or a `KILL` to a silent supervisor |
| The select on `ctx.Done()` | `enter` | `Enter` can block on a configured pipe before it looks at the context. `TestInterruptedBeforeStart`, for an `Enter` that hangs |
| The one read of `ctx.Err()` | `enter` | A signal that came while `Enter` answered still counts. `TestInterruptedBeforeStart`, for an `Enter` that answers |
| `running`, from `WithCancel(WithoutCancel(ctx))` | `execute` | A signal goes to the guest instead of dropping the stream. The cancel is the one `begin` calls for the first signal |
| The goroutine for `Wait`, and `done` | `follow` | `follow` and `interrupt` both watch the end |
| `endDue`, and the check of `len(signals) == 0` | `follow` | Ctrl-C also ends the program before `exec` in a pipe, and its signal must count before the end of the input. `TestInputEnd` |
| The `KILL` after a read error | `follow` | The command mustn't take a part of its input for the whole. Fault page `command-input-cut` |
| `started` and the two selects | `begin` | A signal cancels a start that can hang, and a second one ends the wait. `TestExecInterruptedDuringStart`, `TestInterruptedDuringKill` |
| `time.After(startGrace)` | `begin` | A start can go on after its cancel, and the person has pressed Ctrl-C only once. `TestBeginStuckStart` |
| `killWithin(killGrace)` | `begin` | `Start` can succeed right before the cancel. The fault page `client-disconnects` promises 1 s |
| `time.After(limit)`, and the case for a signal | `killWithin` | A silent supervisor mustn't keep the person waiting, and a second signal ends the wait. `TestKillWithin` |
| `stopped`, an `atomic.Bool` | `inputReader` | The loop sets it after a signal, and the goroutine that copies reads it. After a signal, no input goes |
| The goroutine that copies the input | `passInput` | Standard input can block without end, and the loop must still take a signal |
| The goroutine for `Close` | `inputReader.end` | `Close` sends the end of the input over the stream, and a send waits while the command doesn't read. A signal mustn't wait for it |
| The goroutine that sends the signal | `interrupt` | The send mustn't delay a second signal |
| The grace timer and the end timer | `interrupt` | `B6`: `KILL` after 3 s, then up to 1 s for the end, or no wait after a second signal |
| The stream's context, from `WithCancel(WithoutCancel(caller))` | `interact` | The stream of the shell ends when `interact` ends it. A signal arrives on the channel |
| `waiting`, and `input` set to nil | `converse` | The first cause counts, and an end of the input that waits beside a signal counts before it. The loop then waits only for the exit or its limit. `TestShellSignaled`, `TestShellStalledOutput` |
| `late`, from `time.After(exitWait)` | `converse` | `Wait` can't return while nobody takes the shell's output. `TestShellStalledOutput` |
| `cut` | `converse` | The cause waits for the exit, and a known status comes back. `TestShellKeepsStatusAfterInputError`, `TestShellLeaveAfterEnd` |
| `cancel()` after each cause | `converse` | A shell's `Wait` can wait for its client until the stream ends. Without it, `TestShellKeepsStatusAfterInputError` deadlocks |
| The case for the terminal | `afterCut` | A closed terminal leaves the shell running. `B14` |
| `killWithin(killWait)` | `afterCut` | The `KILL` after the leave keys or a signal gets 0.5 s for its answer. `B9`. `TestShellLeave/silent_workload` took from 0.50 s to 0.57 s in a trial |
| The goroutine, its recover, and the panic in `get` | `waitAsync` | A panic in `Wait` must reach the caller, whose deferred restore then runs. `TestShellRestoresTerminalAfterPanic` |
| A context of its own, and the wait for `reading` | `console` | The reader must stop before the restore, or it takes the person's next keys |
| `ended`, with room for one | `console` | The input reports its end once, without blocking the reader |
| The goroutines for reading and sizing | `console` | Keys and sizes flow beside the loop |
| `sizing`, with `time.After(killWait)` | `console` | A resize can wait as long as a program doesn't read its input, and in `run` the stream is still open. `TestShellResize`, `TestRunRestoresTerminal/second_signal` |
| The loop on `ctx.Err()` | `followSize` | A change can wait beside the end of the context |
| The goroutine for writes, and its queue of 1024 | `copyInput` | The leave keys must work while the shell takes no input |
| The loops on `ctx.Err()` | `copyInput`, `writeInput` | The restore ends both |
| The goroutine of `mainWait.run`, and `started` | `wait`, `mainWait.run` | The start of `run` can wait for a guest that never answers |
| The recover and the panic | `mainWait.run`, `mainWait.finish` | The terminal gets its mode back after a panic. `TestRunRestoresTerminal/panic` |
| `interrupted` | `mainWait` | The second signal stops the wait. `B2` |
| The goroutines that send a signal and `KILL` | `mainWait.signal`, `wait` | Neither send may delay a second signal, and `Attached.Signal` can wait for the start |
| `killDue` and `killed` | `mainWait` | The first signal sets a `KILL` for 10 s later, and `killed` keeps the advice about memory away. `TestWaitKill` |
| `endDue`, and the check of `len(signals) == 0` | `wait`, `mainWait.onInputErr` | As in `exec`. `B3` |
| The `KILL` | `mainWait.openKeyboard` | Without its terminal, the program would wait for keys without end |
| The branch for the terminal | `mainWait.onInputErr` | A terminal that's gone returns `stopped waiting` and leaves the end to the supervisor |
| The limit of 5 minutes | `sendRepository` | A copy to a guest that stops answering ends after 5 minutes. `TestSendRepositoryLimit` |
| `KILL`, cancel, and `Wait` after a failed read of the bundle | `sendRepository` | Deleting the workload can fail, and the script mustn't wait for input without end |
| `failed` | `shellInput` | A failed write is the script's to explain, and a failed read alone cuts the copy |
| A context that nothing cancels | `killFailedCopy` | afakt deletes the workload after a canceled copy too. `B12` |
| The limit of 30 s for the removal | `AttendHeadless` | A supervisor can hang after the worker's context ended. `TestAttachedCleanup` |
| A poll every 20 ms, for up to 1 s | `whyKilled` | The exit record can arrive after the status. `TestWhyKilled` |
| The goroutine and its two channels | `Interrupts` | A first and a second signal fit before anyone reads, and the stop waits until the goroutine has ended. `TestSignals`, `TestInterruptsStop` |

## Removed, and why nothing needs it

| Part | Step | Why nothing needs it |
| --- | --- | --- |
| `workspaceGuest` | 1 | A wrapper that set one field. `exec` and `shell` set the folder themselves |
| `await` | 1 | `enter` does the same in fewer lines |
| The status parameter of `whyKilled` | 1 | Both callers check the status first |
| `passBundle`, `stopRepositoryCopy`, and the close in a goroutine | 1 | A dropped stream never ends the guest's input. `KILL`, cancel, and `Wait` in sequence cover a failed deletion |
| The guard for a nil guest | 1 | `Launch` never returns a nil guest without an error |
| `guestSignal` | 2 | The driver turns each host signal into a `workload.Signal` |
| `syscall.SIGKILL` in `killed.go`, and `command.go` in `app/workload` | 2 | Both are values of the domain now |
| `terminalFD int`, the assertion to `*os.File`, and `Fd()` | 3 | The terminal takes the reader and checks it itself |
| `ended` and `canceled`, the check of `ctx.Err()`, and the `KILL` without a limit, in `begin` | 4 | After `Enter`, the channel alone counts, and `killWithin` sets the limit |
| `killUnreachable` | 4 | It worked out from two contexts what the case of the loop already knows |
| The callback and `sync.OnceValue` of `console` | 4 | A channel replaces the callback, and the one deferred call of `interact` restores once |
| `time.AfterFunc` and the atomic `killed` | 5 | The loop alone reads and sets the timer and the flag |

## Tests that change in step 4

- **`TestFailedByContext` goes,** and so do the context events of `TestExecInterruptedDuringStart`. Both imitated a signal that also ended the context, and after `Enter` no signal does.
- **`TestKillUnreachableWait` becomes `TestKillWithin`.**
- **`TestConsoleRestoresAfterEnd`** checks one restore, and an input that didn't report anything.
- **The scenarios `canceled` and `killed` of `TestShellRestoresTerminal`** send a signal instead of canceling the context. A test's deadline no longer ends a shell that's stuck.
- **New:** `TestBeginEndsAtOnce`, `TestBeginStuckStart`, `TestShellSignaled`, `TestShellStalledOutput`, and `TestShellTerminalReadFails`.
- **Unchanged, byte for byte:** `TestShellLeaveAfterEnd`, `TestShellKeepsStatusAfterInputError` with its fake `deafShell`, and `TestShellLosesTerminal`.
