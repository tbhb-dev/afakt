---
type: Term
title: workload runner
x-afakt-id: 01mazx73y9erasyqjwn8jhepj1
description: The workflow on a worker that runs one workload, from the claim of its place to the cleanup.
x-afakt-term-status: approved
tags: [workloads, deployment]
x-afakt-relations:
  distinct-from: [workload-dispatcher.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:35:00Z"
updated: "2026-12-29"
---

afakt plans for the [workload dispatcher](workload-dispatcher.md) to start it on the task queue of one [worker](worker.md). It ends with the exit code, or with the reason why there's none. On `main`, the activity `RunHarness` does this work and also knows the harness. [Scheduling](../engineering/architecture/workloads/scheduling.md#from-the-reservation-to-the-start) has its steps.
