---
type: RFC Page
title: Behaviors
description: What a person or a program can do with the workload commands of a workload behind a server, and what must hold afterward.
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
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T20:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Behaviors

Each row says what a person or a program does, and what must hold afterward, for a workload behind a server. An **instance** is one boot of a workload. The command line is the `afakt` on the person's computer. A step is one of [the order of work](steps.md). Each test in the last column exists on main, where it checks the use cases as they behave today.

| # | Who does what | What must hold afterward | Sources |
| --- | --- | --- | --- |
| `B1` | A person runs `run` without `-t` | The command line prints the output that the server has for the instance, and returns the command's exit status. A 137 that nobody asked for gets advice about memory. With `--rm`, the server deletes the workload after the command ends, also if the client is gone, and a failed deletion gives 125. | [run](../../../manual/reference/commands/afakt/afakt-workload-run.1.md), requirement `memory-used-up-message`, [lifecycle](../../engineering/architecture/workloads/lifecycle.md#tests-that-have-to-pass) |
| `B2` | One or two Ctrl-C or `SIGTERM` signals to `run`. With `-it`, a Ctrl-C is a key once the command runs | Before the command starts, the first signal stops the instance and deletes the workload, with or without `--rm`. If the server hasn't answered the request that creates the workload, `run` waits for the answer first. After the start, the command gets the first signal, a Ctrl-C as `INT` and a `SIGTERM` as `TERM`, and `KILL` follows 10 s later. `run` prints the rest of the output, and returns the command's status. At a second signal, the supervisor forces the end without waiting out the 10 s. `run` waits at most 2 s for the server to take that stop, and returns 2. If the server hasn't taken it, `run` says that the workload may still be running, with its ID. Without an ID yet, it says that a workload may exist, and names `afakt workload list`. Output that nobody reads holds up neither signal. | Requirement `run-interrupt` (steps 4 and 5), `run-interrupted-start` (step 5), [before a command runs](signals.md#before-a-command-runs) |
| `B3` | `run -i` or `exec -i` with a pipe | The input passes through. Its end closes the command's input 0.1 s later, unless a signal came first. After a read error, the command line sends `KILL`, and the message says that afakt cut the input. After a signal or a lost connection, no more input goes, and no end of it. | [`command-input-cut`](../../engineering/faults/command-input-cut.md), requirements `unreadable-input`, `interrupted-input`, `cut-input`, `TestRunInput`, `TestExecInput`, `TestInputEnd` |
| `B4` | `run -it` | Raw mode lasts from the start of the command to the end of `run`. Ctrl-C is a key. The size follows the window. Ctrl-P and then Ctrl-Q leave, and the workload goes on. A terminal that's gone ends the command line, and after 30 s the server stops the instance, with `HUP` and `KILL` 10 s later. The command line restores the terminal after every end, a panic included. | Requirements `terminal-in-workload`, `run-resize`, `run-restores-terminal`, [lifecycle](../../engineering/architecture/workloads/lifecycle.md#disconnects) |
| `B5` | `exec` | The command runs in `/workspace`. Without `-i`, it gets an empty input. The server waits up to 60 s for a silent workload, in `shell` too, then says `no command was started`. If afakt ends or its terminal closes, the command goes on, and `attach` gets back to it. afakt's own failures give 125. | Requirements `exec-no-answer`, `exec-own-failure`, `commands-in-workspace`, `exec-disconnect`, [`guest-stops-answering`](../../engineering/faults/guest-stops-answering.md) |
| `B6` | One or two Ctrl-C or `SIGTERM` signals to `exec`, unless it has both `-i` and `-t` | The command line passes the signal to the server, and the guest sends `KILL` 3 s later, also if the laptop sleeps by then. A second signal sends `KILL` at once. `exec` waits at most 2 s for the server to take it, and returns. The status is 2, with `the command in the workload ended`, `killed the command in the workload`, or `the command may still be running in the workload`. It's the last one if the server hasn't taken the `KILL`. | Requirements `exec-interrupt`, `exec-second-interrupt`, [command execution](../../engineering/architecture/workloads/command-execution.md#detach-from-a-command), `TestExecInterrupt` |
| `B7` | A signal before the command has started, in `exec` or `shell` | Before the command line has asked for a command, `no command was started in the workload`. If the server hasn't answered that request, it waits at most 2 s for the answer. With the ID, it sends `KILL`, and waits at most 2 s for the server to take it. The server cancels a start, or ends a command that started. Then, and also without an ID, it says `stopped waiting: the command may have run in the workload`. A second signal ends the wait. Status 2, within 4 s. | Requirement `interrupted-start`, [`client-disconnects`](../../engineering/faults/client-disconnects.md), `TestInterruptedBeforeStart`, `TestExecInterruptedDuringStart` |
| `B8` | `shell` | A login shell with the person's `TERM` and window size, in `/workspace`. Raw mode starts once the shell runs, and resizes follow. If raw mode fails, the command line sends `KILL`, because nobody has used that shell. A known exit status stands, and the person's terminal gets its mode back. | Requirements `open-shell`, `shell-resize`, `shell-restores-terminal`, `shell-exit-status`, `not-root` |
| `B9`, `B10`, `B14` | A person leaves a `shell` or an `exec -it`: with Ctrl-P Ctrl-Q or a signal to afakt (`SIGTERM`, `SIGINT`), or by closing the terminal | **Whoever leaves a shell doesn't end it.** The command line returns within a second, also when nobody takes the output, and doesn't send `KILL`. It says `the command may still be running in the workload`, with `afakt workload attach ID --exec EXEC_ID`, and returns 2. An exit that has already arrived counts first, and then its status comes back. | Requirements `leave-shell`, `leave-keeps-shell`, `closed-terminal`, [command execution](../../engineering/architecture/workloads/command-execution.md#detach-from-a-command), `TestLeaveKeys` |
| `B11` | `exec` or `shell` ends with 137 | If the main command's end caused it, the error gives the main command's exit status. The server knows that, and sends it with the command's end. Otherwise `exec` adds advice about memory, with a hint to read `dmesg`. | Requirement `main-command-ended`, [`main-process-ends-first`](../../engineering/faults/main-process-ends-first.md) |
| `B12` | `create --repo` | The new workload has the checked-out commit with its history and nothing more. Before the first container starts, the guest unpacks it within a time limit. A copy that lacks files ends the instance as `Failed` with the reason, and the workload stays. After a failed read on the person's computer, the server doesn't create a workload. The command line makes the bundle, and the server stores it, with a limit of its own. This RFC leaves `create --repo` out until it has its own design. | Requirements `copy-repository-in`, `failed-repository-copy`, [workspace volume](../../engineering/architecture/workspaces/volume.md#the-first-instance-only) |
| `B13` | A worker starts an agent | The agents layer makes the launch through the server. The agent's program is the main process of an instance. It gets its prompt as input, and its output has a cap. No command line takes part, so a person's disconnect doesn't affect it. | [`agent-result-incomplete`](../../engineering/faults/agent-result-incomplete.md), [agent execution](../../engineering/architecture/agents/execution.md) |
| `B15` | The client of a command loses its connection | The command goes on. The command line connects again with its position, for up to 30 s, and prints every byte of the output once. It doesn't send input twice. After 30 s, it prints the `attach` command and returns 125. For a foreground `run`, the server then stops the instance. | Requirements `exec-lost-output`, `run-lost-output`, `run-disconnect` (steps 6, 10, and 15) |
| `B16` | The server restarts | As in `B15`. The command goes on, and a client that comes back within 30 s goes on too. The server counts the 30 s of a `run` only while it has a connection to the worker. | [command execution](../../engineering/architecture/workloads/command-execution.md#when-something-fails), [lifecycle](../../engineering/architecture/workloads/lifecycle.md#disconnects) |
| `B17` | The worker restarts | A command goes on, because the proxy has its own connection to the server. By its code, a workload of the new tree on main still ends with its worker, because [a supervisor ends its boot when the worker's pipe to it closes](https://github.com/tbhb-dev/afakt/blob/d4338b98636508aa9c4d6e228c58b06e9cae45a8/internal/modules/workloads/internal/adapters/vmprovider/managedboot.go), so this needs more work there. A stop waits for the worker to come back. | [supervision](../../engineering/architecture/workloads/supervision.md#dead-processes) |
| `B18` | Somebody else is the writer of a command | A second `attach` only reads, and says so. Its Ctrl-C and Ctrl-P Ctrl-Q end only its own view. `attach --take` makes it the writer, and the one before reads from then on. A client that comes back after a break can find that it only reads now. | [writers and readers](../../engineering/architecture/workloads/command-execution.md#writers-and-readers) |
| `B19` | A person runs `attach` after leaving, or for a main process | It shows the output from the start, as far as the guest still has it, and then follows. It becomes the writer if nobody is. For a command that has ended, it returns the exit status, until the guest deletes the log. With a terminal and an input, the writer's Ctrl-C is a key, and a `SIGTERM` leaves, for a main process too, and the instance goes on. Without both, a first and a second Ctrl-C or `SIGTERM` do what `B6` says for a command, and what `B2` says for a running main process, which stops the instance. At such a main process, `attach` says that when it starts, in one line on standard error, and names `logs --follow`. Before the server's answer, a Ctrl-C ends `attach`, and `attach` doesn't send a signal. | [position and replay](../../engineering/architecture/workloads/command-execution.md#position-and-replay), [logs of commands](../../engineering/architecture/workloads/command-execution.md#logs-of-commands), [signals](signals.md#events) |

## Requirements

The behaviors promise a person what these requirements say. A requirement that needs more than one step of [the order of work](steps.md) is ready only when the last of them passes its checks, so the table gives that last step.

| Behavior | Requirement | Ready with |
| --- | --- | --- |
| `B1`, `B15` | `run-lost-output` | Step 6 |
| `B2` | `run-interrupt` | Step 5 |
| `B2` | `run-interrupted-start` | Step 5, once the server can delete a workload |
| `B3` | `unreadable-input` | Step 14 |
| `B3` | `interrupted-input` | Step 9 |
| `B3`, `B15` | `cut-input` | Step 10 |
| `B4` | `run-resize`, `run-restores-terminal` | Step 14 |
| `B4`, `B8` | `terminal-in-workload` | Step 14 |
| `B4`, `B15` | `run-disconnect` | Step 15 |
| `B5` | `commands-in-workspace`, `exec-input`, `exec-exit-status`, `exec-own-failure`, `exec-no-answer` | Step 8 |
| `B5`, `B15` | `exec-disconnect`, `exec-lost-output` | Step 10 |
| `B6` | `exec-interrupt`, `exec-second-interrupt` | Step 9 |
| `B7` | `interrupted-start` | Step 13 |
| `B8` | `open-shell`, `shell-resize`, `shell-restores-terminal`, `shell-exit-status`, `shell-no-answer` | Step 13 |
| `B9`, `B10`, `B14` | `leave-shell`, `leave-keeps-shell`, `closed-terminal` | Step 13 |
| `B11` | `main-command-ended` | Step 8 |
| `B12` | `copy-repository-in`, `failed-repository-copy` | No step here, until `create --repo` has its own design |
| `B19` | `stop-command` | Step 12 |

The operator has approved [run-new-workload](../../../../../requirements/command-line-tool/workload-commands/run-command/run-new-workload.yaml) and most other requirements here. [run-interrupt](../../../../../requirements/command-line-tool/workload-commands/run-command/run-interrupt.yaml), [exec-interrupt](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-interrupt.yaml), [interrupted-input](../../../../../requirements/command-line-tool/workload-commands/exec-command/interrupted-input.yaml), and [exec-second-interrupt](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-second-interrupt.yaml) are drafts for the terminal, session, and Windows console exceptions, and [leave-keeps-shell](../../../../../requirements/command-line-tool/workload-commands/shell-command/leave-keeps-shell.yaml) is a draft that takes the place of the one that had `shell` end the shell.

One draft constraint comes with them, `linux-closed-terminal-read`: on Linux, a read of a closed terminal can fail with `EIO`. The command line counts every failed read as a terminal that's gone.
