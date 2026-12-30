---
type: Term
title: workload
x-afakt-id: 01majrkvr6f4bvykmrqdb0d12j
description: The lasting place that work runs in, with a specification and disks.
x-afakt-term-status: approved
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

Each boot of a workload is a [workload instance](workload-instance.md), one virtual machine on one worker. Its containers share that machine with its network, and its disks stay for the next instance. A workload doesn't know whether an agent runs in it, although it can have an owner that alone may change it. Its spec's fields, such as `command`, `restartPolicy`, and `security`, say how it behaves. See [workloads and instances](../engineering/architecture/workloads/instances.md), the [workload model](../engineering/architecture/workloads/model.md), and [lifecycle](../engineering/architecture/workloads/lifecycle.md). Today [local workloads](../../manual/explanation/workloads/index.md) have one container each. You can't stop and start one again, and `delete` removes its record too.
