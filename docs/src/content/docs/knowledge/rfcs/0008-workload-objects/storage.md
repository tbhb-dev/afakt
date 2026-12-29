---
type: RFC Page
title: Storage
description: Which disk belongs to whom, how the server stores copies, what a workspace becomes, and what changes in the workspace designs.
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

The [workspace designs](../../engineering/architecture/workspaces/index.md) give the workspace its own suspend, resume, disk generation, stored copy, and home folder, and a resume creates a new workload. Now the workload lasts and moves between workers. **Suspend and resume belong to the workload** (proposed).

## Ownership

| Storage | Belongs to | Leaves the workload |
| --- | --- | --- |
| Root filesystem of each container, with `/tmp` and `/var/tmp` | Workload | Never |
| Home folder | Workload | Never |
| Other volumes on a disk, and data of add-ons | Workload | Never |
| The project's files in `/workspace` | A workspace | With the workspace |
| Volumes in memory | The instance | With the instance |

A **workspace** is the project's files on one disk, with their source, the record of the hydration, and the patch. It has a start commit only if it comes from a repository. Only one workload at a time can use it.

## Stored copies

Each lasting disk has its own stored copy, version, and data key, and takes them along when its workload lets it go.

- **A workload saves all its disks together as one set.** Every writer stops, the guest syncs and unmounts, and the worker stores every disk before it publishes the list of the set. Without every disk on it, a list doesn't count. [A trial](trials.md) has used this method with one machine and a local store, and hasn't tried afakt's own disks.
- **The set has one `disks_version`,** and [each disk](workloads.md#counters) keeps the number of the last set that included it.
- **The worker stores them at the end of each instance with a confirmed save.** Once the server has confirmed the copy, the host can delete its own when it needs the room.
- **Only the newest copy ties a workload to a worker.** After the server confirms that copy, any fitting worker can run the next instance.
- **A workload keeps its hypervisor,** as an earlier ruling says, and the next instance runs on a worker with the same one and the same CPU architecture. [Question 2](index.md#questions) is about changing that.

The [stored format](../../engineering/architecture/workspaces/suspend-and-resume.md#the-stored-format) changes in one way. The key, the tag, and the associated data of each chunk use the ID of the disk in place of the workspace's.

## Workspaces

A workload for a task or conversation makes a new workspace, unless its template gives the `id` of an existing one. It lets the workspace go when somebody deletes the workload without `--discard`, or when its task has ended. For a conversation, that happens only with the delete.

- **A free workspace waits for a reviewer or a person,** also after its task or conversation is gone. No worker has to keep it.
- **Another workload that takes a free workspace gets `/workspace` only.** Its home folder and root filesystem are its own.
- **`lost` means that no copy of the disk exists.** The loss of an instance doesn't make a workspace `lost`.

The workspace has no schema here, because its fields depend on the disks of the second RFC.

## Changes to the workspace designs

Each row compares a statement of the pages under `workspaces/` with this RFC.

| Statement today | With this RFC |
| --- | --- |
| A workspace keeps `/workspace`, `/output`, and the home folder, on two writable disks | One disk, with `/workspace`. The home folder stays with the workload, and `/output` is [no longer part of this layer](replaced.md) |
| A workload has a workspace attached for a while, and a later one continues with it | The same workload keeps it across instances. Another workload takes it once it's free |
| A workload knows its disks, and the workspace knows their contents, generation, key, and copies | The workload saves and stores. The disk has its version, key, and copy |
| The states `preparing`, `attached`, `suspending`, `suspended`, `resuming`, `deleted`, and `lost` | `preparing`, `held`, `free`, `deleted`, and `lost` |
| The server suspends a workspace after the auto-suspend delay | The server ends an idle conversation's instance, and stores the disks |
| A resume creates a new workload with a new ID | The same workload gets a new instance |
| The server suspends an `exited` workload of type `empty`, or one whose creator asked for it | Only a conversation stops when idle. A one-off workload keeps its disks until a delete |
| The workflow `ParkWorkload` | Dropped. The workload stores its disks |
| The hydration modes `restart` and `resume` | One mode, for a new instance on disks with their files. It never checks the commit out again |
| Each launch of an agent gets a new home disk | A workload's home folder comes from the image once, at its first instance |
| A home folder never goes to another agent | Still true, because it never leaves the workload |
| The workspace's record has the home folder's image and the spec of the last workload | The workload has both |
| `afakt workload delete` suspends the workspace | It lets the workspace go |
| A save that isn't confirmed stops a suspend, and the next `start` repairs the disks | The next instance repairs them |
| An attached workspace is `lost` with its workload | The workload becomes `blocked`, and a person decides. A workspace is `lost` only if no copy exists |
| A delete of a workspace deletes its data key | The same for its disk. A delete of a workload deletes the keys of its own disks |
| One live workload for each workspace | One workload at a time for each workspace, and one instance at a time for each workload |
| A resume may run on any hypervisor | On the workload's hypervisor, unless [question 2](index.md#questions) changes that |
| Files that a guest left run in the next workload of the same workspace, with the same rights | They run in the next instance of the same workload, and a conversation's rights can grow. See [Security](security.md) |
| The stored format uses one key for each workspace | One for each disk |
| A suspend drops changes to the root filesystem, `/tmp`, scratch volumes, and Docker's data | Everything comes back |
| Caches that a resume has to keep go in the workspace | Volumes on a disk come back. To keep caches out of copies, the second RFC needs a field |
| The patch compares with the workspace's start commit | Unchanged |
| `/output` stays on the workspace disk, and its files leave as an archive at the end | Dropped. The second RFC collects files from paths that the spec names (proposed) |
| Workspace images, their build, and the rules for trust | Unchanged. A suspended workspace becomes a free or idle one |
| Without a server, `delete` removes all files | Unchanged |

Those pages also use the workload states `exited` and `terminated`. The first becomes `idle` or `finished`.

## The first builds of workspaces

The [first part](../../engineering/architecture/workspaces/index.md#the-first-part) is still one launch on one worker, with a patch at its end. Each of its builds changes a little.

| Build | Change |
| --- | --- |
| `workspaceDiff` in the guest | The Git program and its temporary folder come from the guest's own system, never from a container's kept filesystem. The start commit comes from the workspace's record |
| Keeping the patch at the end of a workload | At the end of each instance, after the last main container and before `shutdown`. The worker gives the supervisor the commit from the workspace. A crashed instance has no patch. A later instance's patch has the earlier changes too |
| Sending the patch to the server | The end of the instance refers to it. A second instance keeps the first one's patch |
| Returning the patch with a launch's result | Below a task or conversation, per launch. A task's result has the patch of its last launch |

The step that checks a repository out before the main command also has to run for a new workspace only. A second instance must not overwrite what the first one wrote.
