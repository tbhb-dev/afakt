---
type: Term
title: data plane
x-afakt-id: 01majrkvr6fzxsx5dvk01nejnv
description: The components that run work and pass its traffic.
x-afakt-term-status: approved
tags: [deployment]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

It takes in workers, workload guests, workload supervisors, and the gateways for model and network traffic. afakt plans for these components to enforce what the server decides. On `main` today, a workload runs its supervisor and guest without a server, except that LLM profiles and private images need the server there too. See the [solution strategy](../engineering/architecture/04-solution-strategy.md).
