---
description: Where afakt's processes run and how they're built.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
tags: [afakt, architecture]
title: Deployment view
type: Architecture Overview
---

# 7. Deployment view

## Today

- One machine runs `afakt server`, which embeds Temporal, NATS, the OCI registry and SQLite. Everything binds to loopback.
- `afakt worker` can run on the same or another machine, pointed at a Temporal service with `AFAKT_TEMPORAL_ADDRESS` and `AFAKT_TEMPORAL_NAMESPACE`.
- `images/vm-base` builds the Linux guest image per architecture and proves a boot on Virtualization.framework on macOS.

## Target

- A shared deployment runs the server against an external Temporal service and Postgres, with workers on the machines that host microVMs.
- Workers run directly on their hosts, not in containers, because they start microVMs.

No deployment view is modeled in [workspace.dsl](workspace.dsl) yet. It's added once a shared deployment runs.

## Build

Bazel builds every binary and image. Releases are signed from the start: Sigstore for every artifact, plus Developer ID signing and notarization on macOS.
