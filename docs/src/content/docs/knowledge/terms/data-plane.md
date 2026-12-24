---
type: Term
title: data plane
x-afakt-id: 01majrkvr6fzxsx5dvk01nejnv
description: The part of afakt where workloads run and where their model and network traffic flows.
x-afakt-term-status: approved
tags: [deployment]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

It takes in workers, workload guests, workload supervisors, and the gateways for model and network traffic. afakt plans for these components to enforce what the server decides. Today a local workload runs its supervisor and guest without any server. See the [solution strategy](../engineering/architecture/04-solution-strategy.md).
