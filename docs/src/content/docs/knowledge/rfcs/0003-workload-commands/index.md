---
type: RFC
title: Workload commands
description: What a person gets from run, exec, shell, and attach when the server stands between the command line and the workload.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T02:35:00Z"
tags: [workloads, signals]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload commands

## Summary

You run `afakt workload run`, `exec`, or `shell` on your laptop. The workload can be on another computer, and every command goes through the afakt server. This RFC says what's in it for you:

- **One Ctrl-C ends `run` within 15 seconds,** also when the command ignores it.
- **Leaving a `shell` or an `exec` doesn't end it.** That goes for Ctrl-P and then Ctrl-Q, a closed terminal, and a lost network. `afakt workload attach` gets you back.
- **`run` is different.** If you close its terminal or lose your network for 30 seconds, its command stops.
- **Your terminal gets its mode back** after every end, and afakt never sends your input twice.

Most of this isn't built. [What main has today](#what-main-has-today) says which parts exist.

## Problem

The first version of this RFC comes from the time when the command line started the supervisor, `afakt-workload`, and talked to it on the same computer, which doesn't fit afakt anymore.

- **It never mentions the server.** Now a [worker starts the supervisor](../../engineering/architecture/workloads/supervision.md), the supervisor connects to the server, and the command line only calls the server's API. A laptop can sleep or lose its network while the command goes on.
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
4. **The API needs three new fields.** A stop gets `signal`, so that Ctrl-C reaches the command of a `run` as `INT`. A signal to a command gets `killAfter`, and the guest's API gets `kill_after_ms`. [Signals](signals.md#changes-to-the-api) has them.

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

By its code, the new tree at `55ce7551a` has these parts.

- **The command line** has `create`, `list`, `view`, `logs`, and `stop`, in `afakt-next`. `run` isn't on main. An open change at commit `e2efe1d77` adds it, and [Commands](commands.md#run-as-the-open-change-has-it) says what it does.
- **The server** serves one route for workloads, the list. The new tree still needs a worker program.
- **The use cases of `exec`, `shell`, and `run`** moved to `internal/modules/workloads`. They still reach a workload on their own computer, and no command of the new tree calls them.
- **The supervisor** refuses `exec` and `attach`.

The present `afakt`, with `--local`, keeps working until the switch.

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | With a terminal, what does a `SIGTERM` to afakt do? The design's row for `SIGTERM` doesn't say whether it also holds with a terminal, and `shell` is `exec -it` | The command goes on, as after a closed terminal. Without a terminal, afakt passes the signal on, and `KILL` follows after 3 seconds |
| 2 | On Windows, a closing console arrives as `SIGTERM`. Should `exec` then end its command? | No. On Windows, afakt counts a `SIGTERM` as a terminal that's gone |
| 3 | The design has a WebSocket between the command line and the server. [RFC 0018's page on the API](../0018-module-layout/api.md#streams) has streams of JSON lines and of bytes, and no WebSocket. Which one is a command's stream? | The WebSocket, because one connection has the input, the size, and the output, and the web UI's terminal can use it too. Add it to the page on the API |
| 4 | The [design](../../engineering/architecture/workloads/command-execution.md#path-of-a-command) gives a start 10 seconds, and the requirements for [`exec`](../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-no-answer.yaml) and [`shell`](../../../../../requirements/command-line-tool/workload-commands/shell-command/shell-no-answer.yaml) give a silent workload 60. Which holds? | Both. The server waits up to 60 seconds for a silent guest, and a guest that answers has 10 to start the command |
| 5 | A worker can learn of a stop up to 10 seconds late, so `run` can take up to 20 seconds to end. [Signals](signals.md#a-stop-can-arrive-too-late) has the reason | A worker sends its next report at once after an answer that gave it something new |
| 6 | What does Ctrl-C do for a second person who only reads? | It ends only their own view. Only the writer sends signals from `attach` |
| 7 | Do Ctrl-P and Ctrl-Q leave `run -it` too? Today they reach the program | Yes, as [the design proposes](../../engineering/architecture/workloads/lifecycle.md#disconnects). The workload goes on |
| 8 | How does `create --repo` get a commit from a laptop to the server? The design's [`folder` source](../../engineering/architecture/workspaces/volume.md#sources) is a folder on the server's computer, and the route for inputs takes 8 MiB | The command line makes the bundle and the server stores it, with a limit of its own. It needs its own design, and no step here has it |
| 9 | Is the order of work right? | Yes. `run` comes first, because the operator has approved its requirement. `attach` comes before the leave keys |
