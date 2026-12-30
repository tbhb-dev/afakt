---
type: Term
title: agent
x-afakt-id: 01majw4zvtfffr5g4t34jtwhsr
description: The ID, rights, and state that tasks and conversations have in common, inside the server.
x-afakt-term-status: approved
tags: [agents]
x-afakt-relations:
  distinct-from: [agent-harness.md, agent-launch.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-29"
---

It's an identity for an AI model that reasons and acts, while the [harness](agent-harness.md) is the program that runs it. Callers don't create one. They create an [agent task](agent-task.md) or an [agent conversation](agent-conversation.md), and the server creates the agent in the same step. An agent has neither a route nor a spec of its own. afakt runs it in one or more [launches](agent-launch.md), one after another. In the plan, a task's rights can only shrink after its creation, while a change of a conversation's profile can add some. A workload that the server creates for one agent never serves another, and each [instance](workload-instance.md) has one provider. afakt hasn't built tasks or conversations yet. See [the agent behind both](../engineering/architecture/agents/tasks-and-conversations.md#the-agent-behind-both) and [agent identity](../engineering/architecture/agents/identity.md).
