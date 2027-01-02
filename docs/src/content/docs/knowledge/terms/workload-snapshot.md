---
type: Term
title: workload snapshot
x-afakt-id: 01mb24efzyf95ap6vdket11znm
description: A copy of the lasting disks of a workload at one moment, without its output.
x-afakt-term-status: draft
x-afakt-everyday-word: true
tags: [workloads]
x-afakt-synonyms:
  - label: snapshot
    status: admitted
    note: Where the context is clear.
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

A `WorkloadSnapshot` never changes, has its own ID and key, and stays after a delete of its source. A new [workload](workload.md) can start from it: a one-off one gets all disks, while one for a task or conversation gets only the [workspace](workspace.md). It doesn't include the machine's memory. Nobody has built it. See [snapshots](../engineering/architecture/workloads/snapshots.md).
