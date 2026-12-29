---
type: Term
title: agent profile
x-afakt-id: 01majw4zw3fzp9dwm2sbqag24k
description: The defaults and limits for an agent, including its harness, models, security level, and network rules.
x-afakt-term-status: approved
tags: [agents]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
updated: "2026-12-29"
---

It can also specify accounts, MCP servers, skills, sandbox settings, and instructions. In afakt's plan, a caller may narrow it for an agent but never widen it. A workload doesn't refer to a profile. An agent profile isn't an [LLM profile](llm-profile.md), which pairs a model provider with a secret. afakt doesn't read agent profiles today. [Agent execution](../engineering/architecture/agents/execution.md#the-agent-profile) has the details.
