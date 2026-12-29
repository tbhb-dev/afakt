---
type: Term
title: workspace
x-afakt-id: 01majrkvr6e4v9h15n19yyzwjg
description: The durable files of a workload, in its workspace, output, and home folders.
x-afakt-term-status: approved
tags: [workloads]
x-afakt-relations:
  distinct-from: [workload.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

A workspace is files, and a repository is an optional source of them. afakt plans to make it a resource of its own with two writable disks. Its record says whether it has a repository, and only then a start commit and a [workspace image](workspace-image.md). A [workspace without a repository](../engineering/architecture/workspaces/contents.md#a-workspace-without-a-repository) is a kind of its own, and it keeps that kind after an agent clones something into it. It outlasts its [workloads](workload.md) and has at most one live workload at a time. Nobody has built that yet. Today a local workload has a [`/workspace` disk](../../manual/explanation/workloads/storage.md) that `delete` removes with the workload. [Workspace architecture](../engineering/architecture/workspaces/index.md) has the design.
