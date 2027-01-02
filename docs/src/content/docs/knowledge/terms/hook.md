---
type: Term
title: hook
x-afakt-id: 01mb031s80fa9916cfykthwgt5
description: A command that a harness runs at a set point of its work, such as before a tool call.
x-afakt-term-status: draft
x-afakt-everyday-word: true
tags: [agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
updated: "2026-12-29"
---

A hook can refuse what the harness is about to do. afakt plans to use one to check [each shell command](../engineering/architecture/agents/spec/rendering.md#allowed-commands). A hook is part of the harness, so it prevents mistakes and is no security boundary. In Antigravity, a hook that fails lets the action run.
