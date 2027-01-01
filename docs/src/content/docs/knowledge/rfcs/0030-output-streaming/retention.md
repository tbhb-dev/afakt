---
type: RFC Page
title: Retention and deletion
description: How long a log stays, what deletes it earlier, and why an agent's log waits for its agent.
x-afakt-id: 01mb81t6whfrsvsyy6vngj8gm8
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Retention, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Retention and deletion

## What deletes a log

| What | When | What it deletes |
| --- | --- | --- |
| Age | 30 days after the end of the instance, `retention.logs` | Each log of the instance with `Newest` |
| The limit of a container or an instance | While the log grows | The oldest segments |
| The limit for all logs | At 90% of the store | `Newest` logs of ended instances, the one that ended first before the others |
| `afakt workload delete ID` | | Nothing on the server. The log stays for the rest of its time |
| `afakt workload delete --logs ID` | At once | All logs of all instances |
| `DELETE …/instances/{instance}/logs` | At once, also while the instance runs | What's stored and in memory. New output goes on after a gap `Deleted` |
| The end of an instance | | The task logs in the guest, with its system disk |
| The end of the last log on the server | | The host's files |

- **The setting `retention.output` from [Storage](../../engineering/architecture/workloads/storage.md#deletion-by-age) becomes `retention.logs`,** with the same 30 days. Beside `retention.outputImages`, which is about files, the old name would be a trap.
- **An earlier instance keeps its logs for its own 30 days,** counted from its own end. `--instance` shows them.
- **A name can belong to a new workload after a delete.** The old log then needs the ID of its workload.
- **The row of a log stays after its last byte,** with its size and state, and its gaps. The command says `The log of this instance was deleted after 30 days`. The row goes with the record of the workload.
- **Deletion takes at most 5 minutes.** The server marks the rows first, and from then on nobody can read them. Then it deletes the objects, and the rows of the segments last. After a crash, the next cleanup goes on.
- **`delete --logs` also reaches the host.** The worker deletes its files with the workload. In a deletion during the run, the supervisor deletes the files below the server's position when it starts the next one.
- **A backup of the server's data** can still have a deleted log. afakt doesn't change old backups.

## The logs of agents

**The transcripts of agents have to stay.** In print mode, a harness's standard output is the only source for the transcript, until afakt has an archive that's built from it. So for a log with `logs.keep: Whole`:

- **No age deletes it,** and the limits for an instance and for all logs don't either.
- **It goes with its agent.** When somebody [deletes the task or the conversation](../../engineering/architecture/agents/execution.md), the agents layer deletes the logs of its launches.
- **At 1 GiB, the instance ends** with the reason `OutputLimit`. Everything up to there stays. A run that prints this much has a fault, or wants to fill the store. If the oldest part went instead, an agent could flood its log until the record of its first steps was gone.
- **If the host can't pass it on, or a disk is full, the agent waits.** Only a crash can still cost a part, and [the log says so](failures.md#outcomes).
- **A person can still delete it,** and the gap says so.

**These logs can fill the store,** because nothing deletes them by itself. The alarm at 80% is for that. Once there's an archive that has read a log to its end and confirmed it, the log can change to `Newest` and get an age. That's for the design of the archive.

## Limits that are settings

| Setting | Default |
| --- | --- |
| `retention.logs` | 30 days, or `forever` |
| `workloads.limits.logs.container_size` | 50 MiB |
| `workloads.limits.server.logs_total` | 8 GiB |
| `workloads.limits.server.logs_per_second` | 8 MiB |

A spec can set `logs.limits.containerSize` up to 1 GiB. A larger one doesn't make the host's log larger.
