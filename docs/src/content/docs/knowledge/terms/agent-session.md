---
type: Term
title: agent session
x-afakt-id: 01majw4zwrfwnavyyrt2810ndr
description: A conversation and its persistent state and transcript.
x-afakt-term-status: approved
tags: [sessions, agents]
x-afakt-relations:
  distinct-from: [agent-conversation.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-29"
---

In the plan, its state includes the harness's own session ID. A session can continue after its launch ends. Within one launch there can also be more than one session, one at a time. An [agent conversation](agent-conversation.md) is something else: the object that a caller sends messages to, which can have sessions of more than one harness over time. afakt plans to keep the transcript on the server, and doesn't store any today. The [runtime view](../engineering/architecture/06-runtime-view.md) shows how a client follows a session.
