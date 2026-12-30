---
type: Term
title: workload dispatcher
x-afakt-id: 01mazx73xxfbvbjq8sbfgreqh3
description: The server's workflow that gets a workload instance its place on a worker and says how it ended.
x-afakt-term-status: approved
tags: [workloads, deployment]
x-afakt-relations:
  distinct-from: [agent-dispatcher.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:35:00Z"
updated: "2026-12-29"
---

afakt plans to start one for each [workload instance](workload-instance.md), whether an agent runs in it or not. It asks for the [placement](placement.md) and then starts the [workload runner](workload-runner.md) on the chosen [worker](worker.md). It doesn't know agents: the [agent dispatcher](agent-dispatcher.md) does, and starts this one for a launch that needs an instance. The code doesn't have this workflow yet. [Scheduling](../engineering/architecture/workloads/scheduling.md#from-the-reservation-to-the-start) has its steps.
