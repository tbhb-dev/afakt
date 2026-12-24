---
type: Term
title: session owner
x-afakt-id: 01majw4zwyfkd99mt6qhqjbpj1
description: The server managing a session's ACP client and transcript.
x-afakt-term-status: approved
tags: [sessions]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans for one [`afakt server`](afakt-server.md) at a time to be the protocol client of each session. It appends the transcript and fences writer actions, so a client that has lost the [writer lease](writer-lease.md) can't act. Its own claim is the [owner lease](owner-lease.md), which another server can take over when it lapses. afakt doesn't manage sessions yet. The [runtime view](../engineering/architecture/06-runtime-view.md) describes the takeover.
