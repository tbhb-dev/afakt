---
type: Term
title: outbox relay
x-afakt-id: 01majw4zybf4mbf01bpaqe989y
description: The workflow that publishes pending outbox events.
x-afakt-term-status: approved
tags: [events]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans for this one workflow to publish each row of the [outbox](outbox.md) to the `AFAKT_EVENTS` JetStream stream, with the row's ID to drop repeats. The store code can already hand out rows and mark them published. No workflow calls it, and nothing reaches a stream yet. See [records, outbox, and events](../engineering/architecture/08-crosscutting-concepts.md) for the design.
