---
type: Term
title: agent dispatcher
x-afakt-id: 01majw4zwffqha4wngq4ktkf6a
description: The server's workflow that runs one agent launch in a workload and makes its result.
x-afakt-term-status: approved
tags: [agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-29"
---

afakt plans for it to check the [work key](work-key.md) and the model account, and to write the workload's spec with the command of the harness. After binding the launch, the dispatcher releases its hold. The server's [scheduler](../engineering/architecture/workloads/scheduling.md) can then place the workload. Running on the server's Temporal worker, the dispatcher reads the outcome from the instance row. [Agent execution](../engineering/architecture/agents/execution.md#launches-in-the-servers-database) has the steps of this workflow, which the code doesn't have yet.
