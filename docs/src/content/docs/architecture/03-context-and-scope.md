---
description: The people and systems afakt talks to, and over which interfaces.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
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
| Operator | Reads health and version over the HTTP API today. Later starts launches and reviews drafts. |
| GitHub | Sends push events to the webhook. afakt verifies the HMAC signature and logs the push. |
| Telemetry source | Exports traces to the OTLP receiver. afakt logs the first span of each request. |

## Technical context

Every listener binds to loopback. The server listens on one TCP port, 8080 by default.

| Interface | Path or transport | State on main |
| --- | --- | --- |
| HTTP API | `GET /api/v1/version`, `GET /api/v1/health` | Built |
| Probes | `GET /healthz`, `GET /readyz` on server and worker | Built |
| GitHub webhook | `POST /webhooks/github` | Built: verifies and logs |
| OTLP receiver | `POST /v1/traces`, JSON, 1 MiB limit | Built: logs |
| Guest control | vsock from guest to host, with yamux streams | Guest side built, host side not wired |

## Out of scope

Hosting the repositories, running CI and holding the model provider accounts stay with external systems.
