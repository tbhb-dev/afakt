---
type: Term
title: external event
x-afakt-id: 01mayjn6wtf6rsb36253mye059
description: A message that says that something may have changed in a system outside afakt, such as GitHub.
x-afakt-term-status: draft
tags: [events]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:20:00Z"
updated: "2026-12-28"
---

afakt publishes one for each webhook about a pull request, and plans to do so for each webhook that it understands. The plan has one part of the server read it. That part looks at the outside system and changes afakt's own record, which sends a [change event](change-event.md). See [how the two differ](../engineering/architecture/events/index.md#change-events-and-external-events).
