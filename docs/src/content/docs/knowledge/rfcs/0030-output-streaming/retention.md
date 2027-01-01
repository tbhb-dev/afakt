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
| Age | 30 days after the end of the instance, `retention.logs` | Each `Newest` log of the instance |
| The limit of a container or an instance | While the log grows | The oldest segments of `Newest` logs |
| The limit for all `Newest` logs | At 90% of 8 GiB | `Newest` logs of ended instances, the one that ended first before the others |
| `af workload delete ID` | | Nothing on the server. A `Newest` log stays for the rest of its 30 days, and a `Whole` log with its task or conversation |
| `af workload delete --logs ID` | At once | All logs of all instances |
| `DELETE …/instances/{instance}/logs` | At once, also while the instance runs | What's stored and in memory. New output goes on after a gap `Deleted` |
| The end of an instance | | The task logs in the guest, with its system disk |
| The end of the last log on the server | | The host's files |

- **The setting `retention.output` from [Storage](../../engineering/architecture/workloads/storage.md#deletion-by-age) becomes `retention.logs`,** with the same 30 days. Beside `retention.outputImages`, which is about files, the old name would be a trap.
- **An earlier instance keeps its `Newest` logs for its own 30 days,** counted from its own end. `--instance` shows them.
- **A name can belong to a new workload after a delete.** The old log then needs the ID of its workload.
- **The row of a log stays after its last byte,** with its [size](#the-size-of-each-log) and state, and its gaps. The command says `The log of this instance was deleted after 30 days`. The row goes with the record of the workload.
- **Deletion takes at most 5 minutes.** The server marks the rows first, and from then on nobody can read them. Then it deletes the objects, and the rows of the segments last. After a crash, the next cleanup goes on.
- **`delete --logs` also reaches the host.** The worker deletes its files with the workload. In a deletion during the run, the supervisor deletes the files below the server's position when it starts the next one.
- **A backup of the server's data** can still have a deleted log. afakt doesn't change old backups.

## The logs of agents

**The transcripts of agents have to stay.** In print mode, a harness's standard output is the only source for the transcript, until afakt has an archive that's built from it. So for a log with `logs.keep: Whole`:

- **No age deletes it,** and no limit for a container, an instance, or all logs does either.
- **It has no cap of its own,** and no size ends the instance. Positions are 64-bit numbers, far past any run. Only the [speed limit](limits.md#a-flood) and the time limit of the launch bound what one run can print.
- **It goes with its agent.** When somebody [deletes the task or the conversation](../../engineering/architecture/agents/execution.md), the agents layer deletes the logs of its launches.
- **If the host can't pass it on, or (proposed) a disk is full, the agent waits.** Only a crash, or a [stop while the worker's disk is full](limits.md#backpressure), can still cost a part, and [the log doesn't look whole then](failures.md#outcomes). It doesn't lose the oldest part instead, because an agent could then flood its log until the record of its first steps was gone. A [stop while only the guest's disk is full](limits.md#backpressure) isn't allowed to cost a part either.
- **A person can still delete it,** and the gap says so.

**These logs can fill the store,** because nothing deletes them by itself. The alarm at 80% (proposed) is for that. Once there's an archive that has read a log to its end and confirmed it, the log can change to `Newest` and get an age. That's for the design of the archive.

## The size of each log

Agents' logs have no cap, to show what agents use. For that reason, the size has a record apart from the bytes (proposed):

| Where | What | Stays |
| --- | --- | --- |
| The log's row, and the list of logs of an instance | `bytes`, which is the log's last position, and `storedBytes`, which is what its segments take in the store | As long as the record of the workload, also after a deletion of the log |
| The launch's record, and `af agent result LAUNCH --json` | `logBytes` and `logStoredBytes` | As long as the record of the launch |
| The metric `afakt.agent.log.size`, a histogram in bytes, with the harness as its only label | One value when the log of an agent's run ends | As long as the collector keeps it |
| One line of the server's own log at the same moment | The ID of the launch, and both sizes | The same |

- **`logBytes` says how large the log grew.** It counts what the process wrote, also bytes that a gap stands for. `logStoredBytes` shows what the run cost the store.
- **The agents layer copies both** when it has read the log to its end for the result. For a run that a time limit ended [while it waited](limits.md#while-the-store-takes-no-logs), they follow the result (proposed). A log that ends `Incomplete` gives the size that the server knows.
- **The metric has no ID as a label,** as [observability-009](../../../../../rules/engineering/observability.yaml) says. One agent's size is in the launch's result and in the log line.
- **For a run that's under way,** the list of logs has the size so far.
- **A container that restarts has a log for each run,** and the list has the sizes of each one. That holds from [step 5](steps.md#steps), the first step that stores a log (proposed). The launch's `logBytes` and `logStoredBytes` add up those runs, and so do the metric and the log line (proposed).

## Limits that are settings

| Setting | Default |
| --- | --- |
| `retention.logs` | 30 days, or `forever` |
| `workloads.limits.logs.container_size`, for `Newest` | 50 MiB |
| `workloads.limits.server.logs_total`, the store for all logs | 1 TiB |
| `workloads.limits.server.logs_newest_total`, for all `Newest` logs | 8 GiB (proposed name) |
| `workloads.limits.server.logs_disk_free` | 10 GiB |
| `workloads.limits.server.logs_per_second` | 8 MiB |

A spec with `Newest` can set `logs.limits.containerSize` up to 1 GiB. A larger one doesn't make the host's log larger. The server refuses a `containerSize` together with `Whole` (proposed), and refuses `Whole` from anybody but the agents layer.
