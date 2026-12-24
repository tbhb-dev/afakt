---
type: Term
title: agent profile
x-afakt-id: 01majw4zw3fzp9dwm2sbqag24k
description: The defaults and limits for an agent's launches, including its harness, models, user, and network rules.
x-afakt-term-status: approved
tags: [agents]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
updated: "2026-12-24"
---

It can also specify accounts, MCP servers, skills, sandbox settings, and instructions. In afakt's plan, a launch may narrow it but never widen it. The plan also lets a workload have a profile, whose defaults then apply to its commands. That isn't an [LLM profile](../engineering/architecture/workloads/network-credentials.md#profiles), which pairs a model provider with a secret. afakt doesn't read agent profiles today. The [workload model](../engineering/architecture/workloads/model.md) has the details.
