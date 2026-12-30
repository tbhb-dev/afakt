---
type: RFC Page
title: Behaviors
description: What a person or a program can do with the workload commands, and what must hold afterward.
x-afakt-id: 01mawqpay4f0grj9q3ngrqdexf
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
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Behaviors

Each row says what a person or a program does, and what must hold afterward. Its sources are manual pages, requirements, fault pages, and tests. A test marked with a step comes with that step of [the order of work](steps.md). Main has the others.

| # | Who does what | What must hold afterward | Sources |
| --- | --- | --- | --- |
| `B1` | A person runs `run` without `-t` | afakt copies the output, and the exit status comes back. A 137 that afakt didn't cause gets advice about memory. `--rm` deletes the workload after a finished wait, and a failed deletion gives 125. | [run](../../../manual/reference/commands/afakt/afakt-workload-run.1.md), requirement `memory-used-up-message`, `TestWait`, `TestRunCleanupAfterKilled`, `TestLocalRun` |
| `B2` | One or two Ctrl-C or `SIGTERM` signals to `run` | While the images download or the guest boots, the first signal stops `run`, which deletes the workload with or without `--rm`. After that, the first signal goes to the command, and `run` keeps waiting. A `KILL` follows 10 s later, which on main only a `SIGTERM` sets (step 5). A second signal stops the wait without a `KILL`, with status 2. | [run](../../../manual/reference/commands/afakt/afakt-workload-run.1.md), [`run-client-disconnects`](../../engineering/faults/run-client-disconnects.md), requirement `run-interrupt`, `TestRunInterruptedBoot`, `TestWait`, `TestWaitKill`, `TestRunRestoresTerminal/second_signal` |
| `B3` | `run -i` or `exec -i` with a pipe | The input passes through. Its end closes the command's input 0.1 s later, unless a signal came first. A read error ends the command with `KILL`, and the message says that afakt cut the input. After a signal, no more input goes, not even its end. | [`command-input-cut`](../../engineering/faults/command-input-cut.md), `TestRunInput`, `TestInputEnd`, `TestExecInput` |
| `B4` | `run -it` | Raw mode lasts from the start to the end. Ctrl-C is a key, and so is Ctrl-P Ctrl-Q. The size follows the window. A failed read of the terminal returns `stopped waiting…` without a signal. afakt restores the terminal after every end, a panic in afakt included. If afakt ends first, the supervisor sends the command `HUP`, and `KILL` 10 s later if it still runs. | [run](../../../manual/reference/commands/afakt/afakt-workload-run.1.md), requirement `terminal-in-workload`, `TestRunTerminal`, `TestRunRestoresTerminal`, `TestRunSizes` |
| `B5` | `exec` | The command runs in `/workspace`. Without standard input, it gets an empty input. A silent workload gets 60 s, in `shell` too, then `no command was started`. If afakt ends or its terminal closes, the command goes on. | [exec](../../../manual/reference/commands/afakt/afakt-workload-exec.1.md), requirement `exec-no-answer`, [`guest-stops-answering`](../../engineering/faults/guest-stops-answering.md), `TestStartsInWorkspace`, `TestSilentWorkload` |
| `B6` | One or two Ctrl-C or `SIGTERM` signals to `exec` | The signal goes to the command, and a `KILL` follows after 3 s, with up to 1 s for the end. A second signal sends `KILL` at once. Status 2, with `ended`, `killed`, or `may still be running`. | [exec](../../../manual/reference/commands/afakt/afakt-workload-exec.1.md), [`client-disconnects`](../../engineering/faults/client-disconnects.md), [`run-output-blocked`](../../engineering/faults/run-output-blocked.md), `TestExecInterrupt` |
| `B7` | A signal before the command has started, in `exec` or `shell` | `stopped waiting: the command may have run in the workload`. The canceled start gets 2 s to end. If the command started all the same, afakt sends it `KILL` and waits at most 1 s. Another signal ends either wait. A signal during `Enter` gives `no command was started`, also when `Enter` hangs. | [exec](../../../manual/reference/commands/afakt/afakt-workload-exec.1.md), [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), [`client-disconnects`](../../engineering/faults/client-disconnects.md), `TestInterruptedBeforeStart`, `TestExecInterruptedDuringStart`, `TestInterruptedDuringKill`, `TestBeginEndsAtOnce` (step 4), `TestBeginStuckStart` (step 4), `TestShellInterruptedDuringStart` |
| `B8` | `shell` | A login shell with the person's `TERM` and window size, in `/workspace`. Raw mode starts once the shell runs, and resizes follow. If raw mode fails, the shell gets `KILL`. A known exit status stands, even after a failed write of input. Whatever ends the shell, a panic included, the person's terminal gets its mode back. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), requirements `shell-resize` and `shell-restores-terminal`, `TestShellKeepsStatusAfterInputError`, `TestShellKilledWithoutTerminal`, `TestShellRestoresTerminal`, `TestShellResize`, `TestShellRestoresTerminalAfterPanic` |
| `B9` | Ctrl-P Ctrl-Q in a shell | `shell` returns within a second, also when nobody takes the shell's output. An exit that arrives within 0.25 s counts first, so a shell that has ended keeps its status. Otherwise afakt sends `KILL`, waits up to 0.5 s for the answer, and says `killed` or `may still be running`. After a large paste into a shell that hangs, `shell` may not see the keys. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), [`supervisor-hangs`](../../engineering/faults/supervisor-hangs.md), `TestLeaveKeys`, `TestKillWithin` (step 4), `TestShellStalledOutput` (step 4), `TestShellLeave`, `TestShellLeaveAfterEnd` |
| `B10` | `SIGTERM` or `SIGINT` to afakt during an open shell | afakt leaves the shell as the leave keys do, and an exit that arrives within 0.25 s counts first. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), `TestShellSignaled` (step 4), `TestShellRestoresTerminal/canceled` and `TestShellRestoresTerminal/killed` |
| `B11` | `exec` or `shell` ends with 137 | afakt checks the main process's exit record every 20 ms, for up to 1 s. If the main process ended, the message says so. Otherwise `exec` adds advice about memory, with a hint to read `dmesg`. | [`main-process-ends-first`](../../engineering/faults/main-process-ends-first.md), `TestWhyKilled`, `TestWhyKilledFallback` |
| `B12` | `create --repo` | The bundle contains the checked-out commit with its history and nothing more, and a message comes before the launch. The bundle unpacks in `/workspace` within 5 minutes. After any failure, afakt deletes the workload with a context that nothing cancels, and doesn't print the new workload. A read error ends the unpacking command with `KILL`, and the end of the input never goes. | [`repository-copy-fails`](../../engineering/faults/repository-copy-fails.md), control [`only-the-checked-out-commit`](../../engineering/security/controls/only-the-checked-out-commit.md), `TestSendRepositoryLimit`, `TestCreateRepository`, the copy test of `gitbundle` |
| `B13` | A worker starts an agent | `claude -p` runs as the main process and reads the prompt from its input, with its output capped. The removal gets 30 s after the context ends, and the life pipe closes last. | [`agent-result-incomplete`](../../engineering/faults/agent-result-incomplete.md), the `TestAgent` tests, `TestAttachedCleanup` |
| `B14` | The terminal of an open shell closes, or a read of it fails | The shell and what runs in it go on. `shell` says `may still be running`, and afakt doesn't send `KILL`, not even if a `SIGTERM` follows. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), `TestShellTerminalReadFails` (step 4), `TestShellStalledOutput` (step 4), `TestPollClosed` (step 4), `TestShellLosesTerminal`, the end-to-end case `lose-terminal` |

## Requirements

These requirements say what the behaviors promise to a person. `run-interrupt` had approval before this design, and the others are drafts. The last column has the last step that changes code behind the requirement. That step's pull request checks the requirement and sets its status. `Main` means that the steps leave that code alone.

| Behavior | Requirement | Ready with |
| --- | --- | --- |
| `B2` | `run-interrupted-start` | Main |
| `B2` | `run-interrupt` | Step 5 |
| `B3` | `unreadable-input` | Main |
| `B4` | `run-resize` | Main |
| `B4` | `run-restores-terminal` | Step 5 |
| `B5` | `commands-in-workspace` | Main |
| `B5` | `shell-no-answer` | Main |
| `B6` | `exec-second-interrupt` | Main |
| `B7` | `interrupted-start` | Step 4 |
| `B8` | `open-shell` | Step 3 |
| `B8` | `shell-exit-status` | Step 4 |
| `B9`, `B10` | `leave-shell` | Step 4 |
| `B9`, `B10` | `leave-ends-shell` | Step 4 |
| `B11` | `main-command-ended` | Step 2 |
| `B12` | `failed-repository-copy` | Step 4 |
| `B14` | `closed-terminal` | Step 4 |

One draft constraint comes with them, `linux-closed-terminal-read`: on Linux, a read of a closed terminal can fail with `EIO`. `B14` follows from it.

The design doesn't need other records:

- **Needs and systems:** the requirements belong to systems that main has, and come from its needs.
- **Faults:** the fault pages in the table of behaviors cover what can fail.
- **Alarms:** each failure ends the command in front of the person, who sees it at once.
