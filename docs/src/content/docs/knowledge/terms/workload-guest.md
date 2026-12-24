---
type: Term
title: workload guest
x-afakt-id: 01majrkvr6e66at9hn18414s3g
description: The Linux virtual machine inside which one workload's containers run.
x-afakt-term-status: approved
tags: [workloads]
x-afakt-synonyms:
  - label: guest
    status: admitted
    note: Where the context is clear.
x-afakt-relations:
  distinct-from: [workload-container.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Every guest runs Linux, whatever the host's operating system, and boots from a [VM image](vm-image.md). The design puts one or more containers in a guest, and each [workload container](workload-container.md) shares the guest's kernel. afakt treats everything in a guest as untrusted. See the [workload model](../engineering/architecture/workloads/model.md).
