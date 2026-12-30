---
type: Term
title: hydration
x-afakt-id: 01mb12rf7bfzhvcenkjzm0c0ch
description: The step in a workload's first instance that fills its workspace before the first container starts.
x-afakt-term-status: draft
tags: [workloads]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:20:00Z"
updated: "2026-12-29"
---

In the plan, the guest clones a repository or checks out a commit into the [workspace](workspace.md), and init containers already find the files there. A later [instance](workload-instance.md) leaves them alone. If the first attempt stops in the middle, the next one starts over on an empty disk. The copy of an image's home folder to a new home disk isn't part of it. Nobody has built it yet. See [the first instance only](../engineering/architecture/workspaces/volume.md#the-first-instance-only) and [workspace contents](../engineering/architecture/workspaces/contents.md).
