---
type: Term
title: workspace resume
x-afakt-id: 01majrkvr6f2mbwkepj03xqcyb
description: A retired word for attaching a suspended workspace to a new workload.
x-afakt-term-status: retired
tags: [workloads]
x-afakt-relations:
  superseded-by: [workload-instance.md, saved-memory.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

A [workspace](workspace.md) stays with its [workload](workload.md). A message to an idle conversation either resumes the same [instance](workload-instance.md) from [saved memory](saved-memory.md) or starts a new instance on the stored disks. To give another workload the files, start it from a [snapshot](workload-snapshot.md). See [idle conversations](../engineering/architecture/workloads/instances.md#idle-conversations).
