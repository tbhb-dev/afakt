---
type: Term
title: placement
x-afakt-id: 01majrkvr6eeqrm8ghjvat5ewb
description: The server's choice of a worker for a workload, with the room that it reserves there.
x-afakt-term-status: approved
tags: [deployment, workloads]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

afakt plans for one scheduler in the [server](afakt-server.md) to make this choice for every [workload](workload.md), whether an agent runs in it or not. The workload's spec says what it needs and never names a [worker](worker.md). While no worker has room, the workload waits. No code chooses a worker today, and whoever starts a launch has to name one. [Scheduling](../engineering/architecture/workloads/scheduling.md) describes the design.
