---
type: Term
title: continuation policy
x-afakt-id: 01mb031s7pefk8penw0jkc9b7f
description: The setting of a task or conversation for what a new launch keeps from the launches before it.
x-afakt-term-status: draft
tags: [agents]
x-afakt-synonyms:
  - label: carry-over
    status: deprecated
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
updated: "2026-12-29"
---

Its field is `spec.continuationPolicy`, with the values `Session`, `Memory`, and `None`. `Session`, the default, keeps the conversation and everything that the harnesses left behind. *Memory* is what a harness notes for itself to read in a later conversation, and isn't [saved memory](saved-memory.md). The repository's files and installed packages stay with every value. Nobody has built it. See [continuation policy](../engineering/architecture/agents/tasks-and-conversations.md#continuation-policy).
