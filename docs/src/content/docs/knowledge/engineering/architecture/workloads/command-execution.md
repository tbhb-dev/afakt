---
type: Architecture
title: Command execution
description: How commands run in a workload. Covers exec, shell, attach, logs, and debug, replay of output, disconnects, exit codes, and limits, and also the commands for files, diff, stats, and top.
x-afakt-id: 01mag7azt6fg996544tazp2j3g
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T16:42:00Z"
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T20:20:00Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 17}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload-commands.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-lost-output.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-no-time-limit.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-own-failure.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/interrupted-input.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/stop-command.yaml
    - ../../../../../../requirements/supervisor/cut-input.yaml
    - ../../../../../../requirements/supervisor/exec-disconnect.yaml
    - ../../../../../../requirements/workload/not-root.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/copy-files-out.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Command execution

People and scripts run commands in a workload while it does its own work. A person opens a shell to look at files, and a script starts the tests. `afakt workload exec` starts such a command, and `shell`, `attach`, `logs`, and `debug` belong to the same family. Others look into a workload without starting anything, such as `diff`, `fs`, and `stats`.

**The connection isn't the command.** A command keeps running when the terminal closes, the network breaks, or a program of afakt restarts. Its output goes to a log in the guest first and from there to whoever is watching. Someone who comes back gets what they missed.

[Workload model](model.md) defines the terms. [Container processes](container-init.md) describes how a process starts and ends in the container.

![afakt asks the server to create a command. The server checks the permissions and writes an audit record. Its answer has an ID. afakt then opens a WebSocket for that ID. The server sends the request to the workload proxy, which passes it to the guest agent. The guest agent has containerd start the command. The guest agent writes the output to the task log, and sends it from there through the proxy to the server, which sends it to each client. After a break, the client connects again with the position where it stopped. The exit code comes last.](./command-execution.d2)

## Commands

| Command | What it does |
| --- | --- |
| `afakt workload exec W -- CMD` | Runs a command and shows its output |
| `afakt workload shell W` | Opens a shell. Short for `exec -it W -- $SHELL -l` |
| `afakt workload attach W` | Connects to the main process of a container. To type into it, the container needs `stdin` in the [spec](spec/fields.md#fields-of-a-container) |
| `afakt workload attach W --exec ID` | Connects to a command that runs already |
| `afakt workload logs W` | Shows the output of the main process. `--exec ID` and `--debug ID` show the one of a command |
| `afakt workload kill W --exec ID` | Sends a signal to a command |
| `afakt workload debug W` | Opens a shell as root in a container of its own, next to the workload's |
| `afakt workload view W --execs` | Lists the running commands with their IDs |
| `afakt workload fs VERB W` | Works with files in a container. See [Files](#files) |
| `afakt workload diff W` | Shows what changed. See [Changes](#changes) |
| `afakt workload stats`, `top` | Show the use of resources, and the processes. See [Resource use](#resource-use) |

[Workload lifecycle](lifecycle.md) has the commands that change a workload or `wait` for it, and [Network ingress](network-ingress.md) has `port`, `preview`, and `editor`.

Options of `exec`:

| Option | Meaning |
| --- | --- |
| `-c NAME`, `--container` | The container. See [Choice of the container](#choice-of-the-container) |
| `-i` | Pass on the input |
| `-t` | Give the command a terminal |
| `-d` | Print the ID and return at once |
| `-e K=V`, `-w DIR` | Set a variable, or the working folder |
| `--force` | Run it while a launcher [uses the workload alone](launchers.md#exclusive-use) |
| `--detach-keys KEYS` | Change the keys for leaving a command. The default is `ctrl-p ctrl-q` |

Options of `attach` and `logs`:

| Option | Meaning |
| --- | --- |
| `attach --reader` | Only watch |
| `attach --take` | Become the writer. See [Writers and readers](#writers-and-readers) |
| `attach --no-replay` | Skip the earlier output |
| `logs -f` | Follow the output until the end |
| `logs --tail N`, `--since T` | Only the last entries, or those since a time |
| `logs -t` | Show the time of each entry |
| `logs -p`, `--previous` | The run before the last restart of the container |

### Choice of the container

**Without `-c`, a command goes to the default container.** That's the `defaultContainer` of the spec, or else its first main container. If there are more, `afakt` says on standard error which one it took. Some commands are about the whole workload instead:

| Command | Without `-c` | With `-c NAME` |
| --- | --- | --- |
| `exec`, `shell`, `attach`, `logs`, `top`, `fs` | The default container | That container |
| `debug` | Looks into the default container | Looks into that container |
| `stats` | All containers, and the virtual machine | One container |
| `diff` | The workspace | The root filesystem of that container |

- **Names** are those of the spec, and `editor` and `debug-ID` for afakt's own containers.
- **Most of these commands need a running instance.** After a one-off workload [finishes](instances.md#one-off-workloads), only `logs` of a main process and `diff` without `-c` work, from what the host stored. The others fail with `workload-exited`. [Container processes](container-init.md#operations-on-an-ended-workload) has the whole list.
- **A plain init container that has ended** still has logs. The other commands refuse it.
- **`-c` and `--exec` don't go together,** because a command already belongs to a container.

### Rights of a command

- **It runs as the run user,** ID 1000, in any container. That includes a sidecar whose main process has another user. `docker exec` takes the container's user instead, which is often root. In afakt, only `debug` gives a person root, apart from a container with the [Docker add-on](add-ons.md).
- **It runs under Landlock,** with the rules from [Container hardening](container-hardening.md). `sudo` doesn't work for that reason.
- **It has the image's `PATH`,** groups, and home folder. It starts in `/workspace`. A container that doesn't mount `/workspace` has its own working folder as the start (proposed).
- **`shell` takes the shell from `/etc/passwd`** in the container, and `/bin/sh` if there's none.
- **While a launcher [uses the workload alone](launchers.md#exclusive-use), `exec` fails with `workload-busy`,** unless you pass `--force`. An agent launch is such a use. The command and the agent would both change `/workspace`, and the network traffic of the command would count as the agent's. When the main process ends, the command ends too, because its container does. `--force` needs a permission of its own, and the [audit record](#audit) says that somebody used it.

## Path of a command

The steps are:

1. `afakt` sends `POST /api/v1/workloads/{id}/execs`. After the permission check and the audit record, it gets an ID for the command, `workload_exec_…`.
2. With this ID, it opens a WebSocket to the server. A terminal in the dashboard does the same, over the same route.
3. Over the [proxy-server connection](../../../terms/proxy-server-connection.md), the server sends `exec` to the [workload proxy](supervision.md).
4. From there, the guest agent gets it, and has containerd start the command in the container. A small [launcher](container-init.md#the-launcher) applies Landlock and then becomes the command.
5. The guest agent writes the output to a log. To send it, it opens a stream to the proxy and begins with the first entry. From the proxy, the output goes through the server to the client.

**The host picks the ID,** and the guest uses it for the task and its log. If no answer arrives, the host sends the request again with the same ID, and the guest then finds the task that already exists, and doesn't start a second one.

**A call on the control socket,** such as one of the worker, takes another way. The supervisor checks the control key, and then [passes the caller's socket](../../../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on) to the proxy.

**The start has 10 seconds.** The command itself has no time limit, apart from the [lease](lifecycle.md) of the instance.

### Routes and permissions

The paths continue `/api/v1/workloads/{id}`:

| Command | Route | Permission |
| --- | --- | --- |
| `exec` | `POST /execs`, then `GET /execs/{exec_id}/stream` | `workloads.exec`. Also `workloads.exec-busy` while a launcher [uses the workload alone](launchers.md#exclusive-use) |
| `attach` | `GET /execs/{exec_id}/stream?role=&offset=` | `workloads.execs.attach` |
| `logs` | `GET /execs/{exec_id}/logs?follow=&offset=`, as [server-sent events](https://html.spec.whatwg.org/multipage/server-sent-events.html) | `workloads.execs.read` |
| `kill --exec`, and the signals of `exec`, `shell`, and `attach` at a command | `POST /execs/{exec_id}/signal` (proposed) | `workloads.execs.signal` (proposed) |
| The writer's signals in `attach` at a main process without a terminal | `POST /instances/{instance}/stop` | The permission of [`stop`](lifecycle.md#stop-and-kill) |
| Commands in `view` | `GET /execs`, `GET /execs/{exec_id}` | `workloads.execs.list`, `workloads.execs.get` |
| Containers in `view` | `GET /containers`, `GET /containers/{name}` | `workloads.containers.list`, `workloads.containers.get` |
| `debug` | `POST /debug-containers`, then `GET /debug-containers/{debug_id}/stream` | `workloads.debug` |

- **In the routes for `attach` and `logs`,** `{exec_id}` can also be the ID of a debug container (`debug_container_…`) or of a main process (proposed). `view` shows these IDs. If a launcher keeps the input of the main process to itself, everybody else only reads.
- **`exec`, `shell`, and `attach` at a command send their signals** over the route of `kill --exec`, apart from the command's stream. At a main process without a terminal, the writer's Ctrl-C and `SIGTERM` stop the instance over the route of [`stop`](lifecycle.md#stop-and-kill).
- **The policy for `attach` sees the role,** so it can allow watching and forbid typing.
- **Each event of `logs`** has the [position](#position-and-replay) after its output as its ID. Its data has the stream and the output in Base64. A client that comes back continues with the last ID as its `offset`.

The first releases don't have policies for the API. Until then, whoever can use a workload can use every route.

### Audit

The server writes a record before a command starts. If it can't, the command doesn't start (proposed). A `signal` never waits for its record. [Record and effect](../audit/writing.md) has the rule behind both.

- **The record has** the caller, the workload and container, the number of the instance, the ID of the command, the program's name, the number of arguments, and the names of the variables from `-e`. After the end, the server writes a second one with the exit code and the time.
- **It never has** the arguments, the values of variables, the input, or the output. Somebody can [type a password](../audit/record.md#what-never-gets-in) into an argument. The command's own row in the database has them, as long as the workload exists.
- **`attach` has a record too,** and so does `logs` (proposed). Such a record has the caller and the ID of the command, and for `attach` whether the client could send input. A client that connects again gets a new one (all proposed).

## The stream

`afakt.exec.v1` is the name of the protocol on the WebSocket. Each binary message starts with one byte for the channel. Kubernetes uses the same numbers:

| Channel | Direction | Contents |
| --- | --- | --- |
| 0 | To the command | Input |
| 1 | From the command | Standard output. With a terminal, all output |
| 2 | From the command | Standard error. Not used with a terminal |
| 3 | From the command | Status, as JSON: `truncated` or `exit` |
| 4 | To the command | Size of the terminal, such as `{"width": 120, "height": 40}` |
| 255 | To the command | `[255, 0]` closes the input |

A message has at most 32 KiB after the channel byte.

Between the host and the guest, the same messages go over an HTTP/2 stream. Because such a stream has no message boundaries, a length of two bytes, big-endian, follows the channel byte there. [VM control API](vm-control-api.md) has the rules for all streams.

**The status messages** `truncated` and `exit` are the same as [between the host and the guest](vm-control-api.md#frames).

**Text messages** are JSON, and only go between the client and the server:

| Message | From | Meaning |
| --- | --- | --- |
| `detach` | Client | The person leaves on purpose |
| `take` | Client | Make this client the writer |
| `role` | Server | You're now the writer, or a reader |
| `writer-held` | Server | Someone else is the writer |

**Each signal goes as [a call of its own](#signals-and-exit-codes),** apart from the stream. A full stream, or one that nobody reads, then can't hold it up.

**A browser** needs more than a session cookie, because other websites can open WebSockets too. The server compares the `Origin` header and asks for a ticket that works once.

### Position and replay

A position counts the bytes of standard output and standard error together, from 0. Messages have no number. Since a client knows how much output it has received so far, it also knows its position without one.

- **After a break,** the client connects again with its position as `offset`. It gets each byte once.
- **`attach` starts at 0.** Someone who comes later sees everything. With `--no-replay`, only new output appears.
- **The output of a fast command isn't lost.** The log exists before the stream does.
- **The guest agent looks for new entries** every 10 milliseconds.

**Input is different: afakt never sends it twice.** After a break, nobody knows whether the last keys arrived. Typing them again could run a command a second time. The person sees on the screen what arrived.

### Writers and readers

- **One client is the writer.** It can send input, sizes, and signals. If more than one person typed into a shell, their keys would mix.
- **All others are readers.** If a reader sends input, the server closes its connection with the WebSocket code `1008`.
- **When the last client leaves,** the server closes its stream to the guest. The command goes on, and its output goes to the log.
- **`attach --take`** makes you the writer. The one before you becomes a reader and gets a message.
- **The server keeps one stream to the guest** for each command, and copies the output to all clients. Only a client that wants older output gets a stream of its own, as long as it's catching up.
- **The guest allows three such extra streams** for a command. The next one fails with `too-many-readers`.

**A workload that a launcher [uses alone](launchers.md#exclusive-use) only has readers.** Its input and output belong to that launcher, for example to the program that controls an agent. A person's keys would disturb it.

## Detach from a command

| What happens | Effect on the command |
| --- | --- |
| You press the detach keys with `-i` and `-t` | It goes on |
| The connection breaks, or the terminal closes | It goes on. This is true for `exec` and `shell` |
| You press Ctrl-C with `-i` and `-t` | The program gets `INT` from its terminal, as usual |
| `afakt` gets a `SIGTERM` or a `SIGINT` with `-i` and `-t` | It goes on, as after the detach keys |
| Ctrl-C or a `SIGTERM` reaches `afakt` without both flags | `afakt` sends the signal, with a time of 3 seconds. If the command still runs after that time, the guest kills it and the programs that it started, except for those with a [session of their own](container-init.md#signals). It does that also if `afakt` has lost its connection by then. A second signal sends `KILL` at once |
| The input ends, as in `echo hi \| afakt workload exec -i …` | `afakt` closes the command's input 0.1 seconds later. Most programs end then. After a Ctrl-C or `SIGTERM` in that time or before, it leaves the input open |

**On Windows, a closing console arrives as `SIGTERM`.** `afakt` counts it as a terminal that's gone. The command then goes on.

**Leaving an `attach` doesn't change anything,** also at a main process. Without a terminal and an input, though, the writer's Ctrl-C and `SIGTERM` don't leave. At a command, they do what they do in `exec`. At a main process, they [stop the instance](lifecycle.md#stop-and-kill), and `attach` says so when it starts. A reader's Ctrl-C ends only their own view.

**The end of a connection never closes the input.** Only `[255, 0]` does. A program that reads from its input doesn't notice that its client is gone, and waits.

**`run` is different.** When the client of a foreground `run` stays disconnected for 30 seconds, the workload's command stops. [Workload lifecycle](lifecycle.md) has the reasons and the exact steps.

**Detaching and disconnecting look different to the host:**

- After the detach keys, the client sends `detach` and closes the connection. For `run`, this means that the workload goes on.
- After any other end, the server waits 30 seconds for the client to come back. Until then, `run` goes on, and a short break of the network doesn't stop it. After that, it's a disconnect. The time without a connection between the server and the worker doesn't count.
- Some clients vanish without closing the connection. To notice that, the server sends a WebSocket `Ping` every 10 seconds. The 30 seconds count from its last answer (proposed).
- Only the client that started the `run` matters. When someone with `attach` leaves, nothing changes.
- A break between the server, the proxy, and the guest isn't a disconnect, and the server keeps the client's connection in the meantime (proposed).

**A forgotten command runs until the main process of its container ends.** In a workload without a command, that's the end of its instance. The command also counts as use, which keeps afakt from [suspending](instances.md#idle-conversations) the instance. `view --execs` finds it, and `kill --exec` ends it.

## Signals and exit codes

`kill --exec` and the client can send `INT`, `TERM`, `HUP`, `WINCH`, and `KILL`. They go to the command and the programs that it started, but `WINCH` only goes to its first process. A program that started with `setsid` gets none of them, and one that a script started with `&` ignores `INT`. Once the first process has ended, signals have no effect. [Container processes](container-init.md#signals) has the details. With `-i` and `-t`, Ctrl-C reaches the program in the foreground and its children, as usual. A signal is a call of its own. It works without a connected client. The call can also say how long the guest waits before it sends `KILL`, up to 60 seconds.

| Exit code of `afakt workload exec` | Meaning |
| --- | --- |
| 0 to 255 | The one of the command |
| 2 | `afakt` stopped after Ctrl-C or a `SIGTERM`, or you left a command with a terminal. The message says what happened to the command |
| 128 plus N | Signal N ended the command |
| 137 | `KILL` ended the command. That's also how it ends when its container ends first and the instance goes on |
| 125 | afakt failed, the launcher couldn't apply the limits, or the instance ended or became `Lost` |
| 126 | The program exists, but can't run |
| 127 | The program or the working folder doesn't exist |

A command can return each of these codes itself. For 125 to 127, the message on standard error tells the cases apart. For 128 plus N, nothing does. [Container processes](container-init.md#limits-of-this-design) lists what else afakt can't tell.

## Logs of commands

The log of a command is a file on the guest's [system disk](container-filesystem.md), in a folder that containers can't see. The guest agent writes each piece of output there, and then sends it. The logs go with the instance, because the [system disk](vm-disks.md) belongs to it (proposed).

| Limit | Value | At the limit |
| --- | --- | --- |
| Output of one command | 16 MiB | The command goes on, and the guest agent drops the oldest 8 MiB. A client that asks for dropped output gets the status `truncated`, with the number of bytes that it missed |
| All logs of a workload | 512 MiB (proposed) | The guest agent deletes the oldest logs of ended commands. It starts with those that the host has read to the end |
| Time after the end | 10 minutes after the host has read the exit code | The guest agent deletes the log |

- **After that, `logs` answers `410 log-gone`.** The server still has the exit code.
- **The server doesn't store output** of commands, because it can contain anything. To keep it, send it to a file in [`/mnt/workload/output`](input-output.md), if the workload has that folder.
- **The total can't be too small for running commands.** With 16 at a time, they need 256 MiB at most. Main processes come on top, each with up to 16 MiB that wait for the host.
- **An entry on disk** is the channel byte, a length of three bytes, big-endian, and the contents of one write.

### Main processes

The output of a main process takes the same path, but the host stores it. People read that output after the virtual machine is gone. [Supervision](supervision.md#logs) describes these files. A limit of 16 MiB would cut off a long-running program after some days. For a main process, other rules apply (proposed). A launch is one, and so is the program that controls an agent's session:

- The guest agent deletes output that the host has confirmed. The log only has the rest.
- If 16 MiB wait for the host, the guest agent stops reading. The program then waits at its next write, as it would with a slow terminal.

## Files

`afakt workload fs` works with the files of any container in the workload. It takes the place of `docker cp`:

| Purpose | Verbs |
| --- | --- |
| Look | `list`, `stat`, `glob`, `grep` |
| Read | `read`, `read-many` |
| Write | `write-text`, `write-bytes`, `write-many`, `replace` |
| Copy from this computer | `upload`, `upload-many` |
| Change folders | `move`, `delete`, `create-directory`, `create-link` |

```bash
afakt workload fs read W /etc/os-release -c db
```

- **Paths start at the container's `/`,** and not at `/workspace`. For a relative one, it's the container's working folder.
- **A link can't lead out of the container.** [Container filesystem](container-filesystem.md#access-from-outside) says how the guest agent makes sure of that.
- **It runs as the run user.** Changing a file that belongs to root takes `debug`.
- **A copy can lack some entries.** A folder or more than one file arrives without each `.git` and without links that lead out, among others. The command then [prints the number of entries that it left out](../../../../../../requirements/command-line-tool/workload-commands/copy-files-out.yaml). [Workspace contents](../workspaces/contents.md#entries-that-stay-out) has the list.
- **It also works with a stopped container,** as long as the virtual machine runs. A finished one-off workload refuses it.

[VM control API](vm-control-api.md#files-and-repository-operations) has the calls and their limits. There's no verb yet that watches a folder.

## Changes

- **`afakt workload diff W`** compares the workspace with the commit that it started from. `--from REV` picks another commit. `--stat` and `--name-only` shorten the output. Without a repository in the spec, there's no such commit. The command still has to show [which files changed](../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml), also in a folder that a person copied in. Nobody has [designed that comparison](../workspaces/contents.md#at-the-end-of-a-workload) yet. Until it's built, the command fails and says so, and the requirement isn't met there.
- **`afakt workload diff W -c NAME`** compares the root filesystem of a container with its image, as `docker diff` does. A letter stands before each path: `A` for added, `C` for changed, and `D` for deleted.

## Terminals of the editor

`afakt workload editor` runs an editor in a container of its own. A terminal in it opens in the workload's container, as a command from `exec` (proposed). It has the same user, the same limits, and an audit record. Unlike other commands, it ends when somebody closes it. [Network ingress](network-ingress.md#terminals) describes the steps.

## Debug containers

A container in the preset `Strict` has no root and often no tools. `afakt workload debug` starts a second container next to it, with both. That doesn't change the image of the first one:

| Property | Value |
| --- | --- |
| Name | `debug-` and an ID |
| Image | afakt's [toolbox](container-images.md), with BusyBox, `strace`, `gdb`, `procps`, and `iproute2`. `--image` picks another. Both are read-only disks. Each boot [attaches the toolbox](container-images.md#downloads-that-remain-in-the-guest) (proposed). Another image follows when somebody asks for it (proposed) |
| User | Root, with the default 14 capabilities and `SYS_PTRACE` |
| Processes | Sees and can trace those of the target. `-c` picks the target |
| Files | Its own. Those of the target are in `/proc/1/root` |
| Network | The one of the workload, as for all containers |
| Landlock | None |
| End | It ends with its shell, and at the latest with the container that it looks into. The guest agent deletes it then |

- **It's the only command that gives a person root.** `workloads.debug` is a permission of its own, and by default only the owner of the workload has it. The permission makes the use visible, but it isn't a boundary. In a container with the [Docker add-on](add-ons.md), any command can become root through Docker's socket.
- **While a launcher uses the workload alone, it needs `--force`.** Its main use is an agent that hangs. Root can change everything that the agent does. The workload has the condition `Debugged` from then on, and the agents layer shows that in the launch's result.
- **The record comes first.** It has the image's digest too, and later the end and the exit code. Without a record, the container doesn't start.
- **It shares the process IDs of the target,** so it ends when process 1 there ends. A main process that crashes at once is hard to look into that way. A new workload [from a snapshot](snapshots.md#starting-from-one), with `hold` in its spec, helps then, because it runs without the command.

## Resource use

- **`afakt workload stats`** shows the CPU time, memory, and disk traffic of each container, and those of the whole virtual machine. The host measures the virtual machine itself. The numbers for containers come from the guest, and `stats` says so. It updates until you stop it, and `--no-stream` prints once.
- **`afakt workload top`** lists the processes of one container, with their IDs, users, CPU time, and commands. The guest agent reads them from `/proc`, so it also works when the image has no `ps`.

## When something fails

| What fails | What happens |
| --- | --- |
| **The client loses its connection** | The command goes on. `afakt` tries to connect again for up to 30 seconds. After that, it prints the `attach` command and exits with 125. A foreground `run` stops then, as [Detach from a command](#detach-from-a-command) says |
| **The server restarts** | The same |
| **The worker restarts** | Nothing. The proxy has its own connection to the server |
| **The guest agent crashes** | In the first version, the instance is `Lost` after 30 seconds, and `exec` exits with 125. See [VM init](vm-init.md#guest-agent-crashes) |
| **The connection to the guest breaks** | The client waits. After 30 seconds, the instance is `Lost`, and `exec` exits with 125 |
| **The main process ends** | The container ends, and all commands in it do too. `exec` exits with 137, or with 125 if the instance stops because of it |
| **containerd has no record of the command** | The guest agent adds an `exit` with `lost`, and `exec` exits with 125 |
| **The command doesn't read its input** | The input waits, for as long as the connection to the guest lasts. Other commands and calls go on (proposed) |
| **One client can't keep up with the output** | The server disconnects this client, and the others go on. It can connect again with its position (proposed) |

Errors of a start:

| Error | Cause |
| --- | --- |
| `workload-busy` | A launcher uses the workload alone, and `--force` is missing |
| `workload-exited` | The one-off workload has finished, and takes no more commands (proposed) |
| `container-not-running` | This container has stopped, and another one runs |
| `container-paused` | A [quarantine](containment.md#quarantine) has paused the container |
| `too-many-tasks` | 16 commands are running already |
| `task-exists` | This ID belongs to a different command |
| `landlock-unavailable` | The guest's kernel is too old. See [Container hardening](container-hardening.md) |
| `start-failed` | containerd couldn't start anything in the container. A missing program isn't this error. It gives the exit code 127 |

And of `attach` and `logs`:

| Error | Cause |
| --- | --- |
| `no-such-task`, `log-gone` | The ID is wrong, or the guest agent has deleted the log |
| `offset-beyond-log` | The log is shorter than that |
| `too-many-readers` | The command has three extra streams already |

## Compared with Docker and kubectl

The verbs come from Docker, and `-c` comes from `kubectl`. These commands do something different on purpose:

| Command | In afakt | In Docker | In `kubectl` |
| --- | --- | --- | --- |
| `exec` | Runs as the run user under Landlock, never as root. A finished one-off workload refuses it | Runs as the container's user | Runs as the container's user |
| `shell` | Exists | Doesn't exist | Doesn't exist |
| `attach` | Shows earlier output first. One writer, and `--take` | Shows only new output. Everyone can type | Shows only new output |
| `logs` | Also for one command | Only the container | Only the container |
| `debug` | A container of its own, deleted at its end | Mounts tools into a shell | A container that stays in the pod's record |
| `diff` | The workspace. `-c` compares a container | Compares a container | Compares a file with the cluster |
| `top` | Fixed columns, without `ps` in the image | Passes options to `ps` | Shows CPU and memory |
| `kill` | `--exec` reaches one command | Only the container | Doesn't exist |
| `fs` | Operations on files, from `list` to `upload` | `cp` | `cp` |

## In the first iteration

On `main`, only `exec`, `shell`, and `run` exist, and only for local workloads. [The path of a command](command-path.md) describes each step in the code.

- **The path** goes from `afakt` through the supervisor to the guest. The proxy and the server aren't part of it. The guest init starts each command with containerd's Go client and the launcher, as user 1000.
- **`run -it` gives the main process a terminal.** `afakt` turns raw mode on once the process has started, so Ctrl-C is a signal until then. After that, the terminal of the guest turns it into `INT`. The [launcher](container-init.md#the-launcher) continues a main process that stops. When `afakt` goes, the supervisor sends `HUP`.
- **The command `attach` is missing,** and [issue 628](https://github.com/tbhb-dev/afakt/issues/628) tracks it. After a disconnect, the command goes on, and nobody gets the rest of its output.
- **Ctrl-P and then Ctrl-Q end a `shell`** for now, and its login shell too if the workload answers. They can't leave a command running before [issue 628](https://github.com/tbhb-dev/afakt/issues/628) adds a way back to it. `exec` and `run` have no keys to leave them, and `--detach-keys` doesn't exist.
- **Logs don't exist yet.** The guest holds up to 16 MiB of output for a slow reader, and then the command waits.
- **Ctrl-C without a terminal** sends `INT`, then `KILL` after 3 seconds if the command still runs. Both also go to the programs that the command started.
- **afakt's own failures** have the exit code 1, or 2 after an interrupt. With [`run`](../../../../manual/reference/commands/afakt/afakt-workload-run.1.md#exit-status), it's 125 instead of 1.

## Open questions

- **How often does the host confirm the output of a main process?** The call is `confirmOutput`. The recommendation is one each second, or after each MiB. Both limits in [Main processes](#main-processes) depend on it.
- **Is 512 MiB right for all logs together?** The recommendation is to start with that. It's a quarter of the system disk.
- **Do `diff` and `fs` have the right defaults?** The recommendation is yes. `diff` shows the workspace, because that's what people want to see after a run. `fs` takes the workload first, like every other command here.
- **May a terminal of the editor start a command?** The request would come from the guest, and no other request from there starts anything. The recommendation is yes, as the only exception, if the editor has a container of its own. The server decides before the terminal starts. [Network ingress](network-ingress.md#open-questions) has the other choice.
- **Should commands in `Standard` have `sudo`?** The recommendation is yes, for workloads without an agent launch. See [Container hardening](container-hardening.md).
- **Does an agent's program need to open terminals of its own?** The recommendation is to test each harness first. See [Container hardening](container-hardening.md).
