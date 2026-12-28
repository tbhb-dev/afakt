---
type: Term
title: agent launch continuation
x-afakt-id: 01majw4zx6fzcrre8fpd6wnnyf
description: A new launch that continues an earlier agent session from its saved state.
x-afakt-term-status: draft
tags: [agents, sessions]
x-afakt-relations:
  distinct-from: [workspace-resume.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T14:40:00Z"
updated: "2026-12-28"
---

The new [agent launch](agent-launch.md) loads the conversation of the [agent session](agent-session.md) from the home folder. You continue an agent launch, but you resume a workspace: a [workspace resume](workspace-resume.md) attaches a suspended workspace to a new workload. A continuation doesn't need one if afakt never suspended the workspace. afakt plans both, and neither works yet. See [launches that follow each other](../engineering/architecture/agents/execution.md#launches-that-follow-each-other).
