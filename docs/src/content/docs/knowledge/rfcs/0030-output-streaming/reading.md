---
type: RFC Page
title: Reading and following
description: The API routes, live output, slow readers, and the commands that print a log.
x-afakt-id: 01mb81t6v3ererw9pxyqzp2m6f
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Reading, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Reading and following

## Routes

| Route | Answer |
| --- | --- |
| `GET /api/v1/workloads/{id}/instances/{instance}/logs` | `logs`, a list with each log of the instance: container, run, state, first and last position, [`bytes` and `storedBytes`](retention.md#the-size-of-each-log), and gaps |
| `GET /api/v1/workloads/{id}/instances/{instance}/logs/{container}` | The entries of one log |
| `GET /api/v1/workloads/{id}/execs/{exec}/logs` | The same for a command, from the guest |
| `DELETE /api/v1/workloads/{id}/instances/{instance}/logs` | Deletes the stored logs of an instance |
| `POST /v1/workload-instances/{id}/logs/{container}` in the worker's API | Takes entries from the worker, and gives `nextOffset` and `storedTo` |

Both routes with entries take the same parameters:

| Parameter | Meaning |
| --- | --- |
| `offset` | Start at this position. Not together with `tail` or `since` |
| `tail` | Start this number of lines before the end |
| `since` | Start at the first entry from this time |
| `maxBytes` | The most bytes of output in the answer, up to 1 MiB. Not together with `follow` |
| `stream` | `Stdout` or `Stderr`. Without it, both |
| `follow` | Go on with live output until the log ends |
| `run` | The run of the container. Without it, the newest |

Without `offset`, `tail`, or `since`, the answer starts at position 0. If retention or a person removed the start, its first entry is a `Gap` at 0 with the reason and the size, and `missing` is true (proposed).

### The answer

It's the [entries of the log](log-format.md#entries), with a line before and a line after them:

```json
{"type":"Start","offset":4096,"first":0,"end":9216,"state":"Open"}
{"type":"Stop","nextOffset":9216,"more":false,"missing":false,"reason":"AtEnd"}
```

- **`Start`** says where the answer begins, which part of the log is there, and the state.
- **`Stop`** is always the last line. An answer without it broke off, and nobody takes it for a whole one. The reader goes on from the last byte that it has.
- **The reason of `Stop`** is `AtEnd`, `MaxBytes`, `LogEnded`, `ServerStopping`, `LogDamaged` (proposed, when a stored segment fails its digest check after the `200` stream has started), or `Waiting` (proposed, when [there's output still to come](#output-still-to-come)).
- **`missing` is also true** in an answer that gets to the `End` of an `Incomplete` log, such as one that [lost its tail](log-format.md#a-log-that-lost-its-tail) (proposed).
- **A read with `maxBytes` stops before a gap** if it has output by then, and the next one starts with the gap. Only output that afakt [passed on](path.md#room-for-harness-events) doesn't stop it, and isn't `missing`. The one text in an answer of `af agent logs` then never joins two parts.

| Error | When |
| --- | --- |
| `404 NotFound` | There's no such workload, instance, container, or command, or the caller may not see it |
| `410 LogGone` | The log existed, and [its time is over](retention.md) |
| `416 OffsetPastEnd` | The log has ended before this position |
| `429 TooManyReaders` | The log has 32 readers that follow, or the server 256 |
| `500 LogDamaged` | A stored segment fails its digest check before the response starts (proposed) |
| `503 LogStoreUnavailable` | The server can't read the store. What's in memory alone wouldn't be the whole answer |

**A reader can get past a damaged segment (proposed).** The `Stop` with `LogDamaged` has `missing` true, the last good offset in `nextOffset`, and in `resumeOffset`, which the `500` error has too, the first position behind that segment. `logs` reads on from `resumeOffset`. It says which bytes are missing and returns 1.

An offset after the end of an open log isn't an error with `follow`. The server waits until the log gets there. That happens when a reader saw output that the server hadn't stored before it restarted.

### Output still to come

An upload can stall, and then the host's files have more of an `Open` log than the server does. A read without `follow` then doesn't look like the end of the output (proposed):

- **The server counts an upload as stalled** while it [takes no log output](limits.md#while-the-store-takes-no-logs), or while the worker of the instance counts as unreachable. It can't rule out that the host's files have more.
- **An answer that gets to the last position of the log** then has `more` true, and its `Stop` has the reason `Waiting`. `nextOffset` is where to read on later. `Waiting` doesn't change `missing`: it's true if the part that the reader asked for has a gap, and false otherwise.
- **A reader that takes a log page by page stops at `Waiting`,** and doesn't ask again at once.
- **`logs` prints what it got.** It says on standard error that more output is still to come. Without a gap in that part, it returns 0.

```json
{"type":"Stop","nextOffset":9216,"more":true,"missing":false,"reason":"Waiting"}
```

## Following

1. **The reader asks with a position,** or with `tail`, and `follow`. A container of an instance that exists has an open, empty log from the start (proposed), because `run` follows from before the boot.
2. **The server sends what's stored from there,** segment by segment, and then what's in memory.
3. **After that, each new entry goes out as it arrives.** The reader can't tell the two parts apart, because both have the same entries and positions.
4. **During silence,** the server sends `{"type":"Alive"}` every 15 seconds. A reader that gets nothing for 45 seconds connects again with its position.
5. **When the log ends,** its `End` and a `Stop` follow. That also holds for an `End` that [the server writes itself](log-format.md#an-instance-that-ends-before-its-process-starts).

### How long it takes

| From | To | At most |
| --- | --- | --- |
| The program's write | The guest's log and the host's file | About 20 ms |
| The host's file | The worker's look | 100 ms |
| The worker's look | The next request | 500 ms, and nothing if the last one was longer ago |
| The request | The reader | The network |

**A line shows within 1 second** if the network is quick and no older output waits. The first line after a pause shows after about 0.1 seconds. Nobody has measured this. It follows from the waits.

### Slow readers

**A reader has a position in the server, and no queue.** Close to the end, its entries come from memory, which all readers of the log share. Further back, they come from the store, as for a reader that's new. Slow readers don't cost memory. They never hold up the program or the worker, and other readers don't notice.

| What happens to the reader | What it sees |
| --- | --- |
| It reads less than the program prints | Its entries get older, until it catches up |
| A limit deletes what it hasn't read | A `Gap` with the reason `Removed`, and then the oldest output that's left |
| It takes nothing for 30 seconds | The connection closes without a `Stop`. It comes back with its position, and has lost nothing that's still kept |
| The server stops | `Stop` with `ServerStopping` and the position |

In an earlier trial, a client got the same code for being too slow and for output that a limit had deleted. It couldn't tell the two apart. Here, the first one is a closed connection, and the second one is an entry.

**For a command from `exec`,** the server has one stream from the guest, and copies it to all clients. A client that's too slow reads from the guest's log, for which the guest allows [three more streams](../../engineering/architecture/workloads/vm-control-api.md#tunnels-of-tasks).

### What this replaces

- **The worker's short parts with growing waits,** the wait of up to 2 minutes, and the limit of 320 parts.
- **The look every 200 ms** of `logs --follow` and `run`, for each of two streams.
- **[Server-sent events](../../engineering/architecture/workloads/command-execution.md#routes-and-permissions)** for the logs of commands, a proposal that nobody has built. They would be a second format beside the one of the store. Lines of JSON are what RFC-0018 decided for messages.

With more than one server, later, the one that gets the worker's entries isn't always the one with the reader. Then the first one has to pass live entries on to the others. That belongs to the design of hosted mode.

## `af workload logs`

```sh
af workload logs --follow --tail 20 workload_01mb7f0000e008000000000001
```

| Option | Meaning |
| --- | --- |
| `-c NAME` | The container. Without it, the [default container](../../engineering/architecture/workloads/command-execution.md#choice-of-the-container) |
| `--exec ID` | A command in place of a container |
| `--instance NUMBER` | An earlier instance. Without it, the newest |
| `-p`, `--previous` | The run before the newest one |
| `-f`, `--follow` | Go on until the log ends |
| `--tail N`, `--since TIME`, `--offset N`, `--max-bytes N`, `--stream NAME` | As the parameters |
| `-t`, `--timestamps` | The time before each line |
| `--json` | One object. With `--follow`, each entry as a line |

- **Standard output goes to standard output, and standard error to standard error.** `--stream` takes lowercase values (`stdout` or `stderr`, proposed) and sends the API's `Stdout` or `Stderr`.
- **Without options, it prints everything that's kept.** [`workload-logs`](../../../../../requirements/command-line-tool/workload-commands/logs-command/workload-logs.yaml), an approved requirement, has a test with 1 MB in full. In a harness, or with `--json`, it's the last 200 lines and at most 64 KiB, and the answer says how to get more.
- **`--json` without `--follow`** prints one object with `schema_version`, `id` (the workload's ID, `workload_…`), the log's target, `first`, `offset`, `nextOffset`, `more`, `missing`, and `text`. In `text`, bytes that aren't UTF-8 become a replacement character, and the offsets still count the stored bytes.
- **The target of a container's log** is `instance` (`workload_instance_…`), `container`, and `run`. A command has only `exec` (`workload_exec_…`), because the server's record of it has the instance and the container (proposed).
- **`first` is the first position that's kept (proposed).** Above 0, it says that the start is gone, also when the last 200 lines didn't ask for it.
- **On a terminal,** control characters show as text. A file or a pipe gets the bytes unchanged.
- **After a lost connection,** it connects again with its position for up to 5 minutes, and prints each byte once. `run` and `exec` have [30 seconds](../0003-workload-commands/behaviors.md).
- **The exit status** is 0 after a log without a gap in the part that the person asked for. It's 1 with a gap, or if the log ended `Incomplete` there, and 2 after an interrupt. Ctrl-C ends only the view.

**Differences from Docker:** `logs` also works for one command and for an earlier instance, and after a `delete`. It returns 1 if something is missing. `--offset`, `--max-bytes`, `--stream`, and `--json` are new. Docker's `--until`, `--details`, and the short `-n` don't exist here. `--tail` and `--since` mean the same as [in Docker](https://github.com/docker/cli/blob/9e098b0f8257bfbb604cad944bc901c37d965686/docs/reference/commandline/container_logs.md).

`run` uses the same reader and prints each byte once. It fails if a gap comes up, and names the stream that has it. A log that ends `NotStarted` has no gap. `run` then reads the instance and returns its failure as on `main`, such as `workload ended with outcome failed (reason: ImageNotFound)`.
