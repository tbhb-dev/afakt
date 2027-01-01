---
type: RFC Page
title: The path of output
description: Which output there is, and who stores, confirms, and deletes each byte from the process to the reader.
x-afakt-id: 01mb81t6sse5qvjsv6vx4cj474
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Path, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The path of output

## Which output there is

| Output of | Log | The server stores it | After the instance has ended |
| --- | --- | --- | --- |
| The main process of a container, with an agent's harness in print mode | One for each run of the container | Yes | In the stored log |
| A startup container (`initContainers`), a sidecar, and the container of an add-on | The same | Yes | The same |
| A command from `exec` or `shell`, also one that somebody gets back to with `attach` | One for each command, under the ID that the server gave it | No | Gone |
| A debug container | One, under its ID | No | Gone |
| A harness that speaks the Agent Client Protocol (ACP) | One for each run, with the standard error. The standard output goes to the session's owner | The standard error | The transcript has the rest |

- **A log belongs to a process,** and never to an agent's session. A session can have more than one launch, and a launch more than one session. The key is the workload, the instance, the container, and the number of the run, or the ID of the command.
- **Each [instance](../../engineering/architecture/workloads/instances.md#output) has its own logs.** They don't depend on the hypervisor or the worker, so the next instance can run somewhere else.
- **A restart of a container starts a new log,** whose positions begin at 0.
- **The output of commands stays in the guest.** Whoever started the command has it already. It can contain anything, such as a key that somebody looked at. A command whose output has to stay writes it to a file in [`/mnt/workload/output`](../../engineering/architecture/workloads/input-output.md).
- **Programs that a command leaves running** write to nowhere. The guest reads on for at most 1 second after the end of the command, and then closes the log. Its end says that something was still running (`leftRunning`). In a container's main process that can't happen, because its end ends every process there.

## Full logs

At a limit, either the program waits or some output goes. This design never drops new output, because the end of a log is what people need most.

| Way | For | While somebody has to take the output | When nobody can |
| --- | --- | --- | --- |
| **Newest** | Containers | The program doesn't wait for the server | The oldest goes, with a gap |
| **Whole** | The launches of agents | The same, until the host's log is full | The program waits |
| **Passed on** | Commands, and the standard output over ACP | The program waits for the one reader that it belongs to | A command: the oldest goes. ACP: the program waits |

`logs.keep` in the workload's spec is `Newest` or `Whole`, and `Newest` is the default. The agents layer sets `Whole`, and the server refuses it from anybody else, because a `Whole` log has [no cap](limits.md#what-limits-an-agents-log).

**A long session isn't cut in the middle of a message.** With `Whole` and over ACP, each byte stays until the one that needs it has it, apart from what a [failure](failures.md#outcomes) loses. With `Newest`, the host deletes whole files and the server whole segments. Each one ends after a full line, if a line ended in its last 64 KiB. The log says so if what's left [starts inside a line](log-format.md#entries).

## The path of a container's output

| Step | Holds it in | How much | Confirms to | Deletes it |
| --- | --- | --- | --- | --- |
| Guest agent | Files on the guest's [system disk](../../engineering/architecture/workloads/vm-disks.md), which containers can't fill by design | 16 MiB | Nobody. The pipe is empty after the read | When the host has taken it |
| Workload proxy | Memory | 1 MiB | Nobody | When the supervisor has taken it |
| Supervisor | Up to 5 files on the host for each log | 50 MiB | The guest: a byte in the host's file counts as taken | The oldest file, when it's confirmed or the log is full |
| Worker | Nothing of its own | One request | The supervisor, with the server's position in a small file | The folder, once the server has the end of every log |
| Server | Memory, and then segments of 1 MiB in the object store | 1 MiB in memory | The worker: two positions in each answer | `Newest`: at a [limit or by age](retention.md), or for a person. `Whole`: for a person, or with its agent |

1. **The guest agent** gets the output from containerd's pipes, and writes it to the task log before anything else. It sends each piece on the one stream that the proxy has open for the task.
2. **The proxy** checks the size of each piece and passes it on. It can't write files. With 1 MiB that the supervisor hasn't taken, it stops reading the guest's stream. Output then never blocks the pipe for another message, such as the end of a container.
3. **The supervisor** gives each piece its position and its time, and writes the [entry](log-format.md#entries). Each file begins with its first position and the number of bytes of each stream before it. Only the supervisor writes and deletes host logs.
4. **The worker** keeps the newest file open, and looks every 100 ms whether it has grown. It sends what's new in one request for each log. The next request starts when the answer is there, and at the earliest 500 ms after the last one.
5. **The server** checks the entries and adds them to the end of the log in memory. Readers see them from then on. It writes a segment at 1 MiB, 60 seconds after the segment's first byte, or at the end of the log.

**An answer of the server has two positions.** `nextOffset` is where the next request starts. `storedTo` is how far the store has the log. The object is in the store and its row is `available` at that point, and no earlier. The supervisor deletes only files below `storedTo`, unless the log is full.

**The last segment grows.** When the server writes it after 60 seconds and it isn't full, the next write replaces it with a larger one. All segments but the last then have about 1 MiB. The smaller object goes only after the larger one and its row are valid (proposed), so a write that fails doesn't cost a stored byte. A program that prints one line a minute for a month doesn't leave 40,000 objects behind.

**The server is the only one that knows how far a log is.** A worker that starts again sends from its oldest file, and if its offset doesn't fit, it gets `409` with the right one. If the host has already deleted what comes next, the worker sends a gap first. That replaces today's file with the sizes of all parts. The [claim](../../engineering/architecture/workloads/scheduling.md) on the instance stays the proof that this worker may write, also after the instance has ended and until its logs have their `End`. An older run of the worker can't.

## The path of a command's output

The output of a command doesn't go through the supervisor or the worker. It goes from the proxy over the [proxy-server connection](../../terms/proxy-server-connection.md) to the server, and from there to each client. [RFC-0003](../0003-workload-commands/commands.md) has the commands.

- **The command waits for the client that started it.** That client has a hold on the output. When the task log is full of output that this client hasn't read, the command waits. Each byte then arrives once and in order.
- **After a lost connection, the hold lasts 30 seconds,** as long as the client tries to connect again. Then it ends. From there on, the command never waits, and the guest keeps the newest 8 to 16 MiB.
- **A command that started detached has no hold.**
- **Other readers never hold anything up.** One that's too slow for what the guest keeps gets a gap.
- **Ten minutes after the host has read the exit status,** the guest deletes the log. The server keeps the exit status.

Somebody who comes back with `attach` or `logs` sees everything from the start, if the command printed less than 8 MiB. Otherwise, a gap with the exact size comes first, and then the newest output.

## Room for harness events

Every harness is to speak ACP later, and its events then reach the server over the same connection. This RFC doesn't design them, and leaves room in these places:

- **The one that takes the bytes confirms them.** For a container's output that's the supervisor. For standard output over ACP, it's the session's owner in the server. The guest deletes a byte when the one that it belongs to has confirmed it, and without a limit in time.
- **Standard output that's passed on stays in the count of positions.** Draft RFC 0031 designs the ACP tunnel. On that tunnel, the proxy sends channel `1` (standard output) straight to the session owner over the proxy-server connection, and passes channel `2` (standard error) to the supervisor. The proxy counts the channel `1` bytes that it sends, each one once also if it sends it again, and writes only that count on the proxy-supervisor message pipe (`outputPassedOn` with `total`, proposed), before the next standard error entry and before `outputEnd`. `total` is all standard output of the process so far. The supervisor advances the position by what `total` has grown, which is 0 for a replayed message, and writes a `Gap` with `PassedOn` and `stderrSize` of 0. The final position still matches the guest's count, the log stays `Complete`, and a read goes on behind it. A `PassedOn` gap is safe once the session's owner has confirmed its last byte. Until then the guest keeps the bytes, and the proxy holds `outputEnd` back, so the log can't be `Complete` earlier (proposed). [Step 2a](steps.md#steps) builds this count.
- **The transcript has a store of its own.** A program that prints without a pause can't push out what a person asked or allowed.
- **A reader of a session can follow in the same way:** a position, what's missing, and then live.
- **afakt never sends input twice,** whatever happens to the output.
