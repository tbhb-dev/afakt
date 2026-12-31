---
type: Term
title: workload instance
x-afakt-id: 01mb24efzwffvvz86mkpk6nbnn
description: One boot of a workload, as one virtual machine on one worker.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-synonyms:
  - label: instance
    status: admitted
    note: Where the context is clear.
  - label: start
    status: deprecated
    note: Only the noun for one boot is deprecated; the verb stays.
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
  distinct-from: [workload.md, agent-launch.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-31"
---

Only the server creates one, and afakt never boots it again once its command may have run. Before that, a boot that fails gets up to two more tries. It has an unchanged copy of the spec of its [workload](workload.md), its own phases, and an instance number, its [fencing token](fencing-token.md). A workload has at most one instance that hasn't ended, and a suspended one counts. A resume from [saved memory](saved-memory.md) continues the same instance. It isn't an [agent launch](agent-launch.md), of which an instance runs at most one. The code doesn't have this object yet. See [workload and instance](../engineering/architecture/workloads/instances.md#workload-and-instance).
