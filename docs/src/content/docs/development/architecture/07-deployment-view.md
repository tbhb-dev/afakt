---
description: Where afakt's processes run and how they're built.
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
title: Deployment view
type: Architecture Overview
---

# 7. Deployment view

## Local development

- One machine runs `afakt server`, which embeds Temporal, NATS, the OCI registry and SQLite. Everything binds to loopback.
- `afakt worker` can run on the same or another machine, pointed at a Temporal service with `AFAKT_TEMPORAL_ADDRESS` and `AFAKT_TEMPORAL_NAMESPACE`.
- `images/vm-base` builds the Linux guest image per architecture and proves a boot on Virtualization.framework on macOS.

## Shared deployment

- A shared deployment runs the server against an external Temporal service and Postgres, with workers on the machines that host microVMs.
- Workers run directly on their hosts, not in containers, because they start microVMs.

## Build

Bazel builds every binary and image. Releases are signed from the start: Sigstore for every artifact, plus Developer ID signing and notarization on macOS.
