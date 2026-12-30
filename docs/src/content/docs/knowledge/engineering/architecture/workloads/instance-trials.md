---
type: Architecture
title: Trials for workloads and instances
description: What nobody knows yet about resuming disks and restrictions, and what each unknown blocks.
x-afakt-id: 01mb1ab4pqepfstq0nc0shbmc3
x-afakt-architecture-status: draft
x-afakt-relations:
  derived-from: [../../../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 27}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trials for workloads and instances

The design of [instances](instances.md) and what belongs to them depends on these. What's open needs a trial before a build relies on it.

## What's known

| Trial | What it showed | Limits |
| --- | --- | --- |
| A session whose machine stops in a turn | A scripted agent's session loaded again in a new machine | No real harness |
| Park and resume | With Claude Code, changes to the root filesystem and the conversation came back in 5 of 5 resumes after clean stops, on Firecracker, vz, and Hyper-V. Disks also moved between Firecracker and Hyper-V | Clean stops only, without Cloud Hypervisor, a container, or containerd |
| A set of disks | A fenced save of more than one writable disk, with the list published last, kept them consistent | One machine, a store in local files, and no afakt disks |
| Copies of a disk that share data | On XFS, a copy of a 4 GiB disk took 8 ms. Freezing the guest and finding what had changed took 0.23 s. On `ext4`, 1 GB took 0.7 s to copy | One measurement of each, and no two disks as one set |
| A copy of a running machine's disks, with new layers | On Cloud Hypervisor, a guest with four disks stood still for 0.43 to 0.86 s, and for a median of 26 s with a full copy. All 52 copies of both kinds were consistent, and two machines started from one copy | `ext4` on the host. It had no agent and didn't cut the power |
| Files of a workload after a crash | A second machine got the output in all 34 kills. Every synced file was right. The check of the file system has to be a forced one | 9 of the 34 lacked the last file, whose rename nobody had synced |
| Saved memory | One hypervisor restored a small machine's memory, with a marker in it | Firecracker only, which afakt doesn't use |

## What's open

| Trial | Blocks |
| --- | --- |
| Kill the virtual machine in the middle of a turn with Claude Code, Codex, and `agy`, then load the conversation in a new one | The automatic continuation of a task, and a conversation that comes back after a crash |
| Resume on Cloud Hypervisor after a clean stop, and also after a crash | Instances on Linux with that hypervisor |
| Save a machine's memory on each hypervisor, end its process, and restore it with the same disks. Check a running program, the clock, volumes in memory, and the connections to the worker. Measure the time and the size of the file | Saved memory on that hypervisor |
| Freeze the file systems, save the memory, throw it away, and start a new machine from the disks | A conversation whose saved memory has expired |
| Restore after an update of the hypervisor | Whether the worker has to delete saved memory at each update |
| Move stored disks between Cloud Hypervisor and each other hypervisor | An instance on another hypervisor than the one before |
| Change a conversation from Claude Code to Codex and back, with the file of the turns that each one missed | [`continuationPolicy`](../agents/tasks-and-conversations.md#continuation-policy) between harnesses |
| Continue a conversation of Claude Code, Codex, and `agy` under a second account of the same provider, headless and over the Agent Client Protocol, in a workload with afakt's placeholder for the sign-in | [Going on with the harness's own conversation](../agents/tasks-and-conversations.md#between-two-accounts) after a switch. The transcript works without it |
| Crash a machine with more than one disk while it writes, and check that the disks fit together | The statement that a crash leaves them usable, and each saved set |
| Start containerd in a new machine on a disk with its data and the changes to the root file tree | Kept root filesystems on any hypervisor |
| Start Docker on kept data in a new machine | Docker's data coming back |
| Measure the stored copies of disks with images and build caches in them | The cost of storing after every instance, and the [times for deletion](storage.md#deletion-by-age) |
| Attach a kept root filesystem to a warm machine after its boot | A warm machine for the next instance |
| Freeze a running guest, copy all its disks, and let it go on. Start two machines from the copy, on each hypervisor, and measure from the end of the turn to the first command | Snapshots on that hypervisor |
| Run a whole build once, with two signed commits by the maker, the hooks in a second workload, and the push from a third. Let one hook fail first, so that the maker has to repair its work | The [stages](snapshots.md#the-build-workflow) of the build workflow |
| Let Claude Code, Codex, and `agy` write `results.json` for a schema, 20 times each, over the Agent Client Protocol | Whether a build can rely on [results](input-output.md), or needs a repair most of the time |
| Collect outputs of 1 MB and 1 GB, and measure from the end of the program to the start of the next workload with that input | How large an output may be by default |
| Kill a virtual machine while it writes to its output, and collect the files with a second one | The output of each workload after a crash |
| Upload a snapshot while its workloads run | Whether the upload slows them |
