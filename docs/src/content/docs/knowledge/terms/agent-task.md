---
type: Term
title: agent task
x-afakt-id: 01mb24efzwfn6954kc6trkk0zv
description: One piece of work for an agent, which ends in a result.
x-afakt-term-status: draft
x-afakt-everyday-word: true
tags: [agents]
x-afakt-synonyms:
  - label: task
    status: admitted
    note: Where the context is clear.
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
  distinct-from: [agent-conversation.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

A person, a script, or a workflow creates an `AgentTask`, such as for a review, and nobody can change its spec afterward. It has one [agent](agent.md) and takes no messages. After a crash it continues by itself, once by default. An [agent conversation](agent-conversation.md) is the type that takes further messages. afakt hasn't built either. See [tasks and conversations](../engineering/architecture/agents/tasks-and-conversations.md).
