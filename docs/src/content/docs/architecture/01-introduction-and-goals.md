---
description: What afakt is for, the goals it serves and who uses it.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
tags: [afakt, architecture]
title: Introduction and goals
type: Architecture Overview
---

# 1. Introduction and goals

## Requirements overview

afakt is a software factory. It runs coding agents on the repositories it's given, and every agent run happens in its own Linux microVM, started and tracked by a Temporal workflow. The work a run produces comes back as drafts for review. A run never commits or pushes by itself.

Main builds the skeleton of that system today:

- `afakt server` serves the HTTP API, the GitHub webhook and the OTLP trace receiver, and hosts an embedded Temporal service, message bus, OCI registry and store.
- `afakt worker` runs activities from a Temporal task queue.
- `afakt-guest-init` is PID 1 inside a guest microVM and answers the host's control calls.
- The agent launch workflows and the workload lease logic exist and are tested against a fake VM provider. No real VM provider is wired in yet.

## Quality goals

| Priority | Goal | What it means here |
| --- | --- | --- |
| 1 | Isolation | Every agent run executes in a microVM. A guest can't reach the host or other guests except through the control connection. |
| 2 | Durability | A launch survives restarts of the server or a worker, because Temporal holds its state. |
| 3 | Operability | One binary, loopback-only listeners by default, and health and readiness probes on every process. |
| 4 | Evolvability | The domain and application layers depend only on ports, so drivers, stores and transports can change without touching them. |

[Section 10](10-quality-requirements.md) turns these goals into scenarios.

## Stakeholders

| Role | Expectation |
| --- | --- |
| Operator | Runs afakt on their own machines, starts agent work and reviews what comes back. |
| Contributor | Changes afakt and needs to know where each responsibility lives. |
| Reviewer | Judges changes and agent drafts against the architecture described here. |
