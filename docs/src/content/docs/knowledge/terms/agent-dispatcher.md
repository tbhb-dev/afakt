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

afakt plans for it to check the [work key](work-key.md) and the model account, and to write the workload's spec with the command of the harness. Then it starts the [workload dispatcher](workload-dispatcher.md), which gets the workload its [worker](worker.md). It has nothing to do with how Temporal dispatches its own tasks. [Agent execution](../engineering/architecture/agents/execution.md#launches-in-the-servers-database) has the steps of this workflow, which the code doesn't have yet.
