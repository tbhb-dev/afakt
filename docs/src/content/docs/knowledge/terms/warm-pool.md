---
type: Term
title: warm pool
x-afakt-id: 01majrkvr6ed3vfj6yq6mee765
description: Virtual machines that a worker has already booted and keeps spare for workloads to claim.
x-afakt-term-status: draft
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

A workload that claims a machine keeps it, so no machine returns to the pool. afakt plans to group them by container images, CPU architecture, hypervisor, and size, and to have new workloads and resumed workspaces claim them. The pool isn't built, and the design proposes none on macOS. See the [workload lifecycle](../engineering/architecture/workloads/lifecycle.md).
