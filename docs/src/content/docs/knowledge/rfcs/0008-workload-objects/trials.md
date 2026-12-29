---
type: RFC Page
title: Trials
description: What nobody knows yet about resuming disks and restrictions, and what each unknown blocks.
x-afakt-id: 01mb1ab4pqepfstq0nc0shbmc3
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents, workspaces]
sidebar: {order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trials

This RFC promises none of these. Each needs a trial first.

## What's known

| Trial | What it showed | Limits |
| --- | --- | --- |
| A session whose machine stops in a turn | A scripted agent's session loaded again in a new machine | No real harness |
| Park and resume | With Claude Code, changes to the root filesystem and the conversation came back in 5 of 5 resumes after clean stops, on Firecracker, vz, and Hyper-V | Clean stops only, without Cloud Hypervisor, a container, or containerd |
| A set of disks | A fenced save of more than one writable disk, with the list published last, kept them consistent | One machine, a store in local files, and no afakt disks |
| The command list | Files planted during a launch had no effect in that launch | Nothing about a later launch |

## What's open

| Trial | Blocks |
| --- | --- |
| Kill the virtual machine in the middle of a turn with Claude Code, Codex, and `agy`, then load the conversation in a new one | The automatic continuation of a task, and a conversation that comes back after a crash |
| Resume on Cloud Hypervisor after a clean stop, and also after a crash | Instances on Linux with that hypervisor |
| Move stored disks between Cloud Hypervisor and each other hypervisor | [Question 2](index.md#questions) |
| Crash a machine with more than one disk while it writes, and check that the disks fit together | The statement that a crash leaves them usable, and each saved set |
| Start containerd in a new machine on a disk with its data and the changes to the root file tree | Kept root filesystems on any hypervisor |
| Start Docker on kept data in a new machine | Docker's data coming back |
| Measure the stored copies of disks with images and build caches in them | Cost of storing after every instance, and any retention time |
| For each harness and mode, plant settings, hooks, plugins, and shell startup files in one instance, also as root. Check every restriction in the next | Restrictions in a conversation and in a task's continuation |
| Find where `agy` reads settings that the run user can't change | A restriction for `agy` |
| Put a link and a file on the way to each fresh mount, and check that the instance refuses to start | The fresh mounts |
| Attach a kept root filesystem to a warm machine after its boot | A warm machine for the next instance |
