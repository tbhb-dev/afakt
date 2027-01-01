---
type: RFC Page
title: The log of a process
description: The entries of a log, what a position counts, the order of both streams, and how a gap or the end looks.
x-afakt-id: 01mb81t6t8f0rb6x9pbzvsqqah
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Log format, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The log of a process

## Entries

A log is a series of entries. Each one is a line of JSON, as `application/jsonl`. [RFC-0018](../0018-module-layout/api.md#streams) uses that for messages that come one after another.

```json
{"type":"Output","offset":0,"stream":"Stdout","time":"TIME","data":"Y29tcGlsaW5nCg=="}
{"type":"Output","offset":10,"stream":"Stderr","time":"TIME","data":"d2FybmluZzogb2xkCg=="}
{"type":"Gap","offset":23,"reason":"Dropped","size":10485760,"stderrSize":512,"midLine":["Stdout"]}
{"type":"End","offset":10485783,"reason":"Exited","leftRunning":false}
```

| Entry | Meaning | Fields |
| --- | --- | --- |
| `Output` | Bytes of one stream | `offset` of the first byte, `stream`, `time`, and `data` in Base64, at most 32 KiB before the encoding |
| `Gap` | Bytes that aren't here | `offset` of the first one, `reason`, `size`, and the part of that from standard error (`stderrSize`). `midLine` names each stream whose next byte is inside a line |
| `End` | The last entry | `offset`, which is the size of the whole output, the `reason`, and `leftRunning` |

- **The supervisor writes the entries once,** and everything after it passes them on. The server checks each one against its schema and doesn't change it. It writes a `Gap` of its own when it deletes something, and an `End` with `NotStarted` or `WorkerLost`.
- **`data` is always Base64.** Output can have any bytes, and a piece can end inside a character. That makes a log a third larger.
- **The supervisor joins pieces** of one stream that arrive within 10 ms, up to 32 KiB. A program that writes each letter alone then doesn't get an entry for each letter.
- **`time` is the host's clock** when the piece arrived. The guest's clock could be wrong or made up. `--since` and `--timestamps` use this time.
- **An entry doesn't say whether a line is complete.** A line can have any length. A program that reads lines of JSON from a log puts them together, with a limit of its own, and after a `Gap` with `midLine` it skips to the next line.

The format of Kubernetes' container runtimes, which [Supervision](../../engineering/architecture/workloads/supervision.md#logs) proposes, has a time and a stream for each line too. It has no place for a position, a gap, or the end. The server would need a second format for those.

## Positions

**A position counts the bytes that the process wrote,** on both streams together, from 0. The guest counts each byte as it reads it from the pipe, also one that it can't keep. That gives a gap its exact size, and the next entry its right position.

- **One byte has one position forever.** A repeated request or read at the same position gives the same bytes.
- **Each log counts for itself.** A new run of a container starts at 0. A position in a log isn't a position in a session's transcript.
- **With a terminal,** there's only standard output.
- **A reader of one stream uses the same positions.** It gets the entries of that stream, and the offset jumps over the other one.

**The order within a stream is exact. The order between the two streams is the one in which the guest read them.** A program writes to two pipes, and nothing tells the guest which write came first if both are there. If a program writes to both at almost the same time, those lines can change places.

## Gaps

| Reason | What happened | Is the log still `Complete`? |
| --- | --- | --- |
| `Dropped` | The host ran out of room for the log before the server took it, or a command printed more than the guest keeps | No |
| `NotWritten` | A disk in the guest or on the host was full. Never in a `Whole` log, which waits (proposed). A [stop while the worker's disk is full](#a-log-that-lost-its-tail) can cost such a log its last output, and no gap stands for it | No |
| `Removed` | The server had it, and a limit deleted it | Yes |
| `Deleted` | The server had it, and a person deleted it | Yes |
| `PassedOn` | The standard output over the Agent Client Protocol (ACP), which the transcript has | Yes |

**`Complete` means that everything arrived,** and a gap says what's left of it. A reader needs both. When somebody asks for the last 200 lines and the log lost its beginning, the answer has no gap, and the command succeeds. When somebody asks for everything, the gap is a part of the answer. The command then prints what's there and returns 1. Standard error says what's missing, and from which stream.

## The state of a log

| State | When |
| --- | --- |
| `Open` | More can come |
| `Complete` | The guest said how much the process wrote, and the server got each of those bytes. Or no process started, so there are none |
| `Incomplete` | A part never arrived, or nobody knows where the end is |

The guest sends the size of the output after the process has ended and its pipes are empty. Only that gives a log an `End` with the reason `Exited`. In each other case, the log ends where its known bytes end, which can be at 0:

| Reason of `End` | Who writes it |
| --- | --- |
| `NotStarted` | The server, when [an instance ends before its process starts](#an-instance-that-ends-before-its-process-starts). With startup containers, also the supervisor |
| `Exited` | The supervisor, when the guest has sent the last byte. That also holds after a stop |
| `GuestLost` | The supervisor, when the guest's connection ended first |
| `SupervisorLost` | The worker, when a process may have started and it finds the supervisor gone without an end in the host's log, or without a host log |
| `WorkerLost` | The server, when the instance counts as lost |

**A stop alone never makes a log incomplete.** The supervisor's record decides, and not the kind of the end. A log of 0 bytes with the reason `Exited` or `NotStarted` is `Complete`. That replaces today's state `Empty`.

### A log that lost its tail

A [stop while the worker's disk is full](limits.md#backpressure) can lose the last output of a `Whole` log. The log then ends in this way (proposed):

- **The supervisor tries to write until the time of the stop is over.** If the disk gets room before that, it writes on, and the log ends as after each stop.
- **If it has to give up on output that it couldn't write, it doesn't write an `End`,** also if a short line would still fit. Its own log may miss a line about it too.
- **The worker writes the terminal record:** an `End` with the reason `SupervisorLost`, as for each supervisor that's gone without an end in the host's log. A last line that's only half there doesn't count. Its `offset` is where the known bytes end. No `Gap` stands for the rest, because nobody knows its size. The log is `Incomplete`.
- **A follower gets that `End` and then a `Stop`** with the reason `LogEnded`, `more` false, and `missing` true, and its read is over.
- **Each answer that gets to the `End` of an `Incomplete` log has `missing` true,** also without a gap. To the server, this log looks like one whose supervisor crashed.
- **`logs` returns 1** and says on standard error that the log ended `Incomplete`, so output after its last position may be missing.

```json
{"type":"Stop","nextOffset":9216,"more":false,"missing":true,"reason":"LogEnded"}
```

[Step 10](steps.md#steps), which builds the stop of a `Whole` log, brings this.

## An instance that ends before its process starts

An instance can end before there's a supervisor, for example with an image that doesn't exist. No supervisor and no worker would then write an `End`, and `run` would follow forever. On `main`, these are the ways to an end without a process:

| When | Ways |
| --- | --- |
| Before a worker has claimed the instance | The image doesn't exist, or it's invalid (`ImageNotFound`, `ImageInvalid`). A stop or a delete. The removal of the worker that the instance waits for (`NoWorkerFits`) |
| After the claim, before a supervisor starts | A stop, the deadline, or the time to live. The server no longer has the input (`InputUnavailable`). The boot fails (`BootFailed`, `ImageNotReady`). The worker stops during the boot (`NotStarted`) |
| With a supervisor, before the process starts | The guest doesn't come up, the workspace doesn't get its files, or the container isn't created |

`main` already records whether a process may have started. The supervisor [writes a mark](../../../../../../../internal/modules/workloads/internal/adapters/supervisor/supervisor.go) after it has created the container and before it starts it, and the worker reports the mark with the end of the instance.

So each instance that ends has an `End` for its log (proposed):

- **The server writes `NotStarted`** in the transaction that ends an instance without a claim, or one whose worker doesn't report a mark. It does so also if no entry ever arrived. The log is `Complete`, with 0 bytes.
- **The log's row keeps that `End`.** The end of an instance then never needs the store for logs.
- **The server writes `WorkerLost` in the same way,** when a claimed instance counts as lost. That also holds for one that never booted, because the server doesn't know whether it did.
- **The supervisor doesn't write into a log before the mark,** so it can't disagree with the server.
- **The first `End` stays.** The server takes no entry after it.
- **With startup containers ([step 15](steps.md#steps)),** the mark comes before the first process of the instance, also a startup container's. The supervisor writes `NotStarted` for each container that never started.
