---
type: Term
title: agent launch request
x-afakt-id: 01majw4zw6emw89xttwseerxrb
description: A request to run an agent on a task.
x-afakt-term-status: approved
tags: [agents]
x-afakt-relations:
  distinct-from: [agent-launch.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-28"
---

A person, an agent, or an automation can send one. Today, `POST /api/v1/agent-launch-requests` on the server's Unix socket accepts a request for a named worker from the server's own user. It can name a commit of a repository on the server's computer, which the agent then starts in. After checking that commit and the [LLM profile](llm-profile.md), the server starts `AgentLauncher` on `agents/<worker>` in Temporal. No `afakt` command sends one yet, and the server returns a launch's result on the same socket. [Agent execution](../engineering/architecture/agents/execution.md#launches-in-the-servers-database) describes the planned design, where an [agent dispatcher](agent-dispatcher.md) would turn a request into an [agent launch](agent-launch.md) or refuse it, but that workflow doesn't exist yet.
