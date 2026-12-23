---
type: Architecture
title: Command execution
description: How commands run in a workload. Covers exec, shell, attach, logs, and debug, the path to the container, replay of output, disconnects, exit codes, and limits.
x-afakt-id: 01mag7azt6fg996544tazp2j3g
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:32:22Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:32:22Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Command execution

People and scripts run commands in a workload while it does its own work. A person opens a shell to look at files, and a script starts the tests. `afakt workload exec` starts such a command, and `shell`, `attach`, `logs`, and `debug` belong to the same family.

**The connection isn't the command.** A command keeps running when the terminal closes, the network breaks, or a program of afakt restarts. Its output goes to a log in the guest first and from there to whoever is watching. Someone who comes back gets what they missed.

[Workload model](model.md) defines the terms. [Container init](container-init.md) describes how a process starts and ends in the container.

![afakt asks the server to create a command. The server checks the permissions and writes an audit record. Its answer has an ID. afakt then opens a WebSocket for that ID. The server sends the request through the supervisor and its proxy to the guest agent, which has afakt-container-init start the command. Output goes to the task log, and from there through the guest agent and the proxy to the server, which sends it to each client. After a break, the client connects again with the position where it stopped. The exit code comes last.](./command-execution.d2)

## Commands

| Command | What it does |
| --- | --- |
| `afakt workload exec W -- CMD` | Runs a command and shows its output |
| `afakt workload shell W` | Opens a shell. Short for `exec -it W -- $SHELL -l` |
| `afakt workload attach W` | Connects to the main process of a container |
| `afakt workload attach W --exec ID` | Connects to a command that runs already |
| `afakt workload attach W --launch ID` | Shows the output of a launch, without input |
| `afakt workload logs W` | Shows the output of the main process. `--exec ID` and `--debug ID` show the one of a command |
| `afakt workload kill W --exec ID` | Sends a signal to a command |
| `afakt workload debug W` | Opens a shell as root in a container of its own, next to the workload's |
| `afakt workload view W --execs` | Lists the running commands with their IDs |

Options of `exec`:

| Option | Meaning |
| --- | --- |
| `-c NAME` | The container. Without it, the `default_container` of the spec, or else its first main container |
| `-i` | Pass on the input |
| `-t` | Give the command a terminal |
| `-d` | Print the ID and return at once |
| `-e K=V`, `-w DIR` | Set a variable, or the working folder |
| `--allow-busy` | Run it while an agent's launch is running |
| `--detach-keys KEYS` | Change the keys for leaving a command. The default is `ctrl-p ctrl-q` |

### Rights of a command

- **It runs as the run user,** ID 1000, in any container. `docker exec` takes the container's user instead, which is often root. In afakt, only `debug` gives root.
- **It runs under Landlock,** with the rules from [Container hardening](container-hardening.md). `sudo` doesn't work for that reason.
- **It has the image's `PATH`,** groups, and home folder. It starts in `/workspace`, or in the container's own working folder if the container doesn't mount `/workspace` (proposed).
- **`shell` takes the shell from `/etc/passwd`** in the container, and `/bin/sh` if there's none.
- **During a launch, `exec` fails with `workload-busy`,** unless you pass `--allow-busy`. The command and the agent would both change `/workspace`, and the network traffic of the command would count as the agent's. With a server, `--allow-busy` needs a permission of its own, and the audit record has the ID of the launch.

## The way of a command

With a server, the steps are:

1. `afakt` sends `POST /api/v1/workloads/{id}/execs`. After the permission check and the audit record, it gets an ID for the command, `workload_exec_…`.
2. With this ID, it opens a WebSocket to the server. A terminal in the dashboard does the same.
3. Over the connection that the supervisor keeps, the server sends `exec` to the [workload proxy](supervision.md).
4. The guest agent gets it from there. It has `afakt-container-init` start the command.
5. To send the output, the guest agent opens a stream to the proxy and begins with the first entry of the log. From the proxy, the output goes through the server to the client.

With `--local`, `afakt` connects to the supervisor's control socket. The proxy behind it does the server's part: it creates the ID (proposed), and passes output on to the clients. The folder's permissions replace the check in step 1.

**The host picks the ID,** and the guest uses it for the task and its log. If no answer arrives, the host sends the request again with the same ID. The guest then finds the task that already exists, and doesn't start a second one.

**The start has 10 seconds.** The command itself has no time limit, apart from the workload's [lease](lifecycle.md).

### Routes and permissions

The paths continue `/api/v1/workloads/{id}`:

| Command | Route | Permission |
| --- | --- | --- |
| `exec` | `POST /execs`, then `GET /execs/{exec_id}/stream` | `workloads.exec`. Also `workloads.exec-busy` during a launch |
| `attach` | `GET /execs/{exec_id}/stream?role=&offset=` | `workloads.execs.attach` |
| `logs` | `GET /execs/{exec_id}/logs?follow=&offset=` | `workloads.execs.read` |
| `kill --exec` | `POST /execs/{exec_id}/signal` (proposed) | `workloads.execs.signal` (proposed) |
| List, view | `GET /execs`, `GET /execs/{exec_id}` | `workloads.execs.list`, `workloads.execs.get` |
| `debug` | `POST /debug-containers`, then `GET /debug-containers/{debug_id}/stream` | `workloads.debug` |

The first releases don't have policies for the API. Until then, whoever can use a workload can use every route.

### Audit

The server writes a record before a command starts. If it can't, the command doesn't start (proposed).

- **The record has** the caller, the workload and container, a running launch, the ID, the arguments, and the names of the variables from `-e`. After the end, the server adds the exit code and the time.
- **It never has** the values of variables, the input, or the output. Arguments are in it, and a password doesn't belong there.
- **`attach` and `logs` have records too** (proposed). They have the caller and the ID of the command. For `attach`, they also say whether the client could send input.
- **With `--local`,** the supervisor writes an event log in the workload's folder.

## The stream

`afakt.exec.v1` is the name of the protocol on the WebSocket. Each binary message starts with one byte for the channel. Kubernetes uses the same numbers:

| Channel | Direction | Contents |
| --- | --- | --- |
| 0 | To the command | Input |
| 1 | From the command | Standard output. With a terminal, all output |
| 2 | From the command | Standard error. Not used with a terminal |
| 3 | From the command | Status, as JSON: `truncated` or `exit` |
| 4 | To the command | Size of the terminal, such as `{"Width": 120, "Height": 40}` |
| 255 | To the command | `[255, 0]` closes the input |

A message has at most 32 KiB after the channel byte.

Between the host and the guest, the same messages go over an HTTP/2 stream. Because such a stream has no message boundaries, a length of two bytes, big-endian, follows the channel byte there. [VM control API](vm-control-api.md) has the rules for all streams.

**The status messages:**

| Status | Fields | Meaning |
| --- | --- | --- |
| `truncated` | `dropped_after`: the number of bytes kept | The log is full. The command goes on, and afakt drops the rest of its output |
| `exit` | `code`, `signal`, `lost` | The command has ended. This is the last message |

**Text messages** are JSON, and only go between the client and the server:

| Message | From | Meaning |
| --- | --- | --- |
| `signal` | Client | Send this signal to the command |
| `detach` | Client | The person leaves on purpose |
| `take` | Client | Make this client the writer |
| `role` | Server | You're now the writer, or a reader |
| `writer-held` | Server | Someone else is the writer |

**A browser** needs more than a session cookie, because other websites can open WebSockets too. The server compares the `Origin` header and asks for a ticket that works once.

### Position and replay

Each write of a command to its output becomes one entry in the log, and each entry is one message on the stream. The entries have numbers from 0. A client counts the messages and knows its position, without a number in each message.

- **After a break,** the client connects again with the next number as `offset`. It gets each entry once.
- **`attach` starts at 0.** Someone who comes later sees everything. With `--no-replay`, only new output appears.
- **The output of a fast command isn't lost.** The log exists before the stream does.
- **The guest agent looks for new entries** every 10 milliseconds.

**Input is different: afakt never sends it twice.** After a break, nobody knows whether the last keys arrived. Typing them again could run a command a second time. The person sees on the screen what arrived.

### Writers and readers

- **One client is the writer.** It can send input, sizes, and signals. If more than one person typed into a shell, their keys would mix.
- **All others are readers.** If a reader sends input, the server closes its connection.
- **`attach --take`** makes you the writer. The one before you becomes a reader and gets a message.
- **The server keeps one stream to the guest** for each command, and copies the output to all clients. Only a client that wants older output gets a stream of its own, as long as it's catching up.
- **The guest allows three such extra streams** for a command. The next one fails with `too_many_readers`.

**A launch only has readers.** Its input and output belong to the program that controls the agent.

## Leave a command

| What happens | Effect on the command |
| --- | --- |
| You press the detach keys | It goes on |
| The connection breaks, or the terminal closes | It goes on. This is true for `exec` and `shell` |
| You press Ctrl-C with a terminal | The program gets `INT` from its terminal, as usual |
| You press Ctrl-C without a terminal | `afakt` sends `INT`. A second Ctrl-C leaves, and the command goes on |
| The input ends, as in `echo hi \| afakt workload exec -i …` | `afakt` closes the command's input. Most programs end then |

**The end of a connection never closes the input.** Only `[255, 0]` does. A program that reads from its input doesn't notice that its client is gone, and waits.

**`run` is different.** When the client of a foreground `run` disconnects, the workload's command stops. [Lifecycle](lifecycle.md) has the reasons and the exact steps.

**Detaching and disconnecting look different to the host** (proposed):

- After the detach keys, the client sends `detach` and closes the connection. For `run`, this means that the workload goes on.
- After any other end, the server waits 30 seconds for the client to come back. Until then, `run` goes on, and a short break of the network doesn't stop it. After that, it's a disconnect.
- Some clients vanish without closing the connection. To notice that, the server sends a WebSocket `Ping` every 10 seconds. The 30 seconds count from its last answer.
- With `--local`, there's no wait. The control socket only closes when `afakt` ends.
- Only the client that started the `run` matters. When someone with `attach` leaves, nothing changes.
- A break between the server, the supervisor, and the guest isn't a disconnect, and the server keeps the client's connection in the meantime.

**A forgotten command runs until the workload ends.** It also counts as use, which keeps the workload from parking. `view --execs` finds it, and `kill --exec` ends it.

## Signals and exit codes

`kill --exec` and the client can send `INT`, `TERM`, `HUP`, `WINCH`, and `KILL`. They go to the command's process group, and `KILL` goes to every process that the command started. A signal is a call of its own. It works without a connected client.

| Exit code of `afakt workload exec` | Meaning |
| --- | --- |
| 0 to 255 | The one of the command |
| 128 plus N | Signal N ended the command |
| 125 | afakt failed, or the workload ended first |
| 126 | The program exists, but can't run |
| 127 | The program doesn't exist |

A command can return 125 to 127 too. The message on standard error tells the cases apart.

## Logs of commands

The log of a command is a file on the guest's [system disk](container-filesystem.md). `afakt-container-init` writes it, and the guest agent sends it.

| Limit | Value | At the limit |
| --- | --- | --- |
| Output of one command or launch | 16 MiB | One `truncated` entry. The command goes on, and afakt drops later output |
| All logs of a workload | 512 MiB (proposed) | The guest agent deletes the oldest logs of ended commands. It starts with those that the host has read to the end |
| Time after the end | 10 minutes after the host has read the exit code | The guest agent deletes the log |

- **After that, `logs` answers `410 log-gone`.** The server still has the exit code.
- **The server doesn't store output** of commands, because it can contain anything. To keep it, send it to a file in `/output`.
- **The total can't be too small for running commands.** With 16 at a time, they need 256 MiB at most.
- **An entry on disk** is a length of four bytes, big-endian, then the channel byte and the contents. On the stream, it becomes one message.

### Main processes

The output of a main process takes the same way, but the host stores it. [Supervision](supervision.md) describes these files. A limit of 16 MiB would cut off an app after some days. For a main process, and for the program that controls an agent's session, other rules apply (proposed):

- The guest agent deletes output that the host has confirmed. The log only has the rest.
- If 16 MiB wait for the host, `afakt-container-init` stops reading. The program then waits at its next write, as it would with a slow terminal.

## Debug containers

A container in the preset `strict` has no root and often no tools. `afakt workload debug` starts a second container next to it, with both:

| Property | Value |
| --- | --- |
| Name | `debug-` and an ID |
| Image | afakt's [toolbox](container-images.md), with BusyBox, `strace`, `gdb`, `procps`, and `iproute2`. `--image` picks another |
| User | Root, with the default 14 capabilities and `SYS_PTRACE` |
| Processes | Sees and can trace those of the target. `-c` picks the target |
| Files | Its own. Those of the target are in `/proc/1/root` |
| Network | The one of the workload, as for all containers |
| Landlock | None |
| End | The guest agent deletes it when its shell exits |

- **It's the only way for a person to become root.** `workloads.debug` is a permission of its own, and by default only the owner of the workload has it.
- **During a launch, it needs `--allow-busy`.** Root can change everything that the agent does. The launch gets the mark `debugged`, which its result shows. The workload has the condition `Debugged` from then on.
- **The record comes first.** It has the image's digest too. Without a record, the container doesn't start.
- **`afakt-container-init` isn't involved.** The guest agent creates the container through containerd, and writes its log itself.
- **It can't control `afakt-container-init`.** Its socket only accepts callers from outside the container's process namespace.

## Resource use

- **`afakt workload stats`** shows the CPU time, memory, and disk traffic of each container, and those of the whole virtual machine. The host measures the virtual machine itself. The numbers for containers come from the guest, and `stats` says so.
- **`afakt workload top`** lists the processes of one container. The guest agent reads them from `/proc`, so it also works when the image has no `ps`.

## When something fails

| What fails | What happens |
| --- | --- |
| **The client loses its connection** | The command goes on. `afakt` tries to connect again for up to 30 seconds (proposed). After that, it prints the `attach` command and exits with 125. A foreground `run` stops then, as [Leave a command](#leave-a-command) says |
| **The server restarts** | The same |
| **The worker restarts** | Nothing. The supervisor has its own connection to the server |
| **The guest agent restarts** | The command goes on. The host connects to the log again at its position |
| **The connection to the guest breaks** | The client waits. After 30 seconds, the workload is `lost`, and `exec` exits with 125 |
| **`afakt-container-init` ends** | All commands in the container end. The guest agent adds an `exit` with `lost`, and `exec` exits with 125 |
| **The command doesn't read its input** | After 2 seconds, the host closes that stream and opens a new one. Input that it had already sent can be missing, and `afakt` prints a warning (proposed) |
| **One client can't keep up with the output** | The server disconnects this client, and the others go on. It can connect again with its position (proposed) |

Errors of a start:

| Error | Cause |
| --- | --- |
| `workload-busy` | A launch is running, and `--allow-busy` is missing |
| `container-not-running` | The container has stopped |
| `container-paused` | Someone paused the container |
| `too_many_tasks` | 16 commands and launches are running already |
| `task_exists` | This ID belongs to a different command |
| `landlock_unavailable` | The guest's kernel is too old. See [Container hardening](container-hardening.md) |
| `start_failed` | The program couldn't start. The exit code is 126 or 127 |

And of `attach` and `logs`:

| Error | Cause |
| --- | --- |
| `no_such_task`, `log-gone` | The ID is wrong, or the guest agent has deleted the log |
| `offset_beyond_log` | The log is shorter than that |
| `too_many_readers` | The command has three extra streams already |

## In the first iteration

Only `exec` and `shell` exist, and only for local workloads. [Command path](command-path.md) describes each step in the code.

| Topic | Now |
| --- | --- |
| Path | From `afakt` through the supervisor to the guest. No proxy and no server |
| How a command starts | `ctr tasks exec`, as user 1000 |
| Coming back to a command | `attach` is missing, and [issue 628](https://github.com/tbhb-dev/afakt/issues/628) tracks it. The command goes on, and its output stays in the guest |
| Logs | No size limit, and nothing deletes them. [Issue 629](https://github.com/tbhb-dev/afakt/issues/629) tracks this |
| Length of a command | The call ends after an hour, and the process goes on. [Issue 630](https://github.com/tbhb-dev/afakt/issues/630) tracks this |
| Ctrl-C without a terminal | `INT`, then `KILL` after 3 seconds |
| Exit code for afakt's own failures | 1, or 2 after an interrupt |
| `-c`, `-d`, `debug`, `kill`, `stats`, `top` | None |

## Open questions

- **How does the host confirm the output of a main process?** The recommendation is a call from the host with the number of the last entry in its file. It would send one each second, or after each MiB. Both limits in [Main processes](#main-processes) depend on it.
- **Is 512 MiB right for all logs together?** The recommendation is to start with that. It's a quarter of the system disk, and leaves space for `/input` and `/context`.
- **Should commands in `standard` have `sudo`?** The recommendation is yes, for workloads without an agent launch. See [Container hardening](container-hardening.md).
- **Does an agent's program need to open terminals of its own?** The recommendation is to test each harness first. See [Container hardening](container-hardening.md).
