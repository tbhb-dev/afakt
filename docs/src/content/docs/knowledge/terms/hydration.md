---
type: Term
title: hydration
x-afakt-id: 01mb12rf7bfzhvcenkjzm0c0ch
description: The step at the boot of a workload that puts the files into its workspace.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-relations:
  distinct-from: [workspace-resume.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:20:00Z"
updated: "2026-12-29"
---

In the plan, the host hydrates a [workspace](workspace.md) with the call `workspace.hydrate`, before the first container of the [workload](workload.md) exists. The guest mounts the workspace's disks. If the workspace has a repository, it also checks out the start commit from the [workspace image](workspace-image.md). On disks that already have the files, it only mounts and checks them, so a [resume](workspace-resume.md) has a hydration too. The copy of an image's home folder to a new home disk isn't part of it. Nobody has built it yet. [Workspace contents](../engineering/architecture/workspaces/contents.md#hydration) has the design.
