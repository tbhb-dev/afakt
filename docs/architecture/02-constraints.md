---
description: The technical and organizational limits afakt's design works within.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
tags: [afakt, architecture]
title: Constraints
type: Architecture Overview
---

# 2. Constraints

## Technical constraints

| Constraint | Background |
| --- | --- |
| Go for every process | The server, the worker and the guest init are Go. The module is `go.tbhb.dev/afakt`. |
| Bazel builds and tests everything | Every check, from Go tests to lint to these pages, is a Bazel test target, so CI runs only `bazel test`. See the [Bazel standard](../reference/standards/bazel.md). |
| Temporal for all automation | Each stage of the factory is a Temporal workflow. Nothing runs on a timer or keeps state outside a workflow. |
| Linux microVM guests | Agents run in Linux guests. On macOS the hypervisor is Virtualization.framework, so the guest image is built per architecture. |
| Layered packages | `internal/domain`, `internal/app`, `internal/adapter` and `internal/bootstrap` keep their dependency direction, which `.go-arch-lint.yml` checks. See the [Go layout standard](../reference/standards/go-layout.md). |

## Organizational constraints

| Constraint | Background |
| --- | --- |
| Public repository | The code and these pages are public under Apache-2.0. They name no private hosts or credentials. |
| No per-token billing by default | Model access starts from subscription sign-ins. Paid API keys are opt-in. |
| Every change reviewed | A change merges only after an independent review and green CI. |

## Conventions

The pages follow the [repository standards](../reference/standards/standards.md). Diagrams come from [workspace.dsl](workspace.dsl), and decisions are recorded as [decision records](../reference/standards/decision-records.md).
