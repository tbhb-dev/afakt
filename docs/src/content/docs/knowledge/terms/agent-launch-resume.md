---
type: Term
title: agent launch resume
x-afakt-id: 01majw4zx6fzcrre8fpd6wnnyf
description: A new launch that continues an earlier agent session from its saved state.
x-afakt-term-status: draft
tags: [agents, sessions]
x-afakt-relations:
  distinct-from: [workspace-resume.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

The new [agent launch](agent-launch.md) loads the conversation of the [agent session](agent-session.md) from the home folder. A [workspace resume](workspace-resume.md) is something else: it attaches a suspended workspace to a new workload. Continuing a session needn't restore one, such as when afakt never suspended the workspace. afakt plans both, and neither works yet. See [launches](../engineering/architecture/workloads/lifecycle.md).
