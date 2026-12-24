---
type: Term
title: workspace
x-afakt-id: 01majrkvr6e4v9h15n19yyzwjg
description: The files of a workload that are meant to last, kept in its workspace, output, and home folders.
x-afakt-term-status: approved
tags: [workloads]
x-afakt-relations:
  distinct-from: [workload.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

afakt plans to make it a resource of its own, which records a repository, a start commit, and a workspace image, and has two writable disks. It outlasts its [workloads](workload.md) and has at most one live workload at a time. Nobody has built that yet. Today a local workload has a [`/workspace` disk](../../manual/explanation/workloads/storage.md) that `delete` removes with the workload. The [VM disks design](../engineering/architecture/workloads/vm-disks.md) has the planned disks.
