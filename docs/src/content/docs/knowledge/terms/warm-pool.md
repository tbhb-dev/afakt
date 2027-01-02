---
type: Term
title: warm pool
x-afakt-id: 01majrkvr6ed3vfj6yq6mee765
description: A worker's supply of virtual machines that it boots before any workload needs them.
x-afakt-term-status: draft
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

An instance that claims a machine keeps it, so no machine returns to the pool. afakt plans to group them by container images, CPU architecture, hypervisor, and size, and to have new [workloads](workload.md) claim them. A warm machine for a later [instance](workload-instance.md), with the root filesystem that it kept, may come later. The [placement](placement.md) of a workload doesn't depend on the pool. The pool isn't built, and the design proposes none on macOS. See the [workload lifecycle](../engineering/architecture/workloads/lifecycle.md#warm-pool).
