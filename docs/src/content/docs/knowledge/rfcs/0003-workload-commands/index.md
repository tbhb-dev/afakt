---
type: RFC
title: Workload commands
description: What a person gets from run, exec, shell, and attach when the server stands between the command line and the workload.
x-afakt-id: 01mawqpaxqesrbfmf5v9pvr4ka
x-afakt-label: RFC-0003
x-afakt-rfc-status: approved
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
tags: [workloads, signals]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload commands

## Summary

You run `afakt workload run`, `exec`, or `shell` on your laptop. The workload can be on another computer, and every command goes through the afakt server. This RFC says what's in it for you:

- **Without a terminal, one Ctrl-C ends `run` within 15 seconds,** also when the command ignores it. After a second one, `run` returns within 2 seconds, also when the server doesn't answer.
- **Leaving a `shell` or an `exec` doesn't end it.** That goes for Ctrl-P and then Ctrl-Q, a closed terminal, and a lost network. `afakt workload attach` gets you back.
- **`run` is different.** If you close its terminal or lose your network for 30 seconds, its command stops.
- **Your terminal gets its mode back** after every end, and afakt never sends your input twice.

Most of this isn't built. [What main has today](#what-main-has-today) says which parts exist.

## Problem

The first version of this RFC comes from the time when the command line started the supervisor, `afakt-workload`, and talked to it on the same computer, which doesn't fit afakt anymore.

- **It never mentions the server.** Now a [worker starts the supervisor](../../engineering/architecture/workloads/supervision.md), and the command line only calls the server's API. The supervisor connects to the server for afakt's own orders, and the workload proxy connects to the server for commands. A laptop can sleep or lose its network while the command goes on.
- **Its leave keys end the shell.** The design says that [the command goes on](../../engineering/architecture/workloads/command-execution.md#detach-from-a-command), and that `attach` gets back to it.
- **Its paths are those of the old tree.** afakt's code moves to [one folder for each area](../0018-module-layout/index.md).
- **The last two steps of its order of work don't fit.** They put the time until `KILL` into the command line, where a sleeping laptop stops it.

## Proposal

- [Behaviors](behaviors.md) lists what a person or a program can do, and what must hold afterward.
- [Commands](commands.md) says which program does what, for `run`, `exec`, `shell`, `attach`, and `create --repo`.
- [Signals](signals.md) says what Ctrl-C, `SIGTERM`, and a closed terminal do, and where the time until `KILL` runs.
- [Parts kept and removed](parts.md) gives each timer and state of the command line and the server the case that needs it.
- [The order of work](steps.md) has the pull requests.
- [Alternatives and rulings](alternatives.md) has the options set aside, and the operator's rulings.

In short:

1. **The command line's job is your terminal.** It takes the keys, the window's size, and the signals, and returns the exit status. It sends each signal to the server as a call of its own.
2. **The time until `KILL` runs beside the workload.** A laptop that sleeps after your Ctrl-C can't keep the command alive.
3. **A lost connection isn't a signal.** The command line connects again where it stopped, for up to 30 seconds. After that, it prints the `attach` command.
4. **The API needs some additions.** A stop gets `signal`, so that Ctrl-C reaches the command of a `run` as `INT`. A signal to a command gets `killAfter`, and the guest's API gets `kill_after_ms`. The answer to `attach` says whether there's a terminal and an input. A request that creates a workload or a command takes an `Idempotency-Key`. [Signals](signals.md#changes-to-the-api) has them.

## What changes

For a person, compared with `afakt` on main:

| Today | With this RFC |
| --- | --- |
| `--local`, on the same computer | No `--local`. Every command goes through the server, on one computer too |
| Ctrl-P Ctrl-Q or a `SIGTERM` in `shell` ends the shell | The shell goes on, and afakt says how to get back |
| Nobody can get back to a command | `attach` shows its output from the start, and you can type into it |
| Only a `SIGTERM` to `run` sets a `KILL` 10 seconds later | A Ctrl-C sets it too |
| A second signal to `run` only ends the wait | It also sends `KILL` at once |
| A closed terminal stops the command of a `run` at once | The server waits 30 seconds for `run` to come back, and then stops it |
| `exec` returns 1 when afakt fails | It returns 125, as [the approved requirement](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-own-failure.yaml) says |

The other messages and exit statuses stay. The one that goes is `killed the command in the workload` after someone leaves a shell.

## What main has today

The new tree at `4ea4d5a5d` has these parts. Apart from the trial of `run` at `d4338b986`, this comes from reading the code.

- **The command line** has `create`, `list`, `view`, `logs`, `run`, and `stop`, in `afakt-next`. [Commands](commands.md#run-as-main-has-it) says what `run` does.
- **The server**, `afakt-server-next`, serves routes that create, list, read, and stop workloads and give their output, and the routes of the workers. None deletes a workload.
- **The worker**, `afakt-worker-next`, reports to the server. It starts a supervisor for each instance that it claims, and passes stops on.
- **The local `Exec` and `Attend` functions, and the terminal and leave-key helpers,** still sit in `internal/modules/workloads/internal/app`. The new tree no longer has the local `shell` and `run` start use cases. What remains still expects a workload on the same computer, and no command of the new tree calls it, `run` included.
- **The supervisor** refuses `exec` and `attach`, and **the workload proxy** has no control stream or command tunnels on its connection to the server yet.

The present `afakt`, with `--local`, keeps working until the switch.

## What's settled

The operator approved this RFC with each point below, and with its [order of work](steps.md). In that order, `run` comes first, because the operator has approved its core requirements, and `attach` comes before the leave keys.

| What holds | Where it comes from |
| --- | --- |
| The server waits up to 60 seconds for a silent guest, and a guest that answers has 10 to start the command | The requirements [`exec-no-answer`](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-no-answer.yaml) and [`shell-no-answer`](../../../../../requirements/command-line-tool/workload-commands/shell-command/shell-no-answer.yaml), and the design's [path of a command](../../engineering/architecture/workloads/command-execution.md#path-of-a-command) |
| A worker sends its next report at once when the answer to an accepted report has a higher control number | [`run-interrupt`](../../../../../requirements/command-line-tool/workload-commands/run-command/run-interrupt.yaml), which gives `run` 15 seconds. [Signals](signals.md#a-stop-can-arrive-too-late) has the reason |
| A reader's Ctrl-C ends only their own view | [Writers and readers](../../engineering/architecture/workloads/command-execution.md#writers-and-readers) in the design, where only the writer sends signals |
| Ctrl-P and then Ctrl-Q leave `run -it` too, and the workload goes on | The design's [disconnects](../../engineering/architecture/workloads/lifecycle.md#disconnects), and [`run-disconnect`](../../../../../requirements/supervisor/run-disconnect.yaml), which lets a person ask to detach |
| In `attach` to a main process without a terminal, the writer's Ctrl-C stops the instance. `attach` says so when it starts | The writer sends signals, as in the design, and Ctrl-C does what it does in `run`. [`logs --follow`](commands.md#attach) is for somebody who only wants to look |
| With `-i` and `-t`, a `SIGTERM` to afakt leaves `shell` and `exec`, and also `attach`. What runs there goes on, as after a closed terminal. A `SIGTERM` still stops a `run -it` | The design [doesn't change anything when somebody leaves an `attach`](../../engineering/architecture/workloads/command-execution.md#detach-from-a-command), and `shell` is `exec -it`. [Signals](signals.md#events) has each case |
| Without both flags, a `SIGTERM` to `exec`, or to an `attach` at a command, goes on to the command, and `KILL` follows after 3 seconds | The requirement [`exec-interrupt`](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-interrupt.yaml) |
| On Windows, a closing console arrives as `SIGTERM`, and afakt counts it as a terminal that's gone. The command of an `exec` goes on, and `run` stops after 30 seconds | The requirement [`exec-disconnect`](../../../../../requirements/supervisor/exec-disconnect.yaml) keeps the command of an `exec`, and [`run-disconnect`](../../../../../requirements/supervisor/run-disconnect.yaml) stops `run` after 30 seconds |
| The stream of a command between a client and the server is a WebSocket | One connection has the input, the window's size, and the output, and the web UI's terminal can use it too. [RFC 0018's page on the API](../0018-module-layout/api.md#streams) says so |
| For `create --repo`, the command line makes the bundle, and the server stores it, with a limit of its own. This RFC leaves `create --repo` out until it has its own design | The design's [`folder` source](../../engineering/architecture/workspaces/volume.md#sources) is a folder on the server's computer, and the route for inputs takes 8 MiB |
