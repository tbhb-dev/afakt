---
type: Architecture
title: Storage
description: Which disk belongs to whom, how the server stores copies, and what gets deleted by age.
x-afakt-id: 01mb1aazfhf7585exmjwf3bz7x
x-afakt-architecture-status: draft
x-afakt-relations:
  derived-from: [../../../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [afakt, workloads, storage, architecture]
sidebar: {order: 1.6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storage

A workload has disks, and they last longer than each of its virtual machines. It can also move between workers with them. **Everything on a disk belongs to the workload,** including the [workspace](../workspaces/volume.md) and the home folder.

## Ownership

| Storage | Belongs to | Leaves the workload |
| --- | --- | --- |
| Root filesystem of each container, with `/tmp` and `/var/tmp` | Workload | Only as a copy, in a [snapshot](snapshots.md) |
| Home folder | Workload | The same |
| Other volumes on a disk, and data of add-ons | Workload | The same |
| [Output](input-output.md) | Workload | Its files, as a stored image. A snapshot leaves the disk out |
| [Input](input-output.md#input) | The instance | Never |
| The [workspace](../workspaces/volume.md) | Workload | Only as a copy, in a snapshot |
| Volumes in memory, and [saved memory](instances.md#idle-conversations) | The instance | With the instance |

## Stored copies

Each lasting disk has its own stored copy, version, and data key.

- **A workload saves all its disks together as one set.** Every writer stops, the guest syncs and unmounts, and the worker stores every disk before it publishes the list of the set. Without every disk on it, a list doesn't count. [A trial](instance-trials.md) has used this method with one machine and a local store, and hasn't tried afakt's own disks.
- **The set has one `disksVersion`,** and [each disk](instances.md#counters) keeps the number of the last set that included it.
- **The worker stores them at the end of each instance with a confirmed save.** For a suspended instance, the save comes once its memory goes. The worker's copy remains for a day after that, so that the next instance can start there without a transfer.
- **Only the newest copy ties a workload to a worker.** After the server confirms that copy, any fitting worker can run the next instance. The scheduler [prefers the last one](scheduling.md#a-pass-of-the-scheduler) while it has a free slot, still has its copy, and no other waiting work needs that worker more.
- **The next instance may run on another hypervisor.** It needs the same CPU architecture, because the programs on the disks only run on that one. Each pair of hypervisors needs [a trial](instance-trials.md) before the scheduler uses it.

The [stored format](../workspaces/suspend-and-resume.md#the-stored-format) changes in one way. The key, the tag, and the associated data of each chunk use the ID of the disk in place of the workspace's.

## Deletion by age

Disks fill up when nobody deletes old work, so afakt deletes by age. These are the times to start with:

| What | Counts from | Kept for | Setting |
| --- | --- | --- | --- |
| Saved memory | The suspension | 1 hour | `retention.memory` |
| The worker's copy of stored disks | The confirmed copy on the server | 24 hours, or less if the worker needs the room | `retention.workerDisks` |
| Disks of a finished workload | Its end | 7 days | `retention.finishedDisks` |
| Disks of an idle conversation | The end of its last turn | 30 days | `retention.conversationDisks` |
| A snapshot | Its creation, or the last start from it | 7 days. A workflow deletes its own earlier | `retention.snapshots` |
| The image of a workload's [output](input-output.md#stored-as-an-image) | Its creation, or its last use as input | 30 days | `retention.outputImages` |
| Output of a container | The end of its instance | 30 days | `retention.output` |
| Results, patches, transcripts, and the records of all objects | | Until somebody deletes the task, conversation, or workload | None |

- **These are settings of the server,** each a duration or `forever`.
- **`retention` in the spec sets another time** for the stored disks of one workload. Callers give it in the template, and can change it later. With `forever`, only a person's delete removes the disks.
- **`status.expiresAt` says when the disks go.** Each new message to a conversation starts the time again.
- **afakt never deletes disks that their workload still needs.** That covers a running or suspended instance, a `Blocked` workload, and a snapshot that a waiting workload starts from. Disks also wait until the server has the patch that belongs to them.
- **After that,** the workload is `Terminated` with the reason `Expired`, and the conversation's phase is `Expired`. People can still read its transcript. It takes no more messages, and the answer says why, because it can't go on without its files. A person starts a new conversation instead.

**When a worker runs out of room,** it first deletes copies that the server has too, the oldest first. Then it gives up saved memory and stores those disks.

Before a build adds one of these deletions, those files wait for somebody to delete them, as everything does on `main`. Finished workloads come first, because those add up the fastest.
