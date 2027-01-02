---
type: Trust Zone
title: "The user's account (Z3)"
sidebar:
  order: 3
description: "afakt, each supervisor, the state folder, and the terminal."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mafc4gspebdr7gjrrwnt11n4
x-afakt-label: Z3
---

# The user's account (Z3)

`afakt`, each supervisor, the user's server and workers, the state folder, and the terminal.

| Trust |
| --- |
| Trusted |

It's one zone, because these processes and the user's other programs all have the same rights.

## Boundaries

- Guest to supervisor ([TB2](../boundaries/guest-to-supervisor.md))
- Guest to `afakt` and the terminal ([TB3](../boundaries/guest-to-terminal.md))
- Local process to supervisor ([TB4](../boundaries/local-process-to-supervisor.md))
- `afakt` to the registry ([TB5](../boundaries/command-to-registry.md))
- Supervisor to the server ([TB6](../boundaries/supervisor-to-server.md))
- Server to the model provider ([TB7](../boundaries/server-to-model-provider.md))
- Supervisor to the internet ([TB8](../boundaries/supervisor-to-internet.md))
- Server to the registry ([TB9](../boundaries/server-to-registry.md))
- Server to the token and signature services ([TB10](../boundaries/server-to-signature-services.md))
- `afakt` to the telemetry collector ([TB11](../boundaries/command-to-telemetry-collector.md))
- Server and workers to Temporal ([TB12](../boundaries/server-and-workers-to-temporal.md))
- Webhook sender to the server ([TB13](../boundaries/webhook-sender-to-server.md))
