---
description: Known risks and gaps in afakt's architecture.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
tags: [afakt, architecture]
title: Risks and technical debt
type: Architecture Overview
---

# 11. Risks and technical debt

| Item | Risk or debt | Handling |
| --- | --- | --- |
| No VM driver | Launches can't run real guests until a driver implements `port.SandboxDriver`. | The macOS Virtualization.framework driver is next. |
| Sandbox and workload names | Main uses `sandbox` for the layers the domain now calls a workload, and `SandboxDriver` for the VM provider port. | One mechanical rename to `workload` and `VMProvider`. |
| No authentication | The API has no sign-in. | Every listener binds only to loopback until sign-in is designed. |
| In-memory store | The server forgets everything on restart. | Postgres has the same schema and passes the same tests. Wiring it in is pending. |
| Embedded Temporal | The development server isn't meant for shared use. | A shared deployment points at an external Temporal service. |
| Placeholder packages | Several adapters and support packages are only a `doc.go`. | Each is filled when its feature lands. |
