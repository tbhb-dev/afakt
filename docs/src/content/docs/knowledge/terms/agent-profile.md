---
type: Term
title: agent profile
x-afakt-id: 01majw4zw3fzp9dwm2sbqag24k
description: A named set of an agent's harness, models, restrictions, and highest security level.
x-afakt-term-status: approved
tags: [agents]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
updated: "2026-12-29"
---

A person creates an `AgentProfile`, and each change makes a new version. A task or conversation that names it keeps the version that it got, so a later change doesn't affect it. Its list `llmProfiles` limits the accounts, and the server picks one for each [instance](workload-instance.md). A caller who wants something narrower sends an inline [agent spec](agent-spec.md) instead (proposed). A workload doesn't refer to a profile. An agent profile isn't an [LLM profile](llm-profile.md), which pairs a model provider with a secret. afakt doesn't read agent profiles today. See [tasks and conversations](../engineering/architecture/agents/tasks-and-conversations.md#names-below-the-types) and [the agent profile](../engineering/architecture/agents/execution.md#the-agent-profile).
