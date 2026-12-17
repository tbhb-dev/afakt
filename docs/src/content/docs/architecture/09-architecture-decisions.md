---
description: Where afakt's architecture decisions are recorded.
status: draft
tags: [afakt, architecture]
title: Architecture decisions
type: Architecture Overview
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:1d3ff632d7f571b2
    at: "2026-12-17T16:16:03Z"
---

# 9. Architecture decisions

afakt records its decisions in `docs/src/content/docs/decisions/`, one file per decision, as the [decision records standard](../reference/standards/decision-records.md) describes. That directory has no records yet.

The choices in [section 4](04-solution-strategy.md) are the first candidates for records:

- Temporal workflows run every stage, with no stand-in loops.
- Every agent run is in a microVM.
- One `afakt` binary serves every role.
- The public API is REST and JSON under `/api/v1`, written as OpenAPI first.
- The store's outbox is the event record, and NATS only fans out.
- Agent runs make no commits. Their output comes back as drafts.
