---
type: Term
title: agent dispatcher
x-afakt-id: 01majw4zwffqha4wngq4ktkf6a
description: The workflow that admits a launch request and chooses a worker.
x-afakt-term-status: approved
tags: [agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans for it to check the [work key](work-key.md) and the model account, wait for an [agent launch slot](agent-launch-slot.md), pick a [worker](worker.md), and complete the launch specification. It then starts the [agent launcher](agent-launcher.md). It has nothing to do with how Temporal dispatches its own tasks. The [runtime view](../engineering/architecture/06-runtime-view.md) has the steps of this workflow, which the code doesn't have yet.
