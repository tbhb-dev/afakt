---
type: Architecture
title: Storage
description: Which disk belongs to whom, how the server stores copies, what gets deleted by age, and what that changes in the workspace designs.
x-afakt-id: 01mb1aazfhf7585exmjwf3bz7x
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [afakt, workloads, storage, architecture]
sidebar: {order: 1.6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storage

The [workspace designs](../workspaces/index.md) give the workspace its own suspend, resume, disk generation, stored copy, and home folder, and a resume creates a new workload. Now the workload lasts and moves between workers. **Suspend and resume belong to the workload.**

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
- **Only the newest copy ties a workload to a worker.** After the server confirms that copy, any fitting worker can run the next instance. The scheduler prefers the last one while it has a free slot and still has its copy.
- **The next instance may run on another hypervisor,** as the operator decided. It needs the same CPU architecture, because the programs on the disks only run on that one. Each pair of hypervisors needs [a trial](instance-trials.md) before the scheduler uses it.

The [stored format](../workspaces/suspend-and-resume.md#the-stored-format) changes in one way. The key, the tag, and the associated data of each chunk use the ID of the disk in place of the workspace's.

## Deletion by age

Disks fill up when nobody deletes old work. The operator wants afakt to delete by age, with a design of the whole now and builds in steps. They approved these times to start with:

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

Before a build adds one of these deletions, those files wait for somebody to delete them, as today's ruling says. Finished workloads come first, because those add up the fastest.

## Changes to the workspace designs

[Workspaces](../workspaces/volume.md) replaces the pages under `workspaces/`. These statements from them concern storage:

| Statement today | With this RFC |
| --- | --- |
| A workspace keeps `/workspace`, `/output`, and the home folder, on two writable disks | One disk for `/workspace`. The home folder and the [output](input-output.md) have disks of their own |
| The server suspends a workspace after the auto-suspend delay | An idle conversation [goes through stages](instances.md#idle-conversations), and the server gets its disks at the third |
| A resume creates a new workload with a new ID | The same workload gets a new instance |
| The server suspends an `exited` workload of type `empty`, or one whose creator asked for it | Only a conversation stops when idle. A one-off workload keeps its disks [for a while](#deletion-by-age) |
| The workflow `ParkWorkload` | Dropped. The workload stores its disks |
| Each launch of an agent gets a new home disk | A workload's home folder comes from the image once, at its first instance |
| A home folder never goes to another agent | Still true. A snapshot has a copy, and [only workloads without an agent](snapshots.md#starting-from-one) get it |
| A save that isn't confirmed stops a suspend, and the next `start` repairs the disks | The next instance repairs them |
| An attached workspace is `lost` with its workload | The workload becomes `Blocked`, and a person decides |
| The stored format uses one key for each workspace, and a delete of the workspace deletes it | One key for each disk. A delete of the workload deletes them all |
| A resume may run on any hypervisor | Unchanged, for the next instance. Saved memory only works on the same one |
| Files that a guest left run in the next workload of the same workspace, with the same rights | They run in the next instance of the same workload, and a conversation's rights can grow. See [Security](kept-files.md#added-rights) |
| A suspend drops changes to the root filesystem, `/tmp`, scratch volumes, and Docker's data | Everything on a disk comes back |
| Caches that a resume has to keep go in the workspace | Volumes on a disk come back. To keep caches out of copies, the second RFC needs a field |
| `/output` stays on the workspace disk, and its files leave as an archive at the end | The [output](input-output.md) has its own disk. Its files leave as an archive after each turn or at the end |

Those pages also use the workload states `exited` and `terminated`. The first becomes `Idle` or `Finished`.
