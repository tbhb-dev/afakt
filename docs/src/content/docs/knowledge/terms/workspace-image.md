---
type: Term
title: workspace image
x-afakt-id: 01majrkvr6fnvs086xhap24tcz
description: The read-only filesystem that a workspace starts from, holding a repository at one commit.
x-afakt-term-status: approved
tags: [workloads, images]
x-afakt-relations:
  distinct-from: [container-image.md, vm-image.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-28"
---

In the plan, a builder workload clones the repository and runs its setup script. The worker then publishes the result as an Open Container Initiative (OCI) artifact. Nobody has built this yet, and [Workspace contents](../engineering/architecture/workspaces/contents.md#workspace-images) has the design. A workspace image is neither the [VM image](vm-image.md) that boots the guest nor the [container image](container-image.md) that a container starts from.
