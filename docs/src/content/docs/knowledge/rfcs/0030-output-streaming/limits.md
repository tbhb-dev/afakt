---
type: RFC Page
title: Limits and floods
description: One set of limits from the guest to the reader, with what happens at each one. Also what a flood can't do.
x-afakt-id: 01mb81t6trecva5cv6khvxcy6j
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Limits, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Limits and floods

## One set of limits

Sizes are bytes of output, if the table doesn't say otherwise. On a disk and in the store, a log takes about a third more.

| Where | Limit | Value | When it's reached |
| --- | --- | --- | --- |
| Guest | One task log | 16 MiB, in two files | The program waits if somebody [holds the output](path.md#full-logs). Otherwise, the oldest 8 MiB go |
| Guest | All task logs | 512 MiB | The logs of ended commands go, the oldest first |
| Guest | Log of an ended command | 10 minutes after the host has read its exit status | The guest deletes it |
| Guest to host | One piece | 32 KiB | A larger one ends the workload, because only a changed guest agent sends it |
| Host | One log | 50 MiB, in 5 files of 10 MiB | `Newest`: the oldest file goes, also if the server doesn't have it. `Whole`: the program waits |
| Host | All logs of an instance | 250 MiB | `Newest`: the oldest file of the largest log goes |
| Host | Speed for an instance | 50 MiB at once, and then 1 MiB a second | The program waits |
| Worker to server | One request | 1 MiB, one at a time for each log | The next one has the rest |
| Server | One segment | 1 MiB, or 60 seconds | The server stores it |
| Server | Speed for all instances | 8 MiB a second, and two writes to the store at once | The worker's request waits. The output stays on the host |
| Server | Segments in memory | 128 MiB for all logs | The server stores the fullest one before its time |
| Server | One container, `logs.limits.containerSize` | 50 MiB, and for an agent's launch 1 GiB | `Newest`: the oldest segment goes. `Whole`: the instance ends with `OutputLimit` |
| Server | All logs of an instance | 250 MiB, without those with `Whole` | The oldest segment of the largest log goes |
| Server | Runs of one container | The newest 10 | The oldest run's log goes |
| Server | All logs | 8 GiB in the store (at most about 6 GiB of raw output) | See [the store for logs](#the-store-for-logs) |
| Reader | One read without following | 64 KiB without another number, and at most 1 MiB | `more` is true |
| Reader | Readers that follow | 32 for each log, 256 in the server | The next one gets `TooManyReaders` |
| Reader | A reader that takes nothing | 30 seconds | The connection closes, and the reader can come back |

- **The host keeps as much as the server.** More on the host wouldn't help, because the server deletes it anyway. Since a whole file goes at a time, the host has at least the newest 40 MiB. `logs.limits.containerSize` and its 50 MiB are from the approved [RFC-0019](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload). The number and the size of the files are as in [Supervision](../../engineering/architecture/workloads/supervision.md#logs).
- **The 512 MiB in the guest always suffice.** In the design, at most 16 commands run at a time, which take up to 256 MiB. The containers share the other half. With more than 16 containers, each log gets its part of that, so 2 MiB with 128 of them.
- **A limit for a container is for its runs together,** so a container that crashes in a loop can't get 50 MiB for each crash.
- **The 8 GiB of `AFAKT_LOGS` stores less raw output than its size.** Each entry is a line of JSON with `data` in Base64, which takes four thirds of the raw bytes plus about 110 bytes of JSON. With larger joined entries, 8 GiB in the store fits at most about 6 GiB of raw output. Short lines written more than 10 ms apart take more room, around 3 GiB of raw output for 80-byte lines.
- **The limits in the spec** are `logs.keep` and `logs.limits.containerSize`. Those for all workloads are settings of the server, under `workloads.limits.server`. Nobody can set the others.

## Backpressure

Whoever is slow holds up the one before it, down to a place with room. Each step only reads what it can store:

1. **The store is slow:** the server reads the worker's request later. The output waits in the host's files.
2. **The host's files are full:** with `Newest`, the oldest one goes. The program doesn't notice. With `Whole`, the supervisor takes nothing more.
3. **The supervisor takes nothing, or has had its 1 MiB for this second:** the proxy stops reading the guest's stream.
4. **The task log is full:** the guest agent stops reading the pipe. The program then waits at its next write, as with a slow terminal.

**Calls and commands go on meanwhile.** Each stream of the guest's connection has a window of its own, and the connection's window has room for the windows together.

**After the process has ended, the limit on speed is off.** Up to 16 MiB can still be in the guest then, and a stop shouldn't wait for it. Today, the supervisor gives up on the rest 5 seconds after the exit. It now ends that wait only when nothing has arrived for 5 seconds, or when the time of the stop is over.

## A flood

A program prints without a pause, by mistake or on purpose:

| Who | What they notice |
| --- | --- |
| The program | After 50 MiB, it gets 1 MiB a second. It runs on, and takes longer |
| Another container or command of the workload | Nothing, apart from the limit on speed, which the containers share |
| Another workload | Nothing in its own log. If others take the server's 8 MiB a second, its output shows later. The server goes round the instances, and takes one request from each |
| The server's database | One small transaction for each segment of 1 MiB, and not one for each line |
| Inputs, results, and ends of instances | Nothing. They have a [store of their own](#the-store-for-logs) |
| Change events | They take some milliseconds longer. Output itself doesn't cause events |

The program waits because the other choice is to drop most of what it prints, and people read a log to find the one line that matters. For a large amount of data, such as an archive, standard output of a container is the wrong way. [`/mnt/workload/output`](../../engineering/architecture/workloads/input-output.md) and `exec` don't have this limit.

**1 MiB a second is still 86 GB a day** on the host's disk, for a program that floods without an end. The host deletes as it goes, and never needs more space. The time limit of the workload ends it.

## The store for logs

**Logs get a bucket of their own,** `AFAKT_LOGS`, beside `AFAKT_CONTENT`. Both refuse a write when they're full. Today, both kinds of content share 512 MiB, and 43 loud workloads can keep the server from taking an input or the end of an instance.

| Level | What the server does |
| --- | --- |
| 80% of 8 GiB | Raises an alarm |
| 90% | Deletes `Newest` logs of ended instances, the one that ended first before the others, down to 80%. Their gaps say `Removed` |
| 100% | Takes no more output. The host keeps it, as when the [server is away](failures.md#outcomes). Agents wait |

**When `AFAKT_LOGS` holds only `Whole` logs,** the server has no `Newest` logs of ended instances to delete at 90%, because no limit removes a `Whole` log. Usage stays above 80%, and the server raises an alarm that no `Newest` logs remain to free space (proposed). At 100%, `AFAKT_LOGS` refuses new writes, while `AFAKT_CONTENT` keeps taking inputs, results, and instance ends. Containers with `Newest` run on and drop their oldest host files with `Dropped` gaps. Agent launches with `Whole` wait once their 50 MiB host logs fill, until their time limit ends them, or until an operator deletes old agents or logs or raises `workloads.limits.server.logs_total` and the NATS store limit.

**Content and events keep their room,** because NATS sets the largest size of each bucket and stream aside when it makes it. A full `AFAKT_LOGS` takes nothing from them. A full disk of the server is another matter.

**The end of an instance doesn't wait for its last log upload (proposed).** The worker reports the end on its own, and keeps the host's files and sends until the server has the log's `End`. An agent's launch gets its result after that.

The built-in NATS may use [1 GiB for everything](../../../../../../../internal/platform/events/nats/streams.go) today. That number has to grow with the bucket, or NATS refuses to make it.

## Trial of the store

The trial ran the built-in NATS 2.15.3 on one Mac, with `SyncAlways` as in afakt, outside afakt's own code. It wrote objects at full speed for 10 seconds, and published an event of 1,000 bytes about 30 times a second beside that.

| Writers | Size of an object | Stored in a second | An event took, median | 99% of events |
| --- | --- | --- | --- | --- |
| None | | | 5.3 ms | 17.9 ms |
| 1 | 1 MiB | 12.8 MiB | 9.5 ms | 20.9 ms |
| 2 | 1 MiB | 13.5 MiB | 8.6 ms | 18.5 ms |
| 8 | 1 MiB | 14.0 MiB | 8.6 ms | 19.3 ms |
| 8 | 128 KiB | 5.5 MiB | 9.2 ms | 17.7 ms |

- **More writers don't store more.** They only take more memory: the process had 130 MiB after the round with two writers and 567 MiB after the one with eight. The server writes only two at a time.
- **Larger objects store more than twice as much.** An object of 4 KiB took 11 ms, one of 128 KiB also 11 ms, and one of 1 MiB 50 ms. Segments of 1 MiB follow from that, in place of today's 128 KiB.
- **8 MiB a second leaves room,** because this disk had about 13 in all.
- **NATS refused a bucket larger than the rest of its limit,** with the error 10047.

Earlier trials had two more results. Every change event arrived while another stream got a flood, with up to 228 MiB of memory. Content that arrived in the object store at full speed delayed the answers about events. The limit on speed is for that second one.

**Nobody has measured** a disk that's slower than this one, Linux, Windows, an outside NATS, or the whole path with real workloads. [Step 5](steps.md#steps) measures the store again with afakt's own code.
