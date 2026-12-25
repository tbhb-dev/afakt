---
type: Architecture
title: The path of a command
description: How afakt workload exec reaches a process in a local workload, through the control socket, vsock, and containerd, with the limits and the ways it fails.
x-afakt-id: 01mafsfqeje8yr3jdpwcvhhxc0
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:43:48Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.346
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-24T08:13:19Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Path of a command, order: 26}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The path of a command

This page follows `afakt workload exec --local ID -- COMMAND` from the command line to the process in the container, and back. It's for people and agents who change that code. [How local workloads work](../../../../manual/explanation/workloads/index.md) introduces the parts.

`shell` takes the same path with a terminal. `delete` finds the workload in the same way, and then asks the supervisor to stop it.

![afakt sends the workload's key and the operation R over the control socket to afakt-workload, which opens a stream to afakt-guest-init over vsock. From then on, afakt and afakt-guest-init talk through that stream. The guest init has containerd start the launcher, which becomes the command. It writes the output to a file in /run and sends it back as frames. The exit status comes last.](./command-path.d2)

## Packages

| Package | Its part |
| --- | --- |
| `internal/bootstrap/localworkload` | Finds the workload and returns the exit status. Also passes on signals and input |
| `internal/adapter/outbound/vmprovider` | Both ends of the control socket: the client in `afakt`, and `Serve` in the supervisor |
| `internal/adapter/control` | Checks the key on each new connection |
| `internal/guest/rpc` | Sessions, streams, and frames. The supervisor, `afakt`, and the guest all use it |
| `internal/guest/pid1` | Receives requests in the guest |
| `internal/guest/runtime` | Starts the container and each command with containerd's Go client, and stores and replays output |
| `internal/guest/launch` | The launcher, which becomes the command in the container |

The last three describe the guest in the [VM image that afakt boots](vm-images.md#in-the-first-iteration). On `main`, the guest's code already has the [new protocol](vm-control-api.md#in-the-first-iteration), which this path doesn't use yet.

## Find the workload

Each workload has a folder in the [state directory](../../../../manual/reference/commands/afakt/afakt-workload.1.md#files). The folder's name is the first 24 hexadecimal digits of the SHA-256 hash of the workload's ID. It has these files, among others:

| File | Contents |
| --- | --- |
| `owner` | Empty. The supervisor has an exclusive `flock` on it for as long as it runs |
| `spec` | The launch record as JSON, with the workload's key. Only the user can read it |
| `exited` | The exit status of the main process, once it has ended. If the supervisor can't write it, it tries again every second |

On macOS, the supervisor's Unix socket is at `afakt/ID/control` under the temporary directory that `getconf DARWIN_USER_TEMP_DIR` prints. Here `ID` is the workload's folder name. The supervisor refuses to use a symbolic link for either folder (`afakt` or `ID`). It also refuses either folder if it belongs to another user or has a mode other than `0700`.

The supervisor's own log is `~/Library/Logs/dev.afakt/ID.log`. If `AFAKT_STORAGE_ASSETS` or `storage.assets` selects another folder for workloads, it's `supervisor.log` in the workload's folder. After a failed start, a copy stays as `ID.failed.log` in the folder for logs, or beside the workloads' folders if you selected another one.

`enter` refuses the command in four cases:

1. **No such workload.** The folder doesn't exist, or its record has another ID. A workload that a worker manages gets an error of its own.
2. **Lost.** `Lost` tries to take a shared lock on `owner`. If that works, the supervisor is gone, and `Lost` deletes the boot files that a killed supervisor leaves in the folder `boot`. If the `exited` file exists all the same, the error is the one for an ended workload.
3. **Still booting.** The `control` socket doesn't exist yet.
4. **Ended.** The `exited` file exists.

After the second check, `Adopt` checks the lock again. It reads the key from `spec` and makes the handle that the rest of the command uses.

Before the last check, `Await` sends the guest a `Health` request, and gives it 60 seconds to answer. It asks again if the supervisor doesn't listen or drops the request, for as long as the supervisor lives. A guest that closes the request at once is busy, which counts as an answer.

`exec` and `shell` never boot, stop, or delete a workload. Of the local commands, only `create` and `run` call `Launch`, which boots one. `delete` stops a live workload with `Kill`, and removes the folder of one without a supervisor with `DiscardLost`.

## Connect to the supervisor

The client connects to `control` and sends 33 bytes: the 32-byte key, then one byte for the operation.

| Byte | Operation |
| --- | --- |
| `R` | Open a stream to the guest |
| `S` | Shut down, and let the guest save its disks first |
| `K` | Kill the virtual machine at once. `delete` uses this |
| `F` | A command from a worker, for managed workloads only |

- **The key** is 32 random bytes, made by `create` for this workload. The supervisor gets it on standard input, so it isn't in the arguments or the environment. The comparison takes constant time.
- **After a wrong key,** the supervisor closes the connection without an answer.
- **A client has 1 second** to send the 33 bytes. At most 64 connections can be in that state, and others wait in the socket's backlog.
- **`R` waits until the guest is ready,** because the socket exists before the guest has booted. `S` and `K` work during the boot too.

For `R`, the supervisor opens a stream to the guest. Then it copies bytes in both directions, and doesn't read them. It keeps the key to itself: the guest gets only what comes after the 33 bytes.

## Cross into the guest

Each virtual machine has one vsock connection. At boot, the guest dials the host on port 29173. The supervisor accepts one connection within a minute and then closes the port. A second connection from the guest fails.

`yamux` divides that connection into streams, one for each call. Every 5 seconds, the supervisor checks whether the guest answers, and logs when that changes. Neither end closes the connection because the other one is silent, so commands wait. [A workload's guest stops answering](../../faults/guest-stops-answering.md) says what to do then. If the supervisor's process ends, macOS ends the virtual machine with it.

**Frames.** Every message on a stream is a 4-byte length, in big-endian order, and then a protobuf message of at most 65,536 bytes. It has three fields: `kind`, `data`, and `offset`.

| Kind | Direction | Data |
| --- | --- | --- |
| `v1/Exec` | To the guest, first | A `Request` as JSON, with the arguments and a random ID for the process |
| `stdin`, `eof` | To the guest | Input, and its end |
| `stdout`, `stderr` | From the guest | Output. `offset` is the number of the event, not a position in bytes |
| `exit` | From the guest | The exit status, as a decimal number |
| `done` | From the guest, last | Nothing. The call succeeded. `exec` has already stopped reading after `exit` |
| `error` | From the guest | A message. The call failed |

The guest runs 16 calls at a time. One of them is the container's main process, for as long as the workload lives. The guest closes a stream over that limit without a reason (tbhb-dev/afakt#632).

## Run it in the container

1. `runtime.Exec` creates `/run/exec-ID.events`. If the file exists, the process has already started. Then `Exec` skips the next two steps and only replays the file. That way, one ID can't start two processes.
2. It takes the container's spec, and has containerd start `/.afakt/bin/afakt-launch` beside process 1, as user 1000, without capabilities, with `no_new_privs` and `HOME`. The working folder for `runc` is always `/`. The launcher enters the command's folder, which is the main process's unless the request specifies one, and then becomes the command.
3. The output comes through containerd's pipes into the file as frames. When the first process of the command ends, the guest reads the rest for up to 1 second, and then adds the `exit` frame. What the command left running goes on, and the guest discards what it prints.
4. `replay` reads the file and sends each frame, from the event number in the request's `Offset`. `exec` always asks for every frame. At the end of the file it looks again every 10 milliseconds, until it has sent `exit`.

The process doesn't depend on the stream. If `afakt` goes away, the process goes on and its output still goes to the file. There's no command to connect to it again (tbhb-dev/afakt#628). The guest doesn't delete the files (tbhb-dev/afakt#629).

## Signals and input

- **A signal is a call of its own.** `Signal` asks containerd to signal the process. `afakt` retries for up to a second, because containerd may not have the process yet.
- **On Ctrl-C or `SIGTERM`,** `exec` passes the signal on and waits 3 seconds. Then it sends `SIGKILL`, and waits 1 more second.
- **While the request is still on its way,** the same signals end `exec` and `shell` at once, and close the connection. Until the request is through, `shell` keeps the terminal out of raw mode, so that Ctrl-C still sends a signal.
- **The end of the input is a call to containerd too.** The guest makes it after it has written the input to the pipe. A command with a terminal doesn't get an end of input this way.
- **The terminal size** goes with the start of the command. It doesn't change after that.

## Limits

| Limit | Value | Where |
| --- | --- | --- |
| Sending the key | 1 second | `Authenticate` in `control` |
| Sending the first frame | 1 second | `serveStream` in `rpc` |
| Waiting for a silent guest before a command starts | 60 seconds | `answerWait` in `localworkload` |
| Opening a stream to the guest, with the wait for a free place when 16 others are opening | 10 seconds | `openLimit` in `vmprovider` |
| One `Exec` call | 1 hour | `operationTimeout` in `rpc` |
| Calls at a time in the guest | 16 | `slotsPerPeer` in `rpc` |
| One frame | 65,536 bytes | `maxFrame` in `rpc` |

After an hour, the call can't read input anymore, and it ends as soon as output has to wait. The process goes on (tbhb-dev/afakt#630).

## When it fails

`exec` returns 1 for its own failures, or 2 after an interrupt. A command can return those too. The message on standard error tells them apart.

| What went wrong | What `exec` reports |
| --- | --- |
| No workload has that ID | `no such local workload` |
| The supervisor ended before the main process | `is lost: its supervisor is gone`, with the reason if its log has one, and the command that deletes the workload |
| The workload hasn't finished its boot | `still booting`, or no message: once the socket exists, `exec` waits up to 60 seconds |
| The guest or its supervisor doesn't answer for 60 seconds | `it's running and doesn't answer, so no command was started` |
| The main process has ended | `its main process has ended with status`, and the status |
| The workload ends by itself while the command runs | `the workload ended`, with the reason. `exec` waits up to 1 second for it |
| Someone deletes the workload, or kills its supervisor, while the command runs | `read length: EOF` |
| The guest already runs 16 calls | `read length: EOF` |
| The program doesn't exist, or can't run | The launcher's message, and 127 or 126 |
| The scratch disk is full | An error from the guest, or nothing: `exec` can hang (tbhb-dev/afakt#646) |

Arguments travel as JSON, so bytes that aren't UTF-8 arrive changed, and there's no error.

## Trust

- **On the Mac,** the key and the socket each have a private folder. Another process of the same user can read the key and connect to the socket.
- **From the guest,** `afakt` and the supervisor read frames that an attacker could have written. `rpc.Read` checks the length before it allocates memory, and refuses unknown fields.
- **In the guest,** `exec` and `shell` always run their command as user 1000. The supervisor itself runs one command as root at each boot, with the field `root` in `Request`. That command sets the owner of `/workspace`.

## Differences in the planned design

- **The connection from the guest,** called the guest connection, uses Transport Layer Security (TLS) 1.3 and HTTP/2, with JSON-RPC for control. That replaces `yamux` and these frames. See [Context and scope](../03-context-and-scope.md).
- **`afakt-workload-proxy`,** a separate process without rights, reads everything that the guest sends.
- **`afakt-guest-agent`** replaces `afakt-guest-init`, with s6 as the first process in the guest.
- **The launcher applies Landlock** in the container before it becomes the command. [Container processes](container-init.md) describes it.
- **The virtual machine stops when the main process has ended.** Today, it runs on until a `delete`, although `exec` refuses to work. A `start` then boots the workload again.
- **`catatonit` holds a container without a command open.** Today, that's `sleep infinity` from the image. A main process from the spec waits behind a small shell script at first, until the supervisor has connected to its output.
