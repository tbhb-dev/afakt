---
type: Term
title: invalidation event
x-afakt-id: 01majw4zydf0482ent39ashak6
description: A notification identifying changed state and its revision so clients can fetch it.
x-afakt-term-status: approved
tags: [events]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

It says what changed as `{kind, id, revision}` and never holds the new state. Clients read the resource again for that. afakt plans to send these as CloudEvents with a subject such as `afakt.events.<project>.<kind>.<resource>`. It doesn't produce any yet, though the [outbox](outbox.md) table already checks the form of that subject. See [records, outbox, and events](../engineering/architecture/08-crosscutting-concepts.md).
