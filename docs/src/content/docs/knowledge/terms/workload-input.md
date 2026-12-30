---
type: Term
title: workload input
x-afakt-id: 01mb24efzyfq99hb0neqfbx7bj
description: The parameters and files that a workload gets from its specification.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

A [workload](workload.md) with `input` in its spec has them below `/mnt/workload/input`, on a disk of their own that its containers can only read. The files come from the [output](workload-output.md) of other workloads, and each [instance](workload-instance.md) gets them anew. Secrets don't belong there. afakt hasn't built this. See [input](../engineering/architecture/workloads/input-output.md#input).
