---
type: RFC Page
title: Storage
description: Which disk belongs to whom, how the server stores copies, what gets deleted by age, and what changes in the workspace designs.
x-afakt-id: 01mb1aazfhf7585exmjwf3bz7x
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, workspaces]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storage

The [workspace designs](../../engineering/architecture/workspaces/index.md) give the workspace its own suspend, resume, disk generation, stored copy, and home folder, and a resume creates a new workload. Now the workload lasts and moves between workers. **Suspend and resume belong to the workload.**

## Ownership

| Storage | Belongs to | Leaves the workload |
| --- | --- | --- |
| Root filesystem of each container, with `/tmp` and `/var/tmp` | Workload | Only as a copy, in a [snapshot](snapshots.md) |
| Home folder | Workload | The same |
| Other volumes on a disk, and data of add-ons | Workload | The same |
| [Output](input-output.md) | Workload | Its files, as a stored image. A snapshot leaves the disk out |
| [Input](input-output.md#input) | The instance | Never |
| The project's files in `/workspace` | The workspace of the workload | As a copy, in a snapshot. After a `delete` without `--discard`, the workspace itself |
| Volumes in memory, and [saved memory](workloads.md#idle-conversations) | The instance | With the instance |

A **workspace** is the project's files on one disk, with their source, the record of the hydration, and the patch. It has a start commit only if it comes from a repository. Only one workload at a time can use it.

## Stored copies

Each lasting disk has its own stored copy, version, and data key, and takes them along when its workload lets it go.

- **A workload saves all its disks together as one set.** Every writer stops, the guest syncs and unmounts, and the worker stores every disk before it publishes the list of the set. Without every disk on it, a list doesn't count. [A trial](trials.md) has used this method with one machine and a local store, and hasn't tried afakt's own disks.
- **The set has one `disksVersion`,** and [each disk](workloads.md#counters) keeps the number of the last set that included it.
- **The worker stores them at the end of each instance with a confirmed save.** For a suspended instance, the save comes once its memory goes. The worker's copy remains for a day after that, so that the next instance can start there without a transfer.
- **Only the newest copy ties a workload to a worker.** After the server confirms that copy, any fitting worker can run the next instance. The scheduler prefers the last one while it has a free slot and still has its copy.
- **The next instance may run on another hypervisor,** as the operator decided. It needs the same CPU architecture, because the programs on the disks only run on that one. Each pair of hypervisors needs [a trial](trials.md) before the scheduler uses it.

The [stored format](../../engineering/architecture/workspaces/suspend-and-resume.md#the-stored-format) changes in one way. The key, the tag, and the associated data of each chunk use the ID of the disk in place of the workspace's.

## Workspaces

A workload for a task or conversation makes a new workspace, unless its template gives the `id` of an existing one. **It keeps that workspace, also after its task has ended.** A reviewer never takes it over, and starts from a [snapshot](snapshots.md) instead, as the operator decided. When afakt deletes the disks of a workload by age, the workspace goes too.

- **A `delete` without `--discard` leaves the workspace behind,** as [today](../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-keeps-workspace.yaml). It's free then, and waits for a person who wants to go on with these files. No worker has to keep it.
- **A workspace that somebody prepared ahead of time is free too,** until the first workload takes it.
- **After a `delete`, it isn't free before the virtual machine has ended and the server has a copy of the disk.**
- **Another workload that takes a free workspace gets `/workspace` only.** Its home folder and root filesystem are its own.
- **`Lost` means that no copy of the disk exists.** The loss of an instance doesn't make a workspace `Lost`.

The workspace has no schema here, because its fields depend on the disks of the second RFC.

## Deletion by age

Disks fill up when nobody deletes old work. The operator wants afakt to delete by age, with a design of the whole now and builds in steps. They approved these times to start with:

| What | Counts from | Kept for | Setting |
| --- | --- | --- | --- |
| Saved memory | The suspension | 1 hour | `retention.memory` |
| The worker's copy of stored disks | The confirmed copy on the server | 24 hours, or less if the worker needs the room | `retention.workerDisks` |
| Disks of a finished workload, with its workspace | Its end | 7 days | `retention.finishedDisks` |
| Disks of an idle conversation | The end of its last turn | 30 days | `retention.conversationDisks` |
| A free workspace | The moment that it became free | 30 days | `retention.workspaces` |
| A snapshot | Its creation, or the last start from it | 7 days. A workflow deletes its own earlier | `retention.snapshots` |
| The image of a workload's [output](input-output.md#stored-as-an-image) | Its creation, or its last use as input | 30 days | `retention.outputImages` |
| Output of a container | The end of its instance | 30 days | `retention.output` |
| Results, patches, transcripts, and the records of all objects | | Until somebody deletes the task, conversation, or workload | None |

- **These are settings of the server,** each a duration or `forever`.
- **`retention` in the spec sets another time** for the stored disks of one workload, and for the workspace that it lets go. Callers give it in the template, and can change it later. With `forever`, only a person's delete removes the disks.
- **`status.expiresAt` says when the disks go.** Each new message to a conversation starts the time again.
- **afakt never deletes disks that their workload still needs.** That covers a running or suspended instance, a `Blocked` workload, and a snapshot that a waiting workload starts from. Disks also wait until the server has the patch that belongs to them.
- **After that,** the workload is `Terminated` with the reason `Expired`, and the conversation's phase is `Expired`. People can still read its transcript. It takes no more messages, and the answer says why, because it can't go on without its files. A person starts a new conversation instead.

**When a worker runs out of room,** it first deletes copies that the server has too, the oldest first. Then it gives up saved memory and stores those disks.

Before a build adds one of these deletions, those files wait for somebody to delete them, as today's ruling says. Finished workloads come first, because those add up the fastest.

## Changes to the workspace designs

Each row compares a statement of the pages under `workspaces/` with this RFC.

| Statement today | With this RFC |
| --- | --- |
| A workspace keeps `/workspace`, `/output`, and the home folder, on two writable disks | One disk, with `/workspace`. The home folder stays with the workload, and the [output](input-output.md) has a disk of the workload |
| A workload has a workspace attached for a while, and a later one continues with it | The same workload keeps it across instances. Another workload takes it only after a `delete` without `--discard` |
| A workload knows its disks, and the workspace knows their contents, generation, key, and copies | The workload saves and stores. The disk has its version, key, and copy |
| The states `preparing`, `attached`, `suspending`, `suspended`, `resuming`, `deleted`, and `lost` | `Preparing`, `Held`, `Free`, `Deleted`, and `Lost` |
| The server suspends a workspace after the auto-suspend delay | An idle conversation [goes through stages](workloads.md#idle-conversations), and the server gets its disks at the third |
| A resume creates a new workload with a new ID | The same workload gets a new instance |
| The server suspends an `exited` workload of type `empty`, or one whose creator asked for it | Only a conversation stops when idle. A one-off workload keeps its disks [for a while](#deletion-by-age) |
| The workflow `ParkWorkload` | Dropped. The workload stores its disks |
| The hydration modes `restart` and `resume` | One mode, for a new instance on disks with their files. It never checks the commit out again |
| Each launch of an agent gets a new home disk | A workload's home folder comes from the image once, at its first instance |
| A home folder never goes to another agent | Still true. A snapshot has a copy, and [only workloads without an agent](snapshots.md#starting-from-one) get it |
| The workspace's record has the home folder's image and the spec of the last workload | The workload has both |
| `afakt workload delete` suspends the workspace | Without `--discard`, it lets the workspace go |
| A save that isn't confirmed stops a suspend, and the next `start` repairs the disks | The next instance repairs them |
| An attached workspace is `Lost` with its workload | The workload becomes `Blocked`, and a person decides. A workspace is `Lost` only if no copy exists |
| A delete of a workspace deletes its data key | The same for its disk. A delete of a workload deletes the keys of its own disks |
| One live workload for each workspace | One workload at a time for each workspace, and one instance at a time for each workload |
| A resume may run on any hypervisor | Unchanged, for the next instance. Saved memory only works on the same one |
| Files that a guest left run in the next workload of the same workspace, with the same rights | They run in the next instance of the same workload, and a conversation's rights can grow. See [Security](security.md#added-rights) |
| The stored format uses one key for each workspace | One for each disk |
| A suspend drops changes to the root filesystem, `/tmp`, scratch volumes, and Docker's data | Everything on a disk comes back |
| Caches that a resume has to keep go in the workspace | Volumes on a disk come back. To keep caches out of copies, the second RFC needs a field |
| The patch compares with the workspace's start commit | Unchanged |
| `/output` stays on the workspace disk, and its files leave as an archive at the end | The [output](input-output.md) has its own disk. Its files leave as an archive after each turn or at the end |
| Workspace images, their build, and the rules for trust | Unchanged. A suspended workspace becomes a free or idle one |
| Without a server, `delete` removes all files | Unchanged |

Those pages also use the workload states `exited` and `terminated`. The first becomes `Idle` or `Finished`.

## The first builds of workspaces

The [first part](../../engineering/architecture/workspaces/index.md#the-first-part) is still one launch on one worker, with a patch at its end. Each of its builds changes a little.

| Build | Change |
| --- | --- |
| `workspaceDiff` in the guest | The Git program and its temporary folder come from the guest's own system, never from a container's kept filesystem. The start commit comes from the workspace's record |
| Keeping the patch at the end of a workload | At the end of each instance, after the last main container and before `shutdown`, and before each [suspension](workloads.md#idle-conversations). The worker gives the supervisor the commit from the workspace. A crashed instance has no patch. A later instance's patch has the earlier changes too |
| Sending the patch to the server | The end of the instance refers to it. A second instance keeps the first one's patch |
| Returning the patch with a launch's result | Below a task or conversation, per launch. A task's result has the patch of its last launch |

The step that checks a repository out before the main command also has to run for a new workspace only. A second instance must not overwrite what the first one wrote.
