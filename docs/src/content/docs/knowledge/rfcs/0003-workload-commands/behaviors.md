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
| `B1` | A person runs `run` without `-t` | afakt copies the output, and the exit status comes back. A 137 that afakt didn't cause gets advice about memory. `--rm` deletes the workload after a finished wait. | [run](../../../manual/reference/commands/afakt/afakt-workload-run.1.md), requirement `memory-used-up-message`, `TestWait`, `TestRunCleanupAfterKilled`, `TestLocalRun` |
| `B2` | One or two Ctrl-C or `SIGTERM` signals to `run` | The first signal goes to the command, and `run` keeps waiting. `SIGTERM` also sets a `KILL` for 10 s later. A second signal stops the wait without a `KILL`, with status 2. | [run](../../../manual/reference/commands/afakt/afakt-workload-run.1.md), [`run-client-disconnects`](../../engineering/faults/run-client-disconnects.md), `TestWait`, `TestWaitKill`, `TestRunRestoresTerminal/second_signal` |
| `B3` | `run -i` or `exec -i` with a pipe | The input passes through. Its end closes the command's input 0.1 s later, unless a signal came first. A read error ends the command with `KILL`, and the message says that afakt cut the input. After a signal, no more input goes, not even its end. | [`command-input-cut`](../../engineering/faults/command-input-cut.md), `TestRunInput`, `TestInputEnd`, `TestExecInput` |
| `B4` | `run -it` | Raw mode lasts from the start to the end, and Ctrl-C is a key. The size follows the window. A failed read of the terminal returns `stopped waiting…` without a signal. afakt restores the terminal after every end, a panic in afakt included. | [run](../../../manual/reference/commands/afakt/afakt-workload-run.1.md), requirement `terminal-in-workload`, `TestRunRestoresTerminal`, `TestRunSizes` |
| `B5` | `exec` | The command runs in `/workspace`. Without standard input, it gets an empty input. A silent workload gets 60 s, then `no command was started`. | [exec](../../../manual/reference/commands/afakt/afakt-workload-exec.1.md), requirement `exec-no-answer`, [`guest-stops-answering`](../../engineering/faults/guest-stops-answering.md), `TestStartsInWorkspace`, `TestSilentWorkload` |
| `B6` | One or two Ctrl-C or `SIGTERM` signals to `exec` | The signal goes to the command, and a `KILL` follows after 3 s, with up to 1 s for the end. A second signal sends `KILL` at once. Status 2, with `ended`, `killed`, or `may still be running`. | [exec](../../../manual/reference/commands/afakt/afakt-workload-exec.1.md), [`client-disconnects`](../../engineering/faults/client-disconnects.md), [`run-output-blocked`](../../engineering/faults/run-output-blocked.md), `TestExecInterrupt`, `TestInterruptedDuringKill` |
| `B7` | A signal before the command has started, in `exec` or `shell` | `stopped waiting: the command may have run in the workload`. If the command started all the same, afakt sends it `KILL` and waits at most 1 s, or until another signal. A signal during `Enter` gives `no command was started`, also when `Enter` hangs. | [exec](../../../manual/reference/commands/afakt/afakt-workload-exec.1.md), [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), [`client-disconnects`](../../engineering/faults/client-disconnects.md), `TestInterruptedBeforeStart` (step 1), `TestExecInterruptedDuringStart`, `TestBeginEndsAtOnce` (step 4), `TestShellInterruptedDuringStart` |
| `B8` | `shell` | A login shell with the person's `TERM` and window size, in `/workspace`. Raw mode starts once the shell runs, and resizes follow. A known exit status stands, even after a failed write of input. Whatever ends the shell, a panic included, the person's terminal gets its mode back. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), requirements `shell-resize` and `shell-restores-terminal`, `TestShellKeepsStatusAfterInputError`, `TestShellRestoresTerminal`, `TestShellResize`, `TestShellRestoresTerminalAfterPanic` |
| `B9` | Ctrl-P Ctrl-Q in a shell | `shell` returns within a second. It sends `KILL`, waits up to 0.5 s for the answer, and says `killed` or `may still be running`. A shell that has ended keeps its status. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), [`supervisor-hangs`](../../engineering/faults/supervisor-hangs.md), `TestLeaveKeys`, `TestKillWithin` (step 4), `TestShellLeave`, `TestShellLeaveAfterEnd` |
| `B10` | `SIGTERM` or `SIGINT` to afakt during an open shell | afakt leaves the shell as the leave keys do. An exit that the workload has already sent counts first. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), `TestShellSignaled` (step 4), `TestShellRestoresTerminal/canceled` and `TestShellRestoresTerminal/killed` |
| `B11` | `exec` or `shell` ends with 137 | afakt checks the main process's exit record every 20 ms, for up to 1 s. If the main process ended, the message says so. Otherwise `exec` adds advice about memory, with a hint to read `dmesg`. | [`main-process-ends-first`](../../engineering/faults/main-process-ends-first.md), `TestWhyKilled`, `TestWhyKilledFallback` |
| `B12` | `create --repo` | The bundle contains the checked-out commit and nothing more, and a message comes before the launch. The bundle unpacks in `/workspace` within 5 minutes. After any failure, afakt deletes the workload with a context that nothing cancels, and doesn't print the new workload. A read error ends the unpacking command with `KILL`, and the end of the input never goes. | [`repository-copy-fails`](../../engineering/faults/repository-copy-fails.md), control [`only-the-checked-out-commit`](../../engineering/security/controls/only-the-checked-out-commit.md), `TestSendRepositoryLimit`, `TestCreateRepository`, the copy test of `gitbundle` |
| `B13` | A worker starts an agent | `claude -p -- PROMPT` runs as the main process, with its output capped. The removal gets 30 s after the context ends, and the life pipe closes last. | [`agent-result-incomplete`](../../engineering/faults/agent-result-incomplete.md), the `TestAgent` tests, `TestAttachedCleanup` |
| `B14` | The terminal of an open shell closes, or a read of it fails | The shell and what runs in it go on. `shell` says `may still be running`, and afakt doesn't send `KILL`. | [shell](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md), `TestShellTerminalReadFails` (step 4), `TestPollClosed` (step 4), `TestShellLosesTerminal`, the end-to-end case `lose-terminal` |
