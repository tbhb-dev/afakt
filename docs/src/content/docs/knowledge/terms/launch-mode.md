---
type: Term
title: launch mode
x-afakt-id: 01majw4zwcezrs5xdyddc61jy5
description: The choice between collecting output and driving an interactive session over ACP.
x-afakt-term-status: approved
tags: [agents, sessions]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

A `headless` launch takes one prompt, and afakt captures and parses what the harness prints. An `acp` launch drives the harness over the [Agent Client Protocol](agent-client-protocol.md), so people can follow and steer it. Either way, the conversation is an [agent session](agent-session.md) whose transcript afakt plans to keep. Both modes are still plans, as the [introduction](../engineering/architecture/01-introduction-and-goals.md) describes.
