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
updated: "2026-12-24"
---

A person, an agent, or an automation can send one. afakt plans to take it on `POST /api/v1/agent-launch-requests`, after which the [agent dispatcher](agent-dispatcher.md) turns it into an [agent launch](agent-launch.md) or refuses it. The API doesn't have that route yet. The [runtime view](../engineering/architecture/06-runtime-view.md) follows a request through.
