---
description: The people and systems afakt talks to, and over which interfaces.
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
title: Context and scope
type: Architecture Overview
---

# 3. Context and scope

## Business context

The view `context` in [workspace.dsl](workspace.dsl) shows afakt with the operator, GitHub and any telemetry source.

![System context](diagrams/structurizr-context.svg)

| Partner | Exchange with afakt |
| --- | --- |
| Operator | Checks health and version over the HTTP API. Launches agents and reviews drafts. |
| GitHub | Sends push events to the webhook. afakt verifies the HMAC signature and logs the push. |
| Telemetry source | Exports traces to the OTLP receiver. afakt logs the first span of each request. |

## Technical context

Every listener binds to loopback. The server listens on one TCP port, 8080 by default.

| Interface | Path or transport |
| --- | --- |
| HTTP API | `GET /api/v1/version`, `GET /api/v1/health` |
| Probes | `GET /healthz`, `GET /readyz` on server and worker |
| GitHub webhook | `POST /webhooks/github` |
| OTLP receiver | `POST /v1/traces`, JSON, 1 MiB limit |
| Guest control | vsock from guest to host, with yamux streams |

## Out of scope

Hosting the repositories, running CI and holding the model provider accounts stay with external systems.
