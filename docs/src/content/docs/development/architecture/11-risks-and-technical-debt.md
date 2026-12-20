---
description: Design risks in afakt's architecture.
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:18b0c27e4852f616
    at: "2026-12-18T00:53:45Z"
status: draft
updated: "2026-12-18"
tags: [afakt, architecture]
title: Risks and technical debt
type: Architecture Overview
---

# 11. Risks and technical debt

| Item | Risk | Handling |
| --- | --- | --- |
| No authentication | The design doesn't yet cover sign-in. | Bind every listener to loopback until users can sign in. |
| Embedded Temporal | The embedded server is for development only. | Use an external Temporal service for shared deployments. |
