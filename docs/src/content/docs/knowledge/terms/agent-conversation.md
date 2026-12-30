---
type: Term
title: agent conversation
x-afakt-id: 01mb24efzwezpsysa0bcjnnmk8
description: A conversation with an agent that takes further messages, also days apart.
x-afakt-term-status: draft
tags: [agents, sessions]
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

An `AgentConversation` has one [agent](agent.md) and lasts until somebody deletes it. Its operator or creator can change its profile, which can also add rights. Between turns it can give up its virtual machine, and a later message continues with the same files. The harness's own state is the [agent session](agent-session.md). Nobody has built it yet. See [tasks and conversations](../engineering/architecture/agents/tasks-and-conversations.md).
