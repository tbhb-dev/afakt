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

- **The supervisor writes the entries once,** and everything after it passes them on. The server checks each one against its schema and doesn't change it. It writes a `Gap` of its own when it deletes something.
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
| `NotWritten` | A disk in the guest or on the host was full | No |
| `Removed` | The server had it, and a limit deleted it | Yes |
| `Deleted` | The server had it, and a person deleted it | Yes |
| `PassedOn` | The standard output over the Agent Client Protocol (ACP), which the transcript has | Yes |

**`Complete` means that everything arrived,** and a gap says what's left of it. A reader needs both. When somebody asks for the last 200 lines and the log lost its beginning, the answer has no gap, and the command succeeds. When somebody asks for everything, the gap is a part of the answer. The command then prints what's there and returns 1. Standard error says what's missing, and from which stream.

## The state of a log

| State | When |
| --- | --- |
| `Open` | More can come |
| `Complete` | The guest said how much the process wrote, and the server got each of those bytes |
| `Incomplete` | A part never arrived, or nobody knows where the end is |

The guest sends the size of the output after the process has ended and its pipes are empty. Only that gives a log an `End` with the reason `Exited`. In each other case, the log ends where its known bytes end:

| Reason of `End` | Who writes it |
| --- | --- |
| `Exited` | The supervisor, when the guest has sent the last byte. That also holds after a stop |
| `GuestLost` | The supervisor, when the guest's connection ended first |
| `SupervisorLost` | The worker, when it finds the supervisor gone and the log without an end |
| `WorkerLost` | The server, when the instance counts as lost |

**A stop alone never makes a log incomplete.** The supervisor's record decides, and not the kind of the end. A log of 0 bytes with the reason `Exited` is `Complete`. That replaces today's state `Empty`.
