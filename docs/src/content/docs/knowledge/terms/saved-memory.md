---
type: Term
title: saved memory
x-afakt-id: 01mb24efzxe4g8t4x2fsw7j1cq
description: The encrypted file with the memory of a suspended workload instance.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

The worker writes it when a conversation has been idle for a while, and ends the virtual machine's process. It works once, on that worker, with the disks as they were at the save. By default it lasts 1 hour. After that, the next message starts a new [workload instance](workload-instance.md) from the disks. It isn't what a harness notes for later, and that the [continuation policy](continuation-policy.md) names `Memory`. Nobody has built it. See [idle conversations](../engineering/architecture/workloads/instances.md#idle-conversations) and [its security](../engineering/architecture/workloads/kept-files.md#saved-memory).
