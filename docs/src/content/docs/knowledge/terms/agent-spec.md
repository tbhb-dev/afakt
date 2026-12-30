---
type: Term
title: agent spec
x-afakt-id: 01mazybemfemyar5c71sasbknz
description: The harness, model, and limits that a task or conversation gives inline instead of naming a profile.
x-afakt-term-status: approved
tags: [agents, workloads]
x-afakt-relations:
  distinct-from: [agent.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T04:05:00Z"
updated: "2026-12-29"
---

It's an `AgentProfileSpec` at `spec.agent.spec` of the [agent](agent.md) of an [agent task](agent-task.md) or [agent conversation](agent-conversation.md). A spec has either this or the name of an [agent profile](agent-profile.md), never both. Its fields cover the [harness](agent-harness.md), the [LLM profiles](llm-profile.md), the mode, the model, the effort, the harness's settings, and the security level. The prompt, the time limits, and the [workload template](workload-template.md) are outside it. Nobody can use one yet. See [names below the types](../engineering/architecture/agents/tasks-and-conversations.md#names-below-the-types) and the [rules for each field](../engineering/architecture/agents/spec/fields.md).
