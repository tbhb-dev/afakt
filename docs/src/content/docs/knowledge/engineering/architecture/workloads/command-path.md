---
type: Architecture
title: The path of a command
description: How afakt workload exec reaches a process in a local workload, through the control socket, vsock, and containerd, with the limits and the ways it fails.
x-afakt-id: 01mafsfqeje8yr3jdpwcvhhxc0
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T22:47:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-22T22:47:00Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Path of a command, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The path of a command

This page follows `afakt workload exec --local ID -- COMMAND` from the command line to the process in the container, and back. It's for people and agents who change that code. [How local workloads work](../../../../explanation/workloads/index.md) introduces the parts.

`shell` takes the same path with a terminal. `delete` takes the first half of it.

![afakt sends the workload's key and the operation R over the control socket to afakt-workload, which opens a stream to afakt-guest-init over vsock. From then on, afakt and afakt-guest-init talk through that stream. The guest init runs ctr tasks exec. It writes the output to a file in /run and sends it back as frames. The exit status comes last.](./command-path.d2)

## Packages

| Package | Its part |
| --- | --- |
| `internal/bootstrap/localworkload` | Finds the workload and returns the exit status. Also passes on signals and input |
| `internal/adapter/outbound/vmprovider` | Both ends of the control socket: the client in `afakt`, and `Serve` in the supervisor |
| `internal/adapter/control` | Checks the key on each new connection |
| `internal/guest/rpc` | Sessions, streams, and frames. The supervisor, `afakt`, and the guest all use it |
| `internal/guest/pid1` | Receives requests in the guest |
| `internal/guest/runtime` | Runs `ctr`, and stores and replays output |

## Find the workload

Each workload has a folder in `local/`, inside the folder that `AFAKT_VM_ASSETS` names. The name is the first 24 hexadecimal digits of the SHA-256 hash of the workload's ID. It has these files, among others:

| File | Contents |
| --- | --- |
| `owner` | Empty. The supervisor has an exclusive `flock` on it for as long as it runs |
| `spec` | The launch record as JSON, with the workload's key. Only the user can read it |
| `control` | The supervisor's Unix socket |

1. `find` goes through every folder in `local/` and tries to lock `owner`. A supervisor that still runs has the lock. If `find` gets it instead, it **deletes the folder with its disks**. In this way, any `exec`, `shell`, or `delete` also cleans up after every other dead workload.
2. For the folder with the right ID, it calls `Launch`, the same function that `create` uses. `Launch` can't get the lock either, so it adopts the running supervisor instead of starting one.
3. To adopt it, `adoptKey` reads the key from `spec`. It also builds the record that it would write itself, and compares the two byte for byte. Any difference ends in `file already exists`.
4. `ready` sends health checks until one succeeds. **After 90 seconds it stops the workload,** even though this command didn't start it (tbhb-dev/afakt#564).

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
- **`R` waits until the guest is ready.** `S` and `K` work during the boot too.

For `R`, the supervisor opens a stream to the guest. Then it copies bytes in both directions, and doesn't read them. It keeps the key to itself: the guest gets only what comes after the 33 bytes.

## Cross into the guest

Each virtual machine has one vsock connection. At boot, the guest dials the host on port 29173. The supervisor accepts one connection within a minute and then closes the port. A second connection from the guest fails.

`yamux` divides that connection into streams, one for each call. Every 5 seconds, the supervisor checks the connection. A guest that doesn't answer within 5 seconds loses it, and the supervisor then stops the virtual machine (tbhb-dev/afakt#627).

**Frames.** Every message on a stream is a 4-byte length, in big-endian order, and then a protobuf message of at most 65,536 bytes. It has three fields: `kind`, `data`, and `offset`.

| Kind | Direction | Data |
| --- | --- | --- |
| `v1/Exec` | To the guest, first | A `Request` as JSON, with the arguments and a random ID for the process |
| `stdin`, `eof` | To the guest | Input, and its end |
| `stdout`, `stderr` | From the guest | Output, with its position in `offset` |
| `exit` | From the guest | The exit status, as a decimal number |
| `error` | From the guest | A message. The call failed |

The guest runs 16 calls at a time. One of them is the container's main process, for as long as the workload lives. The guest closes a stream over that limit without a reason (tbhb-dev/afakt#632).

## Run it in the container

1. `runtime.Execute` creates `/run/exec-ID.events`. It fails if the file exists. That way, one ID can't start two processes.
2. It runs `ctr tasks exec` in the task `job`, as user 1000. `ctr` is the command-line client that comes with containerd.
3. What `ctr` prints goes into the file as frames. When `ctr` exits, its status goes in as the `exit` frame.
4. `replay` reads the file and sends each frame. At the end of the file it looks again every 10 milliseconds, until it has sent `exit`.

The process doesn't depend on the stream. If `afakt` goes away, the process goes on and its output still goes to the file. There's no command to connect to it again (tbhb-dev/afakt#628). The guest doesn't delete the files (tbhb-dev/afakt#629).

## Signals and input

- **A signal is a call of its own.** `Signal` runs `ctr tasks kill` with the ID of the process. It retries for up to a second, because `ctr` may not have created the process yet.
- **On Ctrl-C or `SIGTERM`,** `exec` passes the signal on and waits 3 seconds. Then it sends `SIGKILL`, and waits 1 more second.
- **The end of the input waits for the process.** `ctr` loses an end that arrives before the process starts. After `eof`, the guest sends `SIGCONT` until it succeeds, which shows that the process is running, and only then closes the input. Guests from older images don't wait, so `exec` does the same check before it sends `eof`.

## Limits

| Limit | Value | Where |
| --- | --- | --- |
| Finding a guest that answers | 90 seconds | `launchLimit` in `vmprovider` |
| Sending the key | 1 second | `Authenticate` in `control` |
| Sending the first frame | 1 second | `serveStream` in `rpc` |
| Accepting a new stream in the guest | 5 seconds, or the supervisor stops the virtual machine | `StreamOpenTimeout` in `rpc` |
| One `Exec` call | 1 hour | `operationTimeout` in `rpc` |
| Calls at a time in the guest | 16 | `slotsPerPeer` in `rpc` |
| One frame | 65,536 bytes | `maxFrame` in `rpc` |

After an hour, the call can't read input anymore, and it ends as soon as output has to wait. The process goes on (tbhb-dev/afakt#630).

## When it fails

`exec` returns 1 for its own failures, which a command can return too. The message on standard error tells them apart.

| What went wrong | What `exec` reports |
| --- | --- |
| No live workload has that ID | `no such local workload` |
| Another build of `afakt`, or another assets folder, made the record | `file already exists` |
| The guest doesn't answer | `context deadline exceeded` after 90 seconds. By then, `exec` has stopped the workload |
| The workload stops while the command runs | `read length: EOF` |
| The guest refuses the call after a health check worked | `read length: EOF` |
| The scratch disk is full | An error from `ctr`, or nothing: `exec` can hang (tbhb-dev/afakt#646) |

Arguments travel as JSON, so bytes that aren't UTF-8 arrive changed, and there's no error.

## Trust

- **On the Mac,** the folder's permissions protect the key and the socket. Another process of the same user can read both.
- **From the guest,** `afakt` and the supervisor read frames that an attacker could have written. `rpc.Read` checks the length before it allocates memory, and refuses unknown fields.
- **In the guest,** every command runs as user 1000. `Request` has a `root` field that only the supervisor uses, to set the owner of `/workspace`.

## Differences in the planned design

- **The connection from the guest,** called the hop, uses Transport Layer Security (TLS) 1.3 and HTTP/2, with JSON-RPC for control. That replaces `yamux` and these frames. See [Context and scope](../../../../development/architecture/03-context-and-scope.md).
- **`afakt-workload-proxy`,** a separate process without rights, reads everything that the guest sends.
- **`afakt-guest-agent`** replaces `afakt-guest-init`, with s6 as the first process in the guest.
- **`afakt-container-init`** starts each command in the container, under Landlock, and writes its output. See [Building block view](../../../../development/architecture/05-building-block-view.md).
