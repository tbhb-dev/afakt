---
type: Term
title: VM provider
x-afakt-id: 01majrkvr6fw1rwkfeec0fa32n
description: A workload provider that starts and manages workload guests.
x-afakt-term-status: approved
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

afakt plans to require one for every agent launch. Today it works on macOS only, with Apple's [Virtualization framework](../engineering/architecture/workloads/macos-vmm.md). The code has drivers for `cloud-hypervisor` on [Linux](../engineering/architecture/workloads/linux-vmm.md) and for the Host Compute Service on [Windows](../engineering/architecture/workloads/windows-vmm.md), but no provider uses them yet.
