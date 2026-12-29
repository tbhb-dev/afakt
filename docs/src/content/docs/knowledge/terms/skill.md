---
type: Term
title: skill
x-afakt-id: 01mb031s8bfjsv2grxb3rbs7tb
description: A folder with instructions and files that a harness loads when a task needs them.
x-afakt-term-status: draft
tags: [agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
updated: "2026-12-29"
---

Claude Code, Codex, and Antigravity each look for skills in the home folder or the repository. A skill can also run commands. With `none`, `repository_settings` of the [agent spec](agent-spec.md) keeps the skills of a repository out, and [skills that a caller names](../engineering/architecture/agents/spec/index.md#skills) come later.
