---
type: Term
title: VM provider
x-afakt-id: 01majrkvr6fw1rwkfeec0fa32n
description: A kind of workload provider that gives each workload a virtual machine of its own.
x-afakt-term-status: approved
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Agent launches require one. Today it works on macOS only, with Apple's [Virtualization framework](../engineering/architecture/workloads/macos-vmm.md). The code has drivers for `cloud-hypervisor` on [Linux](../engineering/architecture/workloads/linux-vmm.md) and for the Host Compute Service on [Windows](../engineering/architecture/workloads/windows-vmm.md), but no provider uses them yet.
