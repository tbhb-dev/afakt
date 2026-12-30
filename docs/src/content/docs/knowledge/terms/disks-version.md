---
type: Term
title: disks version
x-afakt-id: 01mb24efzxegtrbdv37acqn5b6
description: The number of a workload's lasting disks, which it saves together as one set.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

The field `disksVersion` goes up at each confirmed save. Each disk keeps the number of the last set that included it, and each [workload instance](workload-instance.md) records the set that it started from and the one that it saved last. A set counts only with every disk on its list. afakt hasn't built it. See [counters](../engineering/architecture/workloads/instances.md#counters) and [stored copies](../engineering/architecture/workloads/storage.md#stored-copies).
