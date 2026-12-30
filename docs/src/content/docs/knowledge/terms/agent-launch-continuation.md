---
type: Term
title: agent launch continuation
x-afakt-id: 01majw4zx6fzcrre8fpd6wnnyf
description: A new launch that continues an earlier agent session from its saved state.
x-afakt-term-status: draft
tags: [agents, sessions]
x-afakt-relations:
  distinct-from: [saved-memory.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T14:40:00Z"
updated: "2026-12-29"
---

The new [agent launch](agent-launch.md) loads the conversation of the [agent session](agent-session.md) from the home folder. A resume from [saved memory](saved-memory.md) isn't a continuation, because the same launch goes on there. What a new launch keeps follows from the [continuation policy](continuation-policy.md). afakt plans this, and it doesn't work yet. See [after a crash](../engineering/architecture/agents/tasks-and-conversations.md#after-a-crash).
