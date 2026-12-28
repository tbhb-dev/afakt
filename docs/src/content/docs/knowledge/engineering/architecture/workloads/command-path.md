---
type: Architecture
title: The path of a command
description: How afakt workload exec reaches a process in a local workload, through the control socket, the signed-in guest connection, and containerd, with the limits and the ways it fails.
x-afakt-id: 01mafsfqeje8yr3jdpwcvhhxc0
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.346
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-24T08:13:19Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Path of a command, order: 26}
x-afakt-relations:
  describes:
    - ../../../../../../systems/exec-command.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/failed-start-log.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-exit-status.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-input.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-interrupt.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-lost-output.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-no-answer.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-no-time-limit.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/interrupted-input.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/failed-connection.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/shell-command/shell-resize.yaml
    - ../../../../../../requirements/supervisor/command-limit.yaml
    - ../../../../../../requirements/supervisor/control-key.yaml
    - ../../../../../../requirements/supervisor/cut-input.yaml
    - ../../../../../../requirements/supervisor/exec-disconnect.yaml
    - ../../../../../../requirements/workload/lost-exit-status.yaml
    - ../../../../../../requirements/workload/not-root.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The path of a command

This page follows `afakt workload exec --local ID -- COMMAND` from the command line to the process in the container, and back. It's for people and agents who change that code. [How local workloads work](../../../../manual/explanation/workloads/index.md) introduces the parts.

`shell` takes the same path with a terminal. `delete` finds the workload in the same way, and then asks the supervisor to stop it.

![afakt sends the workload's key, the operation R, and an exec request over the control socket to afakt-workload. That checks it and calls exec on afakt-guest-init over vsock. The guest init has containerd start the launcher, which becomes the command, and answers. Then it opens a stream for the output and one for the input. The supervisor checks each frame of the output and passes it on to afakt. The exit status comes last.](./command-path.d2)

## Packages

| Package | Its part |
| --- | --- |
| `internal/app/workload` | Starts the command and returns its exit status. Also passes on signals and input |
| `internal/bootstrap/localworkload` | Puts the parts together, and takes the signals that `afakt` gets |
| `internal/adapter/outbound/terminaltool` | Reads the terminal in raw mode, and follows the size of its window |
| `internal/adapter/outbound/vmprovider/local` | Finds the workload |
| `internal/adapter/outbound/vmprovider` | Both ends of the control socket: the client in `afakt`, and `Serve` in the supervisor |
| `internal/adapter/control` | Both ends of a request on the control socket. The supervisor's end checks the key and the request |
| `internal/adapter/supervisor` | What the supervisor does with its guest, from the sign-in to the save of the disks |
| `internal/adapter/inbound/guestconn` | The host's end of the guest connection, with its limits |
| `internal/guest/hostconn` | The guest's end of it |
| `internal/guest/pid1` | Starts the guest, and signs it in |
| `internal/guest/runtime` | Starts the container and each command with containerd's Go client |
| `internal/guest/tasklog` | Holds the output of a command until the host has read it |
| `internal/guest/launch` | The launcher, which becomes the command in the container |

## Find the workload

Each workload has a folder in the [state directory](../../../../manual/reference/commands/afakt/afakt-workload.1.md#files). The folder's name is the first 24 hexadecimal digits of the SHA-256 hash of the workload's ID. It has these files, among others:

| File | Contents |
| --- | --- |
| `owner` | Empty. The supervisor has an exclusive `flock` on it for as long as it runs |
| `spec` | The launch record as JSON, with the workload's key. Only the user can read it |
| `exited` | The exit status of the main process, once it has ended. If the supervisor can't write it, it tries again every second |

On macOS, the supervisor's Unix socket is at `afakt/ID/control` under the temporary directory that `getconf DARWIN_USER_TEMP_DIR` prints. Here `ID` is the workload's folder name. The supervisor refuses to use a symbolic link for either folder (`afakt` or `ID`). It also refuses either folder if it belongs to another user or has a mode other than `0700`.

The supervisor's own log is `~/Library/Logs/dev.afakt/ID.log`. If `AFAKT_STORAGE_ASSETS` or `storage.assets` selects another folder for workloads, it's `supervisor.log` in the workload's folder. After a failed start, a copy stays as `ID.failed.log` in the folder for logs, or beside the workloads' folders if you selected another one.

`Enter` in `vmprovider/local` first looks for the `exited` file. If it exists, the main process has ended, and the error has its status. `Enter` looks again after the other checks, because the process can end meanwhile. It refuses the command in three more cases:

1. **No such workload,** because the folder doesn't exist or its record has another ID. A workload that a worker manages gets an error of its own.
2. **Lost.** `Lost` tries to take a shared lock on `owner`. If that works, the supervisor is gone, and `Lost` deletes the boot files that a killed supervisor leaves in the folder `boot`.
3. **Still booting.** The `control` socket doesn't exist yet.

After the second check, `Adopt` checks the lock again. It reads the key from `spec` and makes the handle that the rest of the command uses.

Before the last look at `exited`, `Await` sends the guest a `health` request, and gives it 60 seconds to answer. It asks again if the supervisor doesn't listen, for as long as the supervisor lives. An error counts as an answer. If the supervisor closes the connection without one, it may be from another version of afakt, and the error says how to delete the workload.

`exec` and `shell` never boot, stop, or delete a workload. Of the local commands, only `create` and `run` call `Launch`, which boots one. `delete` stops a live workload with `Kill`, and removes the folder of one without a supervisor with `DiscardLost`.

## Connect to the supervisor

First, the client connects to `control` and sends 33 bytes: the 32-byte key, then one byte for the operation.

| Byte | Operation |
| --- | --- |
| `R` | One request: `exec`, `attach`, `signal`, or `health` |
| `S` | Shut down, and let the guest save its disks first |
| `K` | Kill the virtual machine at once. `delete` uses this |
| `F` | A command from a worker, for managed workloads only |

- **The key** is 32 random bytes, made by `create` for this workload. The supervisor gets it on standard input, so it isn't in the arguments or the environment. The comparison takes constant time.
- **After a wrong key,** the supervisor closes the connection without an answer.
- **A client has 1 second** to send the 33 bytes. At most 64 connections can be in that state, and others wait in the socket's backlog.
- **`R` waits until the guest is ready,** because the socket exists before the guest has booted. `S` and `K` work during the boot too.

For `R`, the client then sends one JSON-RPC request of at most 64 KiB, and has 5 seconds for it. The supervisor checks it against the schema of the call. It refuses a command with more than 4,096 words. After an `exec` or `attach`, input and output use the same connection. For a main process that starts with `attach`, the provider sets `stdin`, `tty`, and `TERM` in `container.create` from `WorkloadSpec.Streams` (refusing `tty` without `stdin` before boot), and `attach` forwards an optional `tty_size` to `container.start` when the container has a terminal.

Every 50 milliseconds, the supervisor looks whether the client still has its connection open, and gives up the client's request if something killed the client, wherever the request waits.

## Cross into the guest

Each virtual machine has one guest connection. At boot, the guest dials the host on port 29173 over vsock and signs in with the certificate of this boot. [One connection for each boot](../../security/controls/one-connection-per-boot.md) describes that. The [control API](vm-control-api.md#in-the-first-iteration) describes the connection itself, with Transport Layer Security (TLS) 1.3, HTTP/2, and JSON-RPC.

- **The supervisor sends each call once.** A call to start a command has no time limit, and waits until its client leaves or the session ends. If the client leaves first, the supervisor sends the guest a [cancel](vm-control-api.md#cancel-and-time-limits).
- **The guest answers after the start.** It then opens a stream to the host for the output, and another for the input.
- **The supervisor checks each frame** before `afakt` gets it. On both connections, a frame has a header of 3 bytes, with the channel and the length, and then up to 32 KiB of data.

| Channel | Direction | Data |
| --- | --- | --- |
| Input, and its end | To the guest | Bytes, then a mark for the end |
| Terminal size | To the guest | JSON with the width and height |
| Output and error output | From the guest | Bytes |
| Status | From the guest, last | JSON with the exit code |

Every 5 seconds, or less often during a silence, the supervisor checks whether the guest answers. It logs when that changes, but silence alone doesn't end the connection, so commands wait. [A workload's guest stops answering](../../faults/guest-stops-answering.md) says what to do then. If the supervisor's process ends, macOS ends the virtual machine with it.

## Run it in the container

1. The guest takes the container's spec, and has containerd start `/.afakt/bin/afakt-launch` beside process 1, as user 1000, without capabilities, with `no_new_privs` and `HOME`. The working folder for `runc` is always `/`. The launcher enters the command's folder and then becomes the command. `afakt` names that folder in each request, and it's always `/workspace` (`workspaceDir`). Without a name, it would be the main process's.
2. The output comes through containerd's pipes into a log of up to 16 MiB in the guest's `/run`. When the log is full, the command waits for its reader.
3. When the first process of the command ends, the guest reads the rest for up to 1 second, without the time in which the log waits for its reader. Then it sends the exit code. What the command left running goes on, and the guest discards what it prints.

The process doesn't depend on its client. If `afakt` goes away, the process goes on, and nobody gets the rest of its output. There's no command to connect to it again (tbhb-dev/afakt#628). Its log goes away with the command.

## Signals and input

- **A signal is a request of its own,** on a new connection to the supervisor. `afakt` gives it 1 second. It doesn't need a second try, because `exec` only answers once the process runs.
- **On Ctrl-C or `SIGTERM`,** `exec` passes the signal on and waits 3 seconds. Then it sends `SIGKILL`, and waits 1 more second.
- **The guest signals the process group of the command,** so the programs that the command started get the signal too. [Container processes](container-init.md#signals) lists the exceptions.
- **The end of the input waits 0.1 seconds for a signal.** Ctrl-C on a pipeline also ends the program before `exec`, and that end can arrive first. After a signal, `exec` stops sending input, and leaves it open. Its error then says that the command got only a part.
- **Until the guest has answered the request,** the same signals close the connection, and `exec` and `shell` then send `SIGKILL` for the ID of the command. In the guest, that signal waits until the command has started. It can overtake the request, so after `no_such_task`, `afakt` sends it once more 100 milliseconds later. `afakt` gives up after 1 second in total, or at a second Ctrl-C or `SIGTERM`, and the command can then still run. `shell` keeps the terminal out of raw mode until then, so that Ctrl-C still sends a signal.
- **After a `SIGTERM`,** an open `shell` kills the login shell, because nobody can get back to it.
- **Ctrl-P and then Ctrl-Q leave a `shell`,** which then ends the login shell too. `afakt` looks for them in what it reads from the terminal, in the plain form and in the extended forms of `kitty` and `xterm` (`keyWatch`). The input goes to the workload beside that, so a shell that takes none doesn't keep `afakt` from seeing the keys. Up to 1,024 reads of the terminal can wait for the shell. `shell` waits at most 0.5 seconds for the workload to take that signal, and returns 2.
- **Only a message from `afakt` ends the input,** and never the end of the connection. For a command with a terminal, `afakt` doesn't send it.
- **`run -it` shares the terminal code of `shell`** (`console`). It turns raw mode on once the main process has started, and has no leave keys. If the read of the terminal fails, `run` stops waiting, and the supervisor sends the process `HUP`. It ignores a failed write, because the status says how the process ended.
- **The terminal size** goes with the start of the command. `shell` sends the size of the window again right after the start and on each change, one at a time, and skips a size that's out of date when its turn comes (`followSize`). If that fails, the shell keeps its old size.

## Limits

| Limit | Value | Where |
| --- | --- | --- |
| Sending the key | 1 second | `Authenticate` in `control` |
| Sending the request | 5 seconds | `requestTimeout` in `control` |
| Size of a request | 64 KiB | `MaxMessage` in `support/guestconn` |
| Waiting for a silent guest before a command starts | 60 seconds | `answerWait` in `app/workload` |
| Opening the streams of a command that has started | 60 seconds | `openTimeout` in `inbound/guestconn` |
| Killing a command after an interrupted start | 1 second | `abandon` in `vmprovider` |
| Holding back the end of the input | 0.1 seconds | `endDelay` in `app/workload` |
| Reads of the terminal that wait for a shell or for `run -it` | 1,024 | `copyInput` in `app/workload` |
| Killing a shell that nobody can get back to | 0.5 seconds | `killWait` in `app/workload` |
| Commands at a time | 64 | `maxCommands` in `supervisor` |
| Output that nobody has read yet | 16 MiB for each command | `tasklog` |

A command has no time limit. In a test with simulated time, one that had been quiet for 70 minutes still took 4 MiB of input and returned it (`TestQuietCommand`).

## When it fails

`exec` returns 1 for its own failures, or 2 after an interrupt. A command can return those too. The message on standard error tells them apart.

| What went wrong | What `exec` reports |
| --- | --- |
| No workload has that ID | `no such local workload` |
| The supervisor ended before the main process | `is lost: its supervisor is gone`, with the reason if its log has one, and the command that deletes the workload |
| The workload hasn't finished its boot | `still booting`, or no message: once the socket exists, `exec` waits up to 60 seconds |
| The guest or its supervisor doesn't answer for 60 seconds | `it's running and doesn't answer, so no command was started` |
| The main process has ended | `its main process has ended with status`, and the status |
| A command or shell returns 137 and `afakt` finds the main process's exit record within one second | `main-process-ends-first`, with the main process's status. `exec` and `shell` return 137 |
| `exec` returned 137 and the main process's exit record is missing or unreadable | The workload may have run out of memory. `exec` returns 137 and gives a command to check the guest's kernel log |
| The workload ends by itself while the command runs | `the workload ended`, with the reason (or `and its log doesn't say why` if its log has none). `exec` waits up to 1 second for it. For a VM failure, it adds `the guest's kernel may have crashed` |
| Someone deletes the workload, or kills its supervisor, while the command runs | `the connection to the guest was lost, and the command may still be running` |
| The guest closes the output stream without an exit status | `the workload lost the command's exit status, and maybe some of its output: its system disk may be full, and the command may still be running` |
| The guest returns an internal error, or closes the connection without an answer | `the command may have run in the workload, at least in part, so check what it did before you repeat it`, with the system disk hint for an internal error |
| 64 commands are open already | `too many commands are open: at most 64 can be at once` |
| The workload is from a version of afakt with another protocol | During the `health` check, `it may be from another version of afakt`, and the command that deletes the workload |
| The program doesn't exist, or can't run | The launcher's message, and 127 or 126 |
| The scratch disk is full | An error, also when only some of the output is missing. [A workload's system disk fills up](../../faults/system-disk-full.md) has the details |

Arguments travel as JSON, so `afakt` refuses bytes that aren't UTF-8, and the supervisor refuses a zero byte.

## Trust

- **On the Mac,** the key and the socket each have a private folder. Another process of the same user can read the key and connect to the socket.
- **From the guest,** `afakt` and the supervisor read messages and frames that an attacker could have written. [Limits on guest messages](../../security/controls/guest-message-limits.md) describes what they check.
- **In the guest,** `exec` and `shell` always run their command as user 1000. The host has no call for a command as root.

## Differences in the planned design

- **`afakt-workload-proxy`,** a separate process without rights, reads everything that the guest sends.
- **`afakt-guest-agent`** replaces `afakt-guest-init`, with s6 as the first process in the guest.
- **The launcher applies Landlock** in the container before it becomes the command. [Container processes](container-init.md) describes it.
- **`start` boots an exited workload again.** When the main process ends today, the supervisor records the status. It asks the guest to save before stopping the virtual machine.
