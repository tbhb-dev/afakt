---
type: RFC Page
title: Transcript storage and room
description: The streams of a fixed size that hold the transcripts of all sessions, how the size of each transcript is measured, how large the built-in store has to be, what happens when the store or its disk is full, and what deletes a transcript.
x-afakt-id: 01mb8h1ma5fh1bdyrpy1wme519
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:45:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, server]
sidebar: {label: Storage and room, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Transcript storage and room

The transcripts of all sessions share two JetStream streams of a fixed size. The room that NATS sets aside then doesn't grow with the number of sessions.

## Why not a stream for each session

NATS sets the largest size of a stream aside when it makes the stream, also while it's empty. In the source of NATS 2.15.3, the version in `go.mod`, `reserveStreamResources` adds `MaxBytes` to what's reserved. `checkBytesLimits` refuses a stream that doesn't fit into the rest of the store, with error `10047`.

A stream for each session would need a `MaxBytes` for each. That's a size cap on each transcript, and each session would take its full size from the store while its stream exists.

NATS doesn't set room aside for a stream without `MaxBytes`. Such a stream could fill the whole store. Past the store's limit, NATS refuses every write, also of a change event. A NATS account can also require a size for each stream. For these reasons, each stream keeps a limit.

## Shared streams

| Stream | Subject of one session | Size | What it holds |
| --- | --- | --- | --- |
| `AFAKT_SESSION_CONTROL` | `afakt.sessions.control.<session ID>` | 256 MiB | Control events |
| `AFAKT_SESSION_OUTPUT` | `afakt.sessions.output.<session ID>` | 1 TiB | Coalesced `update` envelopes |

- **NATS never removes a message from them.** Both use `discard: new`. A full stream refuses a write. Neither has a largest age or message count. Only the server removes messages, by a purge of one subject, and only for [a deleted task or conversation](#what-deletes-a-transcript).
- **Agent output never pushes out a control event,** because output has a stream of its own.
- **Each append sends the last sequence of its subject** in `Nats-Expected-Last-Subject-Sequence`. The stream's last sequence won't do, because other sessions move it. This [fences a stale owner](ownership-and-restarts.md#database-fencing-and-takeover).
- **A viewer's position stays the stream's sequence.** It rises with each event of a session, with gaps where other sessions wrote.

## Who enforces each limit

NATS limits the bytes of a whole stream. For one subject, it can only limit the number of messages (`MaxMsgsPer`), and events range from about a hundred bytes to more than 64 KiB. That leaves counting the bytes of each session to the server.

| Limit | Value | Who enforces it | When it's reached |
| --- | --- | --- | --- |
| All control events | 256 MiB | NATS | [A full store](#a-full-store) |
| All output | 1 TiB | NATS | The same |
| Control events of one session | 4 MiB | Session owner | The turn ends `Failed` with `TranscriptFull` |
| Output of one turn or one session | None | Nobody | The server only records its size |

## No size cap

**A transcript has no size cap for now.** The aim is to learn how much output agents produce before anyone picks a number. A large turn or session doesn't end a run, and old output stays. [Recording each size](#the-size-of-a-transcript) gives a later limit its numbers.

The shared streams and the server's disk are still finite, and [a full store](#a-full-store) or [a nearly full disk](#a-disk-with-little-free-room) stops new work. The cap of 4 MiB on one session's control events stays too, and it [ends a run](security-and-limits.md#lost-output-and-slower-programs).

## The size of a transcript

**Proposed: the size is the bytes of the envelopes that the server appends.** For each envelope, the session owner counts the length of the message's data once NATS confirms the append. It leaves out what NATS adds for each message. It also leaves out the prompt texts in `AFAKT_CONTENT`, whose sizes the `prompt` events hold.

- **Control events and output** each have a size of their own.
- **For each session and each turn.** An envelope of a turn has its `turn_seq`. One outside a turn, such as `created` or `ended`, counts only for the session, so a session can be larger than its turns together.
- **Kept in the database,** in `agent_sessions` and in a row for each turn in `agent_session_turns`. With the sizes, the session owner stores the last sequence of each of the two subjects that they include. It writes them at most once a second and when a turn ends, fenced by `owner_epoch`.
- **And once more as a session ends.** On every way that a session ends, its owner writes the sizes after it appends the last entry and before it gives up the session. That also counts what follows a turn, such as `ended`, and what came after the last timed write.
- **After a takeover,** the new owner reads only what came after those sequences, and adds it before it appends.
- **Proposed: an owner gives up a session in the same transaction as that last write.** A session of an owner that stopped or lost its lease then still has that owner set. The server that claims it counts the rest and writes the sizes before it gives the session up, also without a running turn.
- **Recorded from the first step that stores a transcript,** [Step `5b`](steps.md#ordered-build-plan).
- **Readable as long as the transcript.** The sizes go only when [a delete](#what-deletes-a-transcript) removes the session's records.

The operator reads them in two places:

1. **`af agent view ID`** shows the two sizes of each session, and with `--json` also those of each turn. The routes that it reads for a task and a conversation return them.
2. **Telemetry,** with proposed names. Identifiers never go into metric labels:

| Signal | Name | When | What it holds |
| --- | --- | --- | --- |
| Histogram (`By`) | `afakt.agent.turn.transcript.size` | A turn ends | The turn's size, with the labels `afakt.harness` and `afakt.transcript.stream` (`control` or `output`) |
| Histogram (`By`) | `afakt.agent.session.transcript.size` | A launch ends | The session's size so far, with the same labels |
| Log record | `agents.transcript.measured` | At both ends | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.agent_session.id`, the turn's number if it's a turn's size, and both sizes |

Both histograms have bounds at each power of 4 from 1 KiB to 16 GiB.

## How much room

| Stream or bucket | Set aside | From |
| --- | --- | --- |
| `AFAKT_EVENTS` | 256 MiB | `main` |
| `AFAKT_EXTERNAL_EVENTS` | 64 MiB | `main` |
| `AFAKT_CONTENT` | 512 MiB | `main` |
| `AFAKT_LOGS` | Set by draft RFC-0030 | Draft RFC-0030, for process output |
| `AFAKT_SESSION_CONTROL` | 256 MiB | This RFC |
| `AFAKT_SESSION_OUTPUT` | 1 TiB | This RFC |
| **Together, without `AFAKT_LOGS`** | **1,049,664 MiB** | |

- **The built-in store's size is the sum of its parts,** and no longer 1 GiB. Without `AFAKT_LOGS`, they're 1 TiB and 1,088 MiB together, and a limit of 1 TiB and 2 GiB covers them. [Step `5a`](steps.md#ordered-build-plan) sets that limit and makes the two session streams, without waiting for draft RFC-0030. The step of that RFC that makes `AFAKT_LOGS` adds its part to the limit.
- **The limit is a count, not disk space.** The server's disk needs room for what's stored, and not for the whole limit at once. A disk can fill long before NATS reaches its limit, which the server [watches for](#a-disk-with-little-free-room).
- **An outside NATS** needs an account with this room for each copy. With three copies, the two session streams take 3 TiB and 768 MiB.
- **Room for sessions.** No session sets output room aside. Below 90% of the control stream, 57 sessions at their cap of control events fit. Nobody has measured how large a usual transcript is.

**Prompt and message texts are in `AFAKT_CONTENT`,** up to 256 KiB each. Workloads use the same bucket, which keeps its size of 512 MiB. The database keeps a reference for each message and turn, and the content sweep has to count those, or it deletes the texts after a day. They're also the texts that the transcript's `prompt` events refer to. [Step `4c`](steps.md#ordered-build-plan) makes the sweep count them. A full bucket refuses a message with `507 ContentStoreFull`.

### A limit larger than the disk

**NATS 2.15.3 starts with a limit larger than the disk.** That follows from its source, where `EnableJetStream` takes the caller's limit unchanged. It derives a limit from the disk's free room when the caller gives none. Streams are no different. NATS compares each `MaxBytes` with that limit, never with the disk.

A trial ran the built-in server outside afakt's own code, on Linux with a 62 GiB disk that had 46 GiB free. With a limit of 1 TiB and 2 GiB, the server started, made the five streams of the table with their sizes, and took a write in each. It did the same after a restart, with 1,049,664 MiB set aside. With a limit of 4 GiB, NATS refused the stream of 1 TiB with error `10047`.

## A full store

The server reads the size of both streams every 5 seconds.

| Level of either stream | What the server does |
| --- | --- |
| Past 80% | Raises an alarm that says that deleting tasks and conversations frees room |
| Past 90% | Refuses a new task or conversation over the Agent Client Protocol (ACP), and a new message, with `507 TranscriptStoreFull`. It doesn't launch a conversation anew. Accepted tasks and running turns go on, and `Headless` doesn't change |
| Control stream past 95% | Doesn't start another turn over ACP, and ends each running one with `TranscriptStoreFull`. The rest of the stream is then for `turn_end`, `interrupted`, `detached`, and `ended` |
| NATS refuses an append | Ends that adapter: `Failed`, `TranscriptStoreFull` |

- **A full stream doesn't remove anything.** People can still read every stored transcript.
- **The other stores keep their room,** because NATS set it aside. Change events, inputs, and logs go on.
- **A task ends as with `TranscriptFull`.** For a conversation, the `Queued` messages wait, and the next launch starts once both streams are below 90%.

## A disk with little free room

**Proposed, as draft RFC-0030 has it for process output:** with little free room on the disk of the built-in NATS, the server refuses new launches. Running ones wait and say so. The server never removes what it stored to make room.

The server reads the disk's free room every 5 seconds. With less than 20 GiB free, it raises an alarm. With less than 10 GiB free, it takes no more output:

- **The server refuses new launches.** A new ACP task or conversation gets `507 TranscriptDiskLow`, and its message says to free room on the server's disk. A launch that the server can only refuse later ends as `Refused` with the same reason. The server still stores a message to a run that exists, which waits as `Queued`.
- **Running ones wait.** The session owner stops reading each adapter's output, and doesn't start another turn or launch. The guest's task log fills, and the program waits at its next write. It doesn't lose output. The deadlines for a silent turn, an ignored cancel, and a write to standard input don't run meanwhile. A cancel from `--interrupt` goes out once there's room.
- **They say so.** The run's `reason` is `WaitingForTranscriptStore`, which `af agent view` and the launch's status show beside its state.
- **A stop or a time limit still ends a run.** The owner reads on, and ends it [as at any other time](transport.md#ending-an-adapter-cleanly). The rest of the output then goes into the free room: what the guest hasn't passed on, and what the adapter prints before it ends. The message of a launch that a time limit ended says `The time limit ended the run while it waited for the store for transcripts`.
- **With room again,** the owner reads on.

A server restart interrupts a waiting turn like [any other](ownership-and-restarts.md#restarts-during-a-turn), and what the server hadn't stored goes with the instance. The server can't see the disk of an outside NATS, so somebody else has to watch it. Other data can still fill a disk. If NATS then refuses an append, the adapter ends, as in [the table for a full store](#a-full-store). This RFC has its own check, and no step waits for draft RFC-0030.

## What deletes a transcript

**Only deleting its task or conversation.** The end of a session, of a launch, or of a workload doesn't, and neither does an age, a size, a full store, or a full disk. [Storage](../../engineering/architecture/workloads/storage.md#deletion-by-age) already keeps transcripts until somebody deletes them.

The delete routes are in [the design for tasks](../../engineering/architecture/agents/tasks-and-conversations.md#routes). `main` doesn't have them yet. Without a command, only the API can free room, so [Steps `6e` and `11d`](steps.md#ordered-build-plan) add an `af` command that deletes a task or a conversation with its transcript.

Once the last launch has ended, the server:

1. marks the sessions deleted in the database, and from then on nobody can read them,
2. purges both subjects of each session,
3. removes the message and turn records, so that the content sweep deletes their texts, and then the session records.

After a crash, the next cleanup goes on from the mark. A purge frees the room in the stream at once.

## Trial of the streams

A trial ran the NATS library of `go.mod` on Linux, outside afakt's own code, with the sizes of `main`'s stream and buckets:

- With 1 GiB and streams of 4 MiB and 32 MiB for each session, NATS refused the sixth session with error `10047`.
- With 12 GiB, the sizes in [the table](#how-much-room) apart from 2 GiB for output, and 8 GiB for `AFAKT_LOGS`, were all set aside, 11,328 MiB, while the streams were empty.
- 20 sessions wrote to one shared stream. An append with a stale subject sequence got error `10071`. A purge of one subject below a sequence didn't remove another subject's messages.
- A full stream with `discard: new` refused a write of every subject with error `10077`, until a purge of one subject made room.

**Nobody has measured** the time to start NATS with much stored, also after a crash, the memory for thousands of subjects, the time of a purge in a large stream, a disk that fills, macOS, Windows, a NATS cluster, or an outside NATS.
