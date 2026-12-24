---
type: Term
title: workload
x-afakt-id: 01majrkvr6f4bvykmrqdb0d12j
description: The unit that afakt runs on one host, made of a spec, the containers it describes, their disks, and a record of what happened.
x-afakt-term-status: approved
tags: [workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Its containers share one virtual machine at a time, with its network, workspace, and lifetime. The planned types are `empty`, `job`, `agent`, `app`, and `temporal-worker`, and an ended workload can start again in a new machine until somebody deletes or suspends it, or its lease runs out. See the [workload model](../engineering/architecture/workloads/model.md) and [lifecycle](../engineering/architecture/workloads/lifecycle.md). Today [local workloads](../../manual/explanation/workloads/index.md) have one container each. You can't stop and start one again, and `delete` removes its record too.
