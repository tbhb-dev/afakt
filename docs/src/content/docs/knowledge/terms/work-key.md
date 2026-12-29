---
type: Term
title: work key
x-afakt-id: 01majw4zwjfrq8n00a88djyw8e
description: A caller-supplied name used to prevent concurrent launches of the same work.
x-afakt-term-status: approved
tags: [agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-28"
---

A project allows one live [agent launch](agent-launch.md) for each key, and the plan has the [agent dispatcher](agent-dispatcher.md) refuse a second one as `twin`. That way, two callers can't start the same piece of work at once. afakt doesn't accept work keys yet. See [agent execution](../engineering/architecture/agents/execution.md#launches-in-the-servers-database).
