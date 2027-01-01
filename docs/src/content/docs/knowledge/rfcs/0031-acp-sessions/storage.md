---
type: RFC Page
title: Transcript storage and room
description: The streams of a fixed size that hold the transcripts of all sessions, who enforces each limit, how large the built-in store has to be, what happens when it's full, and what deletes a transcript.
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

The built-in NATS may use [1 GiB](../../../../../../../internal/platform/events/nats/streams.go), and `main` already sets 832 MiB aside. A control stream of 4 MiB and an output stream of 32 MiB for each session would leave room for five sessions, until something removes their streams.

NATS doesn't set room aside for a stream without `MaxBytes`. Such a stream could fill the whole store. Past the store's limit, NATS refuses every write, also of a change event. A NATS account can also require a size for each stream. For these reasons, each stream keeps a limit.

## Shared streams

| Stream | Subject of one session | Size | What it holds |
| --- | --- | --- | --- |
| `AFAKT_SESSION_CONTROL` | `afakt.sessions.control.<session ID>` | 256 MiB | Control events |
| `AFAKT_SESSION_OUTPUT` | `afakt.sessions.output.<session ID>` | 2 GiB | Coalesced `update` envelopes |

- **NATS never removes a message from them.** Both use `discard: new`. A full stream refuses a write. Neither has a largest age or message count. Only the server removes messages, by a purge of one subject.
- **Agent output never pushes out a control event,** because output has a stream of its own. The server purges a control subject only for [a deleted task or conversation](#what-deletes-a-transcript).
- **Each append sends the last sequence of its subject** in `Nats-Expected-Last-Subject-Sequence`. The stream's last sequence won't do, because other sessions move it. This [fences a stale owner](ownership-and-restarts.md#database-fencing-and-takeover).
- **A viewer's position stays the stream's sequence.** It rises with each event of a session, with gaps where other sessions wrote.

## Who enforces each limit

NATS limits the bytes of a whole stream. For one subject, it can only limit the number of messages (`MaxMsgsPer`), and events range from about a hundred bytes to more than 64 KiB. That leaves counting the bytes of each session to the server.

| Limit | Value | Who enforces it | When it's reached |
| --- | --- | --- | --- |
| All control events | 256 MiB | NATS | [A full store](#a-full-store) |
| All output | 2 GiB | NATS | The same |
| Control events of one session | 4 MiB | Session owner | The turn ends `Failed` with `TranscriptFull` |
| Output of one session | 32 MiB | Session owner | The owner removes that session's oldest output |

- **Removing output.** The owner remembers where each 4 MiB of a session's output starts. Past 32 MiB, it writes the sequence below which output goes into `agent_sessions`, fenced by `owner_epoch`, and then purges the session's output subject below it. The newest 28 to 32 MiB stay.
- **A viewer behind that point** gets the close code for an evicted output cursor. The server compares the cursor with that sequence, because gaps in a session's sequences are normal.
- **A new owner counts again.** Before it appends, it reads its session's two subjects once, at most 36 MiB.

## How much room

| Stream or bucket | Set aside | From |
| --- | --- | --- |
| `AFAKT_EVENTS` | 256 MiB | `main` |
| `AFAKT_EXTERNAL_EVENTS` | 64 MiB | `main` |
| `AFAKT_CONTENT` | 512 MiB | `main` |
| `AFAKT_LOGS` | Set by draft RFC-0030 | Draft RFC-0030, for process output |
| `AFAKT_SESSION_CONTROL` | 256 MiB | This RFC |
| `AFAKT_SESSION_OUTPUT` | 2 GiB | This RFC |
| **Together, without `AFAKT_LOGS`** | **3,136 MiB** | |

- **The built-in store's size is the sum of its parts,** and no longer 1 GiB. Without `AFAKT_LOGS`, they're 3,136 MiB together, and a limit of 4 GiB covers them. [Step `5a`](steps.md#ordered-build-plan) sets that limit and makes the two session streams, without waiting for draft RFC-0030. The step of that RFC that makes `AFAKT_LOGS` adds its part to the limit.
- **The limit is a count, not disk space.** The server's disk needs room for what's stored, and not for the whole limit at once. A disk can also fill before NATS reaches its limit, which this RFC doesn't design.
- **An outside NATS** needs an account with this room for each copy. With three copies, the two session streams take 6,912 MiB.
- **Room for sessions.** 20 sessions at both limits of a session take 720 MiB. Below 90% of each stream, 57 such sessions fit. Smaller sessions take less room. Nobody has measured how large a usual transcript is.

**Prompt and message texts are in `AFAKT_CONTENT`,** up to 256 KiB each. Workloads use the same bucket, which keeps its size of 512 MiB. The database keeps a reference for each message and turn, and the content sweep has to count those, or it deletes the texts after a day. They're also the texts that the transcript's `prompt` events refer to. [Step `4c`](steps.md#ordered-build-plan) makes the sweep count them. A full bucket refuses a message with `507 ContentStoreFull`.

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

## What deletes a transcript

**Only deleting its task or conversation,** apart from the oldest output of a session past its 32 MiB. The end of a session, of a launch, or of a workload doesn't, and neither does an age or a full store. [Storage](../../engineering/architecture/workloads/storage.md#deletion-by-age) already keeps transcripts until somebody deletes them.

The delete routes are in [the design for tasks](../../engineering/architecture/agents/tasks-and-conversations.md#routes). `main` doesn't have them yet. Without a command, only the API can free room, so [Steps `6e` and `11d`](steps.md#ordered-build-plan) add an `af` command that deletes a task or a conversation with its transcript.

Once the last launch has ended, the server:

1. marks the sessions deleted in the database, and from then on nobody can read them,
2. purges both subjects of each session,
3. removes the message and turn records, so that the content sweep deletes their texts, and then the session records.

After a crash, the next cleanup goes on from the mark. A purge frees the room in the stream at once.

## Trial of the streams

A trial ran the NATS library of `go.mod` on Linux, outside afakt's own code, with the sizes of `main`'s stream and buckets:

- With 1 GiB and streams of 4 MiB and 32 MiB for each session, NATS refused the sixth session with error `10047`.
- With 12 GiB, the sizes in [the table](#how-much-room), and 8 GiB for `AFAKT_LOGS`, were all set aside, 11,328 MiB, while the streams were empty.
- 20 sessions wrote to one shared stream. An append with a stale subject sequence got error `10071`. A purge of one subject below a sequence didn't remove another subject's messages.
- A full stream with `discard: new` refused a write of every subject with error `10077`, until a purge of one subject made room.

**Nobody has measured** the time to start NATS with full streams of this size, the memory for thousands of subjects, the time of a purge in a 2 GiB stream, a NATS cluster, or an outside NATS.
