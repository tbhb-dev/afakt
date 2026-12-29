---
type: RFC Page
title: Snapshots
description: A copy of a workload's lasting disks, how the next step of a workflow starts from it, and how the server and workflows get at a workload's files.
x-afakt-id: 01mb1n65bjeqdr32v2mt3scj4b
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T19:37:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads]
sidebar: {order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Snapshots

Often, the next step of a workflow needs its own workload with the files of the step before. For that, it starts from a **snapshot**: a copy of the lasting disks of one workload at one moment, without its [output](input-output.md). It never changes.

The operator decided that later steps start from a snapshot, and that a workspace is something else. The rest of this page is a proposal.

| | Workspace | Snapshot |
| --- | --- | --- |
| Covers | One disk with the project's files | Every lasting disk of a workload except its output, with root filesystems, home folder, and volumes |
| Made | Ahead of time, before the work | From a workload that has done some work |
| Changes | While a workload holds it | Never |
| Used by | One workload at a time | Any number of new workloads, each with a copy |

## The object

`WorkloadSnapshot` follows KubeVirt's [`VirtualMachineSnapshot`](https://kubevirt.io/user-guide/storage/snapshot_restore_api/). `POST /api/v1/workload-snapshots` creates one, and callers can read and delete it. Its spec has the ID of the source and a retention time. Nobody can change the spec.

| Phase | Meaning |
| --- | --- |
| `creating` | The worker makes the copy |
| `ready` | Workloads can start from it |
| `failed` | There's no copy. The reason says why. Final |
| `lost` | Its worker is gone, and the server didn't have the disks yet. Final |
| `deleted` | Somebody deleted it, or its time ran out. The record remains |

The condition `Stored` is true once the server has the disks too. Before that, `status.worker` is the only place with them.

**A snapshot only has files.** Command, environment, credentials, LLM profile, owner, and lease come from the new workload's own spec. Memory isn't part of it, nor is any volume in memory.

**It leaves out the disks of [input and output](input-output.md).** The new workload has its own.

**It has its own ID and key.** After a delete of the source, the snapshot is still there, and the other way around. New IDs and keys also go to the disks of each workload that starts from it.

## Taking one

Nothing may write to the disks during the copy. The server accepts these sources:

| Source | How |
| --- | --- |
| A conversation between two turns, with a running instance | The guest writes everything to its disks and freezes their file systems. The worker copies the disks. After that, the guest goes on |
| A suspended conversation | The worker copies the disks, which the guest [froze before](workloads.md#idle-conversations) |
| A workload whose last instance ended with a confirmed save | The worker copies the saved disks. If only the server has them, any worker that fits fetches them first. For `/workspace`, that's the version in this workload's last set, even if another workload has changed the disk since. If the server no longer has that version, the snapshot fails with `workspace-changed` |

In the middle of a turn, or while the command of a one-off workload runs, the answer is `still-running`. After a crash, a snapshot has to wait for the next instance to save its disks, because nobody has repaired their file systems yet.

**The copy shares its data with the original.** The file systems of macOS and Windows workers can do that, and so can XFS on Linux. `ext4` can't, and [copies all data](../../../../../constraints/linux-shared-copies.yaml). A conversation then waits, frozen, for as long as the copy takes. Linux workers should keep their disks on XFS.

**It's usable at once on its worker.** In the background, the worker encrypts the disks with the snapshot's key and uploads them to the server. A worker that disappears before the end of the upload takes the snapshot with it. Any step that still needs it fails, and its workflow says what to repeat.

## Starting from one

The spec of the new workload has the snapshot's ID in `fromSnapshot`. Nobody can change it later.

| New workload | Gets |
| --- | --- |
| One-off | All disks |
| For a task or conversation | `/workspace` alone, with the record of its source and start commit. Home folder and root filesystem come from the image |

As today, an agent never gets the conversations and settings in another one's home folder.

- **In a one-off workload, containers match by name.** One with the same name as in the source gets that root filesystem. Its image then comes from the snapshot, and the server refuses another. One with a new name starts from its own image.
- **Its volumes match by name too.** The copy leaves out any volume that the new spec doesn't have.
- **The project's files are the new workload's own.** The source keeps its workspace, because this is a copy. A spec can't have both `fromSnapshot` and `workspace`.
- **The CPU architecture has to be the same,** because programs on the disks run on no other. Another hypervisor works once [its trial](trials.md) passes.
- **After a failed start, the next one gets a fresh copy,** as long as no instance has run a command yet.

**The scheduler prefers the worker that has the snapshot.** If no slot is free there, that worker first suspends an idle conversation, starting with the snapshot's source. Any other worker has to fetch the disks from the server, which works only once the snapshot is `Stored`.

## The build workflow

The operator decided on these stages. Signing and the limited push are in the RFC that defines the entries of `credentials`.

| Stage | Workload | Credentials |
| --- | --- | --- |
| The maker works and commits | A conversation | Signing, and what the maker needs |
| The workflow checks the maker's results | None. The server compares them with the schema | |
| The repository's `pre-commit` and `pre-push` hooks run | One-off, from the maker's snapshot | None |
| The push, with `--no-verify` | One-off, from the same snapshot | A push of this one commit |
| The pull request | None. The workflow calls the forge | |

1. The maker writes the ID of its last commit and the results of its tests to [`results.json`](input-output.md#output). If the [output failed](input-output.md#output), the maker gets the reason as its next message, also when a `failure` file is there beside valid results. After three failed repairs in a row, a person has to look (proposed).
2. Once the output has succeeded, the workflow takes a snapshot, and uses this commit's ID for the whole attempt.
3. The hooks' workload checks first that `HEAD` is that commit, and that no file differs from it. Otherwise the hooks would see other files than the push sends.
4. Before any hook, the checks run that afakt makes today before it commits: secrets, restricted paths, and the size of the patch. They run in a container of their own, with an image from afakt and not the maker's root filesystem. The check for secrets reads each commit since the start commit. Otherwise, a secret that one commit adds and a later one removes would still go out.
5. The workload then moves the branch back to the start commit without changing a file. A `pre-commit` hook reads the staged changes, and now those include the maker's whole work, also from more than one commit. A `commit-msg` hook gets the message of each new commit (proposed). For `pre-push`, the branch goes forward again, and the hook gets the same input as from a real push.
6. If a check or a hook fails, or a hook changes a file, the maker gets the output as the next message. It goes on with the same files and session, and the next attempt has a new snapshot.
7. After the push, the workflow deletes the snapshot.

**The maker is a conversation,** because a task gets no more instances after its end. A failed hook would then need another agent, without the first one's session. Today's design already sends the same maker a second message to repair a draft.

**The maker's results are only its claim.** They show that a maker stopped before the end or didn't follow its instructions, and no other workload has to start for that.

**Passed checks and hooks prove little against a hostile maker.** The hooks run code from the commit, and the checks read a repository that the maker could prepare for them. Both find honest mistakes before CI does.

## Reading files from outside

The server and the Temporal workflows also need results and files from a workload. **They don't open its disks.** A hostile guest could have written the file systems there, and a fault in the code that reads them would give it control outside its virtual machine. These ways exist instead:

| What a step needs | How it gets there |
| --- | --- |
| How a command ended | Exit code and reason, in the instance's status |
| Small values, such as a commit's ID or a verdict | [`results.json`](input-output.md#output), which the server checks against the schema that the caller gave |
| A file, such as a report or a log | The [output](input-output.md#stored-as-an-image), which another workload can take as input |
| The change, to show or review it | The patch |
| All files, for another program | A snapshot, and a workload that starts from it |
| An answer that nobody planned for | A short one-off workload on a snapshot, which runs one command |

**A workflow's history has IDs, digests, and small values only.** File contents stay in the server's store.

Whoever reads one of these treats it as input that nobody checked, because it comes from a guest.

## Not in this RFC

- **Back to an earlier snapshot.** KubeVirt can restore a machine in place. afakt starts a new workload instead.
- **A snapshot with memory.** Saved memory works [once, on its worker](workloads.md#idle-conversations).
- **A snapshot by an agent** of its own workload, or on a schedule.
