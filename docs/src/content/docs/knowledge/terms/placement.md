---
type: Term
title: placement
x-afakt-id: 01majrkvr6eeqrm8ghjvat5ewb
description: The choice, made before an agent launch starts, of which worker runs it and which task queue it waits on.
x-afakt-term-status: approved
tags: [deployment, agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

afakt plans for the agent dispatcher to make this choice once the launch has a slot, as the [runtime view](../engineering/architecture/06-runtime-view.md) describes. A workload gets a worker in the same sense, at [`create`](../engineering/architecture/workloads/lifecycle.md). No code chooses a worker today.
