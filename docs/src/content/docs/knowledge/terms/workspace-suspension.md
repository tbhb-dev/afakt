---
type: Term
title: workspace suspension
x-afakt-id: 01majrkvr6ezr96mxay80kre8n
description: Packing a workspace's disks into storage, after which its exited workload is gone.
x-afakt-term-status: approved
tags: [workloads]
x-afakt-synonyms:
  - label: suspend
    status: admitted
    note: The verb for it.
  - label: park
    status: deprecated
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

afakt plans to encrypt the two writable disks and store them, which frees the space on the host. In that plan, an idle workload that only waits for commands stops first. afakt doesn't suspend anything today, and a local workload has no workspace resource to suspend. [Workspace resume](workspace-resume.md) brings the files back. See [suspend and resume](../engineering/architecture/workloads/lifecycle.md).
