---
type: Term
title: attach envelope
x-afakt-id: 01majw4zx3ee09rt62e04dn1pj
description: One sequenced transcript event delivered over an attachment.
x-afakt-term-status: approved
tags: [sessions, events]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

It has the form `{seq, session, epoch, kind, payload}`. A [session attach](session-attach.md) replays from a cursor, which is the `seq` of an envelope. afakt plans to send these, and nothing does yet, as the [runtime view](../engineering/architecture/06-runtime-view.md) describes the design.
