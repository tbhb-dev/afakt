---
description: Where afakt's architecture decisions are recorded.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
tags: [afakt, architecture]
title: Architecture decisions
type: Architecture Overview
---

# 9. Architecture decisions

afakt records its decisions in `docs/decisions/`, one file per decision, as the [decision records standard](../reference/standards/decision-records.md) describes. That directory has no records yet.

The choices in [section 4](04-solution-strategy.md) are the first candidates for records:

- Temporal workflows run every stage, with no stand-in loops.
- Every agent run is in a microVM.
- One `afakt` binary serves every role.
- The public API is REST and JSON under `/api/v1`, written as OpenAPI first.
- The store's outbox is the event record, and NATS only fans out.
- Agent runs make no commits. Their output comes back as drafts.
