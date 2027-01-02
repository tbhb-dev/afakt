---
type: Term
title: workspace
x-afakt-id: 01majrkvr6e4v9h15n19yyzwjg
description: The volume of a workload for the project's files, at /workspace.
x-afakt-term-status: approved
tags: [workloads]
x-afakt-relations:
  distinct-from: [workload.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

A workspace is files, and a repository is an optional source of them. It has a disk of its own, and starts empty or from Git. Like any other volume, it belongs to its [workload](workload.md). The next [instance](workload-instance.md) has the same files, and a delete of the workload deletes them, unless it takes a [snapshot](workload-snapshot.md) first. It has no ID and no states of its own. Home folder and [output](workload-output.md) aren't part of it. afakt plans this, and [the workspace volume](../engineering/architecture/workspaces/volume.md) has the design. On main today, a workload has a [`/workspace` disk](../../manual/explanation/workloads/storage.md) that `delete` removes with the workload.
