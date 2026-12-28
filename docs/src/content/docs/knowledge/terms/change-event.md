---
type: Term
title: change event
x-afakt-id: 01majw4zydf0482ent39ashak6
description: A message that says which of afakt's own records changed, so that readers can read it again.
x-afakt-term-status: draft
tags: [events]
x-afakt-synonyms:
  - label: invalidation event
    status: deprecated
x-afakt-relations:
  distinct-from: [external-event.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:20:00Z"
updated: "2026-12-28"
---

It has the record's kind, ID, and revision, and never its new state. afakt plans to write it to the [outbox](outbox.md) together with the change, and to publish it as a CloudEvents message through NATS. An [external event](external-event.md) is about a record in another system, and doesn't go through the outbox. See [the event format](../engineering/architecture/events/envelope.md).
