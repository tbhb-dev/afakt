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
| Host | All `Newest` logs of an instance | 250 MiB | The oldest file of the largest of them goes. A `Whole` log doesn't count |
| Host | Speed for an instance | 50 MiB at once, and then 1 MiB a second | The program waits |
| Worker to server | One request | 1 MiB, one at a time for each log | The next one has the rest |
| Server | One segment | 1 MiB, or 60 seconds | The server stores it |
| Server | Speed for all instances | 8 MiB a second, and two writes to the store at once | The worker's request waits. The output stays on the host |
| Server | Segments in memory | 128 MiB for all logs | The server stores the fullest one before its time |
| Server | One container with `Newest`, `logs.limits.containerSize` | 50 MiB | The oldest segment goes |
| Server | One `Whole` log | None | Nothing |
| Server | All `Newest` logs of an instance | 250 MiB | The oldest segment of the largest of them goes |
| Server | Runs of one container with `Newest` | The newest 10 | The oldest run's log goes |
| Server | All `Newest` logs, `logs_newest_total` | 8 GiB | See [the store for logs](#the-store-for-logs) |
| Server | All logs, `logs_total` | 1 TiB in the store | The server takes no more output. The host keeps it |
| Server | Free space on the disk of the built-in NATS, `logs_disk_free` | At least 10 GiB | The same. See [when the disk fills](#a-full-disk) |
| Reader | One read without following | 64 KiB without another number, and at most 1 MiB | `more` is true |
| Reader | Readers that follow | 32 for each log, 256 in the server | The next one gets `TooManyReaders` |
| Reader | A reader that takes nothing | 30 seconds | The connection closes, and the reader can come back |

- **For a `Newest` log, the host keeps as much as the server.** More on the host wouldn't help, because the server deletes it anyway. Since a whole file goes at a time, the host has at least the newest 40 MiB. `logs.limits.containerSize` and its 50 MiB are from the approved [RFC-0019](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload). The number and the size of the files are as in [Supervision](../../engineering/architecture/workloads/supervision.md#logs).
- **The 512 MiB in the guest always suffice.** In the design, at most 16 commands run at a time, which take up to 256 MiB. The containers share the other half. With more than 16 containers, each log gets its part of that, so 2 MiB with 128 of them.
- **A limit for a container is for its runs together,** so a container that crashes in a loop can't get 50 MiB for each crash.
- **The store fits less raw output than its size.** Each entry is a line of JSON with `data` in Base64, which takes four thirds of the raw bytes plus about 110 bytes of JSON. With larger joined entries, 1 TiB fits at most about 750 GiB of raw output. Lines of 80 bytes, written more than 10 ms apart, take more room: around 380 GiB.
- **The limits in the spec** are `logs.keep` and `logs.limits.containerSize`. Only the agents layer sets `Whole`, and a `Whole` log takes no `containerSize` (proposed). Those for all workloads are settings of the server, under `workloads.limits.server`. Nobody can set the others.

## What limits an agent's log

Each limit on the way of an agent's output either cuts it, or slows the program. None that cuts it applies to an agent's log. The first column shows each limit of the earlier design or of `Newest` logs.

| Limit | For an agent's run |
| --- | --- |
| A size for one log, with the end of the instance there: 50 MiB for each container, or a `containerSize` of up to 1 GiB | Cuts or stops. **Taken off** |
| 250 MiB for an instance's logs on the host and in the server | Cuts. **Doesn't count a `Whole` log** |
| The newest 10 runs of a container | Cuts. **Not for `Whole`** |
| Age, and 8 GiB for all `Newest` logs with their cleanup | Cuts. **Not for `Whole`** |
| The limits of `main`, which are 64 MiB on the host, and 8 MiB, 12 MiB, and 320 parts in the server | Cuts. **Gone with the [switch](steps.md#steps)** |
| A full disk in the guest or on the host | Cut with a gap. **Now waits** (proposed), but a [stop](#backpressure) while the worker's disk is full can still lose the last output |
| The guest's 16 MiB for a task, and its share of 512 MiB with more than 16 containers | Slows. The program waits |
| The host's 50 MiB for a log | Slows, while the server is behind |
| 50 MiB at full speed, then 1 MiB a second | Slows. About 7 GiB of output fit into the longest time limit of 2 hours |
| 8 MiB a second into the server, for all instances | Slows, through the host's log |
| 1 TiB for all logs, 10 GiB of free disk, or a store that refuses writes | Slows. Nothing that's stored goes |
| The time limit of the launch, 30 minutes if the launch names none, and at most 2 hours | Not a limit on output. A run that waits can run into it, and ends as `TimedOut`. Its [message says so](#while-the-store-takes-no-logs). [The rest of its output](#backpressure) still goes into the log, while the worker's disk has room |
| A piece of over 32 KiB from the guest | Only a changed guest agent sends it, and the workload ends |
| 256 KiB for the answer and 16 KiB for errors in the launch's result. The adapters for Codex and `agy` skip a line over 2 MiB | Cut the result, and not the log. An answer over its limit fails the launch with `OutputTooLarge` |
| The [session's transcript](../../engineering/architecture/agents/execution.md#sessions-and-agent-start), for the standard output over the Agent Client Protocol (ACP) | Not a limit of this RFC. Draft RFC-0031 designs the transcript's store, and gives a transcript no size cap for now |

## Backpressure

Whoever is slow holds up the one before it, down to a place with room. Each step only reads what it can store:

1. **The store is slow:** the server reads the worker's request later. The output waits in the host's files.
2. **The host's files are full:** with `Newest`, the oldest one goes. The program doesn't notice. With `Whole`, the supervisor takes nothing more.
3. **The supervisor takes nothing, or has had its 1 MiB for this second:** the proxy stops reading the guest's stream.
4. **The task log is full:** the guest agent stops reading the pipe. The program then waits at its next write, as with a slow terminal.

**Calls and commands go on meanwhile.** Each stream of the guest's connection has a window of its own, and the connection's window has room for the windows together.

**After the process has ended, the limit on speed is off.** Up to 16 MiB can still be in the guest then, and a stop shouldn't wait for it. Today, the supervisor gives up on the rest 5 seconds after the exit. It now ends that wait only when nothing has arrived for 5 seconds, or when the time of the stop is over.

**A stop doesn't cost a `Whole` log its last bytes, while the worker's disk has room for them.** The host's log can be full then, because the server is away. From the stop on, the supervisor lets a `Whole` log grow past its 50 MiB, by what's still in the guest and the proxy, and by what the program prints before it ends. A full disk on the worker at the stop can lose the last output, and so can a crash. The log then [ends as `Incomplete`](log-format.md#a-log-that-lost-its-tail), and never as `Complete`.

**A full disk in the guest is another case.** A stop while only the guest's system disk is full, and the worker's has room, is neither a crash nor the accepted loss. A `Whole` log has to get each byte then. No part of this design says yet how the guest hands over what's still in the pipe without room to write it down first, and [step 10](steps.md#steps) has to solve that. The guest reports the size only once the pipes are empty, so a log that misses one of those bytes is never `Complete`.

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

**1 MiB a second is still 86 GB a day** on the host's disk, for a program that floods without an end. With `Newest`, the host and the server delete as they go, and never need more space. For an agent that floods, the server stores each byte, at most about 7 GiB of output in the longest time limit. The time limit of the workload ends it.

## The store for logs

**Logs get a bucket of their own,** `AFAKT_LOGS`, beside `AFAKT_CONTENT`. Both refuse a write when they're full. Today, both kinds of content share 512 MiB, and 43 loud workloads can keep the server from taking an input or the end of an instance.

**Its largest size is `logs_total`, 1 TiB.** That's far past what real runs should fill in weeks. With ten runs a day of 1 GiB each, it fills in about five weeks with lines of 80 bytes, and ten weeks with long lines. Nobody has measured how much a real run prints, and the [recorded sizes](retention.md#the-size-of-each-log) are there to show it. The server never deletes an agent's log to make room, and for that reason the store can fill.

| Level | What the server does |
| --- | --- |
| 80% of `logs_total`, or less than 20 GiB free on the disk (proposed) | Raises an alarm |
| 90% of the 8 GiB for `Newest` logs | Deletes `Newest` logs of ended instances, the one that ended first before the others, down to 80%. Their gaps say `Removed` |
| 100% of the 8 GiB | Takes no more `Newest` output. The hosts keep it, and drop their oldest |
| 100% of `logs_total`, or less than `logs_disk_free` on the disk | Takes no more output of any log. The host keeps it, as when the [server is away](failures.md#outcomes). Agents wait, and [no new one starts](#while-the-store-takes-no-logs) |

**A store full of `Whole` logs** stays full until somebody deletes agents or their logs, or raises `logs_total`. `AFAKT_LOGS` then refuses new writes, while `AFAKT_CONTENT` keeps taking inputs, results, and instance ends. Containers with `Newest` run on and drop their oldest host files with `Dropped` gaps. Agents wait once their host logs fill, until their time limit ends them. The server keeps each stored byte.

**Content and events keep their room,** because NATS sets the largest size of each bucket and stream aside when it makes it. A full `AFAKT_LOGS` takes nothing from them. A full disk of the server is [another matter](#a-full-disk).

**The end of an instance doesn't wait for its last log upload (proposed).** The worker reports the end on its own, and keeps the host's files and sends until the server has the log's `End`. An agent's launch gets its result after that, apart from a run that a [time limit ended while it waited](#while-the-store-takes-no-logs).

**The built-in NATS adds the log bucket's limit to the [budget for the other streams and buckets](../../../../../../../internal/platform/events/nats/streams.go).** Their reservations are:

| Bucket or stream | May use | Set by |
| --- | --- | --- |
| `AFAKT_EVENTS`, `AFAKT_EXTERNAL_EVENTS`, and `AFAKT_CONTENT` together | 832 MiB | `main` |
| `AFAKT_LOGS` | `logs_total`, 1 TiB | This RFC |
| `AFAKT_SESSION_CONTROL` and `AFAKT_SESSION_OUTPUT` | 256 MiB and 1 TiB | [RFC-0031](../0031-acp-sessions/storage.md#shared-streams), for the transcripts of sessions |

Together, that's 2 TiB and 1,088 MiB. The built-in NATS limit is 2 TiB and 2 GiB with the default `logs_total`. For each further bucket or stream of another design, the limit grows by its size. An outside NATS needs room for `logs_total` in the account's limit, times the number of copies. Without it, NATS refuses to make the bucket, and the server takes no logs.

## While the store takes no logs

At `logs_total`, with less than `logs_disk_free` free, or while the store refuses writes or fails for another cause (proposed), the server takes no output of any log. A person who runs an agent then learns why from the run itself.

**The server refuses a new agent launch.** At [admission](../../engineering/architecture/agents/execution.md#from-the-agent-to-the-result), it returns an error and doesn't create anything. A launch that it can only refuse later ends as `Refused`, with the same reason. The reason specifies the cause, and its message says what to do:

| Why the server takes no output | Reason | What to do |
| --- | --- | --- |
| The store holds `logs_total` | `LogStoreFull` | Delete logs of agents, or raise `logs_total` |
| Less than `logs_disk_free` is free on the disk | `LogDiskLow` | Free room on the server's disk |
| The store refuses writes after a [full disk](#a-full-disk) | `LogDiskLow` | Free room on that disk, and start NATS again |
| The store fails for another cause than disk room, such as a bucket that NATS refuses to make, or a NATS that doesn't answer | `LogStoreUnavailable` (proposed) | Look up the error in the server's log, and repair NATS |

Until [step 14](steps.md#steps), nothing deletes a log, and the message doesn't offer that. Workloads that aren't agents' runs start as before.

**A run that waits says so.** An agent's run waits for the store once its log on the host is full and the server takes no output. Its `state` stays, and its `reason` is `WaitingForLogStore`. `af agent view` and the [status of the launch](../../engineering/architecture/agents/spec/states.md) show it beside `Running`, so it doesn't look like an agent that thinks. The same reason shows for a run whose program has ended, while its result waits for the end of the log.

For this, the worker's request says that the host's log is full. As for `WorkerUnreachable`, the server works the reason out when somebody reads the launch. It goes once the server takes the run's output again.

**A time limit still ends it as `TimedOut`.** The message of the launch says `The time limit ended the run while it waited for the store for logs` (proposed). `af agent view` and `af agent result` show it. The worker's report of the end says that the program waited. The launch doesn't wait for the log's `End` then. Its result comes at once, and doesn't have an answer or the errors of the harness. The [sizes of the log](retention.md#the-size-of-each-log) follow later.

**What the program printed, and the host holds, reaches the log once the store has room.** Until then, a reader of the log sees this:

- The log is `Open`, and stops at the last position that the server has taken. It has no `End`, and no gap for the rest.
- A read that gets there says that [there's output still to come](reading.md#output-still-to-come): `more` is true, and `missing` is false if the part that the reader asked for has no gap. The last 200 lines are the last ones that the server has, and not the last ones that the program printed.
- `af workload logs` says on standard error that more is to come, and returns 0 if there's no gap (proposed). With `--follow`, it waits, and prints the rest when that arrives.
- `af agent logs` prints the same part, with `more` true in its JSON. The launch's reason or message tells why.

## A size larger than the disk

The second [trial](#trials-of-the-store) made a bucket of 1 TiB on a disk with 57 GiB free:

- **NATS doesn't compare the size with the disk.** The server started in some milliseconds, and made a bucket of 1 TiB, and one of 100 TiB. The number alone has no cost.
- **It compares the size with its own limit.** A bucket larger than what the server may use failed with the error 10047. After the limit became smaller than what existing buckets had set aside, the server still started, but an update of a small stream failed with the same error. When somebody lowers `logs_total`, the bucket has to shrink before the limit does (proposed). The trial didn't try that.
- **The sum works on a smaller disk.** A further trial ran NATS 2.15.3, the version in `go.mod`, on Linux, outside afakt's own code, with that sum, 2 TiB and 1,088 MiB, as the limit on a disk with 45 GiB free. The server made the four streams and two buckets of the sum and took a write in each, also after a restart. With 1 byte less, NATS refused the stream that the trial made last, with the error 10047. The limit is a count and doesn't reserve room on the disk. A small disk can fill long before the limit, and `logs_disk_free` stops the logs before that.
- **The start depends on what's stored, and not on the size.** With 8 GiB stored, a start took 10 ms after a clean stop, more than 2 minutes after the last write. Within those 2 minutes, it took up to 21 seconds, because NATS reads each message of that time again to find duplicates.
- **After a `SIGKILL` during writes,** a start with 8 GiB took 6 and 10 seconds in two tries, with the files still in the system's memory. NATS says that its index is outdated, and reads the whole store again. At that rate, a full 1 TiB takes 13 to 20 minutes, and longer from a cold disk. The server waits for it. Nobody has measured a store that large.

## A full disk

Here, the disk is the server's. A full disk in a guest or on a worker's host is among the [failures](failures.md#outcomes).

**The server takes no more output with less than 10 GiB free,** with the setting `logs_disk_free`. That keeps room for inputs, results, ends of instances, events, and the database. It works only with the built-in NATS, whose folder the server can see. For an outside NATS, somebody else has to watch its disk.

Other data can still fill the disk. In the trial, each write to a message file failed with the error for a full disk, and later writes worked again:

- **A failed write didn't get an answer.** Each write needs a time limit in the server.
- **Each stream that had a failed write refused all later ones,** also after there was room again, until NATS started again. That held for the logs, the content, and the events.
- **Reads went on,** and the earlier objects stayed, also after the restart.

For that reason, the alarm for a failed write says to free room and to start NATS again, which for the built-in one means the server (proposed). Meanwhile, output waits on the hosts and agents wait, and each agent's stored log stays. Nobody has filled a real disk, or tried the database beside the store. From the code of NATS 2.15.3, a server in a cluster turns JetStream off instead. Nobody has tried that.

## Trials of the store

The first trial ran the built-in NATS 2.15.3 on one Mac, with `SyncAlways` as in afakt, outside afakt's own code. It wrote objects at full speed for 10 seconds, and published an event of 1,000 bytes about 30 times a second beside that.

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

The second trial ran the same NATS on Linux, also with `SyncAlways` and outside afakt's own code, and wrote objects of 1 MiB. With 8 GiB stored, a start used up to 40 MiB of memory. In place of a full disk, `strace` made the writes fail.

**Nobody has measured** a disk that's slower than the Mac's, Windows, an outside NATS, a store over 8 GiB, or the whole path with real workloads. [Step 5](steps.md#steps) measures the store again with afakt's own code.
