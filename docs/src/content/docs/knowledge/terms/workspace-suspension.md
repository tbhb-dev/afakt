---
type: Term
title: workspace suspension
x-afakt-id: 01majrkvr6ezr96mxay80kre8n
description: A retired word for saving a workspace's disks and ending its workload.
x-afakt-term-status: retired
tags: [workloads]
x-afakt-synonyms:
  - label: park
    status: deprecated
x-afakt-relations:
  superseded-by: [saved-memory.md, disks-version.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

A [workspace](workspace.md) has no states, so nothing suspends it. Its [workload](workload.md) does that work. Between two turns, afakt saves the [memory](saved-memory.md) of an idle conversation. The instance is then `Suspended`. Later the workload stores its disks as one set with a [disks version](disks-version.md). See [idle conversations](../engineering/architecture/workloads/instances.md#idle-conversations).
