---
type: RFC Page
title: Commands
description: Which program does what for run, exec, shell, attach, and a create from a repository, when the server stands between the command line and the workload.
x-afakt-id: 01mawqpb01fmct7qpk12m4s1e2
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
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Commands

## Which program does what

Every command goes through the server, on one computer too. A worker starts the supervisor, `afakt-workload`, which starts the workload proxy, `afakt-workload-proxy`. For afakt's own orders, the supervisor keeps a connection to the server, while the proxy keeps the [proxy-server connection](../0019-workload-trust-boundary/processes.md#connections-to-the-server) for commands and guest requests. From inside the virtual machine, the guest opens the one connection to the proxy. [The path of a command](../../engineering/architecture/workloads/command-execution.md#path-of-a-command) has the details. An **instance** is one boot of a workload.

| Command | Command line | Server | Worker, supervisor, and proxy | Guest |
| --- | --- | --- | --- | --- |
| `run` | Creates the workload and prints its output. Sends each signal as a stop. Returns the exit status. With `-t`, has the terminal | Checks permissions and writes the audit record. Records the workload, its instance, and a stop. Counts 30 s for a client that's gone. Deletes with `--rm` | The worker claims the instance and passes a stop on. The supervisor signals the main process and keeps its output, and sends `KILL` after `terminationGrace`. With `-i` or `-t`, the proxy passes the stream over the proxy-server connection | Runs the main process. Sends its output and delivers signals |
| `exec` | Requests a command. Sends input and signals. Prints output and returns the exit status | Checks permissions and writes the audit record. Gives the command its ID. Keeps the one stream to the guest and copies its output to the clients | The workload proxy passes the calls and streams over the proxy-server connection. The worker and the supervisor take no part | Runs the command and logs its output. Delivers signals. Sends `KILL` when `killAfter` is over |
| `shell` | As `exec -it`, with raw mode, the window's size, and the leave keys | As for `exec` | As for `exec` | Gives the shell a terminal, and sets its size |
| `attach` | Prints from a position. Types and sends signals if it's the writer. Has the leave keys | Checks the permission for the role. Writes a record. Says whether there's a terminal and an input. Allows one writer and copies output | As for `exec` | Sends the output from the position |
| `create --repo` | Makes the bundle of the checked-out commit and sends it (not designed) | Stores the bundle and records the workload | The worker fetches it, and the supervisor passes it to the guest | Unpacks it before the first container starts |

These rules hold for each command.

- **The command line never kills a command by itself.** It has no timer that kills. It sends `KILL` to the server at a second signal, and at an interrupt before a start has finished. It also does so for input that it couldn't read, or a shell that didn't get its terminal, because only the command line knows of those.
- **Each signal is a call of its own,** apart from the command's stream. A full stream, or one that nobody reads, then can't hold up a signal.
- **A lost connection isn't a signal.** The command line connects again with its position, for up to 30 seconds.
- **A second signal always returns.** The command line then waits at most 2 seconds for the server.
- **The command line can repeat a request that creates a workload or a command.** It has an `Idempotency-Key`, as the [design has for a request that changes something](../../engineering/architecture/08-crosscutting-concepts.md#idempotency-and-concurrency). If the connection breaks before the answer, the command line sends the request again with the same key, and gets the ID of what the first one made.

The code on main differs from this:

- **The use cases on main** send `KILL` from their own timer after `exec`'s 3 seconds, and after 10 seconds for a `SIGTERM` to `run`.

## `run`

The command line creates the workload and follows its first instance. The server has the output and the exit status of the main process, so `run` reads both from it.

**Command line:**

- It creates the workload. A signal doesn't cancel that request. After a first one, `run` waits for the answer, and then stops the instance and deletes the workload. A second one ends the wait, and `run` says that a workload may exist, and names `afakt workload list`.
- It prints each output stream from its own offset, and reads again from there after a break.
- At a first signal, it sends a stop for the instance, with `signal` `INT` or `TERM`. Then it goes on printing until the instance has ended.
- At a second signal, it sends the same stop with `terminationGrace` `0s`, waits at most 2 s for the server to take it, and returns. If the server hasn't taken it, `run` says that the workload may still be running, with its ID.
- It takes signals apart from writing output, so a pipe that nobody reads can't hold them up.

**Server:**

- A stop marks the instance. A later stop with a shorter time shortens it. Today, the server ignores a second stop.
- It stops the instance of a foreground `run` 30 seconds after the client that started it goes away. Somebody else's `attach` or `logs` doesn't count.
- With `--rm`, it deletes the workload when the main process has ended.

**Supervisor:** the main process gets the stop's signal, and `KILL` when `terminationGrace` is over. Because the supervisor keeps that time, the client and the server can go away meanwhile.

### `run` as main has it

Main has `afakt-next workload run`, in [`run.go`](https://github.com/tbhb-dev/afakt/blob/d4338b98636508aa9c4d6e228c58b06e9cae45a8/internal/modules/workloads/internal/cli/afakt/workload/run/run.go). A trial built the code of `d4338b986` on Linux and ran it against a stand-in server on a Unix socket.

| What happened | What `run` did |
| --- | --- |
| One Ctrl-C, `SIGTERM`, or `SIGHUP` | Sent one stop, read no more output, and returned 2 without the command's status |
| A second Ctrl-C while the server delayed its answer to the stop by 6 s | Nothing. It returned when the answer came |
| A server that never answered the stop | Returned 2 after 10 s, with a warning |
| Output that nobody read, and two Ctrl-C | Nothing. It didn't send a stop, and still ran 12 s after the second one |
| `SIGKILL` | Didn't send a stop. The workload keeps running |
| A failed request for output | Sent a stop at once, and returned 125 |
| Output into a pipe whose reader had gone | Sent a stop at its first write, and returned 125 |
| A Ctrl-C while the server hadn't answered the request that creates the workload | Returned 2 at once, without a stop, and said that the server may have created the workload |

Its stop lacks a signal. The command gets `TERM`, and not `INT`. By its code, `run` reads an answer that breaks off halfway again, up to 5 times without a byte. After an interrupt, it stops the workload and leaves it there, since main's API can't delete one. [Steps 4 to 6 and 15](steps.md) change these.

`signal.NotifyContext` explains the second row. It keeps catching signals after the first one, and drops them.

## `exec`

**Command line:**

- It asks the server for a command, which gives it an ID, and then opens the command's stream for that ID. A signal doesn't cancel that request. `exec` waits at most 2 s for the answer, and then sends `KILL` for the ID. [Before a command runs](signals.md#before-a-command-runs) has the rest.
- It passes input through. 0.1 s after its own input ends, it closes the command's input, unless a signal came first.
- Unless it has both `-i` and `-t`, a Ctrl-C or a `SIGTERM` sends the signal with `killAfter` `3s`, and stops the input. It then waits up to 4 s for the end. A status of 137 means `killed the command in the workload`, and another status means `the command in the workload ended`. Without one, `the command may still be running in the workload`.
- A second signal sends `KILL`, waits at most 2 s for the server to take it, and returns. If the server hasn't taken it, `exec` says that the command may still be running in the workload.

**Server:** it writes the audit record before the command starts. A signal never waits. For each command, the server keeps one stream to the guest and copies its output to every client, and it gives a silent guest up to 60 s before `exec` fails. When the last client leaves, it closes that stream, and the command goes on.

**Guest:** it keeps the time of `killAfter`, also without a connection.

## `shell`

`shell` is `exec -it` with the login shell of the run user, and the person's `TERM` and window size.

**Command line:**

- Raw mode starts once the shell runs. Until that moment, which can be some seconds away on a busy computer, Ctrl-C is still a signal, as in `exec`.
- It reads the keys apart from sending them. The leave keys then work while the shell takes no input.
- One loop takes the shell's end, the leave keys, a signal, and a terminal that's gone. Each of the last three leaves. To leave, the command line restores the terminal and sends `detach`. Then it prints how to get back.
- A leaving `shell` waits at most 0.25 s for an exit that the server has sent, and never for output that nobody takes.

A failed read of the terminal and the leave keys no longer differ, and leaving doesn't wait for an answer to a `KILL`.

**Server:** `detach` and a closed connection look the same for a shell: the shell goes on.

## `attach`

`attach ID --exec EXEC_ID` connects to a command. Without `--exec`, it connects to the main process of a container. It starts at position 0, or with `--no-replay` at the newest output. It has the leave keys and the same rules for a lost connection. Only the writer sends input, sizes, and signals.

The server's answer says whether the command or the main process has a terminal, and whether it takes input. [Changes to the API](signals.md#changes-to-the-api) has the fields. A main process with a terminal always takes input, but a command from `exec -t` without `-i` doesn't.

- **With both,** Ctrl-C is a key. Raw mode starts after that answer. A `SIGTERM` leaves, for a main process as for a command, and the instance goes on, because the design [doesn't change anything when somebody leaves an `attach`](../../engineering/architecture/workloads/command-execution.md#detach-from-a-command).
- **Without both,** the writer's Ctrl-C and `SIGTERM` do what they do in `exec` or `run`. At a command, a Ctrl-C sends `INT`, and `KILL` follows 3 s later. At a main process, it stops the instance.
- **At such a main process,** `attach` says so when it starts, in one line on standard error. The line names `afakt workload logs --follow ID` for somebody who only wants to look.
- **A reader's Ctrl-C** ends only their own view.
- **Before the answer,** a Ctrl-C ends `attach`. It doesn't create a command or a workload, and doesn't send a signal.

## `create --repo`

The command line makes the bundle and computes its size and digest, and the server stores it, with a limit of its own. If a read fails halfway, for example because the disk has a fault, the upload doesn't complete, and the server doesn't create a workload. It also refuses data with another size or digest. Because the guest fills the workspace before the first container starts, the script beside the main process goes. This RFC leaves `create --repo` out until it has its own design. No step here builds it.

## Packages

The names are those of [RFC 0018](../0018-module-layout/modules.md). Paths without a top folder are below `internal/modules/workloads`.

| What | Where |
| --- | --- |
| The command line of each command | `internal/cli/afakt/workload/run`, `exec`, `shell`, and `attach`, and `kill` for step 12 |
| Code for the stream, the position, the keys, and the terminal, for more than one command | A package for one job below `internal/`. `internal/cli` can import it, unlike the use cases in `internal/app` |
| The terminal and the signals of the system | `internal/platform/osdrivers/terminal` and `signals`, which the program package `afakt` hands to the commands |
| The use cases of the server | `internal/app` and `internal/domain`, with their tables in `internal/store` |
| The routes | `api/workloads/v1`, served by `internal/httpapi/workloads`, with the client in `sdk/go/workloads` |
| The supervisor's side | `internal/adapters/supervisor` and `vmprovider` |
| The workload proxy's side | `afaktworkloadproxy` and `internal/platform/serverlink` |
| The guest's side | `api/guest/v1` and `internal/guest` |
| The programs | `cmd/afakt-next`, `cmd/afakt-server-next`, `cmd/afakt-workload-next`, `cmd/afakt-workload-proxy-next`, and `cmd/afakt-worker-next` |
