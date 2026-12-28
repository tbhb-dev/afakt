---
type: Procedure
title: Free disk space
description: What to do when the disk with the workloads is almost full, without losing anybody's work.
x-afakt-id: 01mayftj83fg59q7paphjfr0gj
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T14:11:13Z"
x-afakt-relations:
  part-of: [../index.md]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Free disk space

This procedure is part of [fault management](../index.md). The fault itself is on the page [The Mac's disk fills up](../../../engineering/faults/mac-disk-full.md).

## When to use it

The alarm says that a computer has too little free space for another workload. afakt refuses to start one there until somebody frees some. If the disk fills up, writes in running workloads fail, and people can lose files.

## What you need

- A terminal on the computer that the alarm names, as the user who runs afakt there.
- To delete a workload that isn't yours, a yes from the person or agent that it belongs to.

## Steps

1. Run `df -h ~` to confirm the alarm. afakt needs 10 GiB of free space. If there's more, go to the last step.
2. Find what grew. `afakt workload list --local` shows the workloads, and the ones that ended still have their disks. Look outside afakt too.
3. Free space outside afakt first. That can't cost anybody a workload.
4. If that isn't enough, follow [the steps on the fault page](../../../engineering/faults/mac-disk-full.md#what-to-do). They say how to save the files of a workload before you delete it, and why the saved images stay on a computer with a worker.
5. Run `df -h ~` again, and look at the space once more after an hour. If it shrinks again, find the program or workload that fills it.

## When to hand over

Without the operator's answer, an agent can't go on in these cases:

- The rest of the space belongs to workloads or files, and nobody has said that they can go.
- The disk fills up again after it had enough space.
- It needs a larger disk.

## Done when

- The computer has at least 10 GiB of free space, and still has it an hour later.
- Nobody lost files that they still needed.
