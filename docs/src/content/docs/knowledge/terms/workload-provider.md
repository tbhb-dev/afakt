---
type: Term
title: workload provider
x-afakt-id: 01majrkvr6etm9049ejgqz9m9w
description: The code that gets a workload running on a particular platform and looks after it there.
x-afakt-term-status: approved
tags: [workloads]
x-afakt-relations:
  distinct-from: [vm-provider.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

The only kind in the code is the [VM provider](vm-provider.md), whose interface launches and discards guests. In the design it also restores and releases them. A provider manages workloads, while a hypervisor driver below it only starts and ends virtual machines. The [supervision design](../engineering/architecture/workloads/supervision.md) has the drivers.
