---
type: Architecture
title: Data flow
description: How values pass between steps and across repeated visits to a step.
x-afakt-id: 01mb6k6zabfvqv6gy4st9psddr
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Data flow, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Data flow

The [second verification](configuration.md#identify-a-visit) is checking `patch1`. The first rejected `patch0`. A guard that reads the most recent completed verdict would reject the new patch before the check finishes.

## Read a visit

Keep the inputs and outputs of earlier visits available to expressions. Default to the latest visit. The following notation illustrates the proposed lookup rules. The expression language and indexing syntax remain open.

| Expression | Value during the second check |
| --- | --- |
| `steps.verify.visitCount` | 2 |
| `steps.verify.input` | `patch1` |
| `steps.verify.output` | Unavailable |
| `steps.verify.visits[1].output.verdict` | `failed` from visit number 1 |
| `steps.verify.attempts[1].status` | `running` from visit number 2 |

An unavailable value differs from an explicit null. Can the [checker](checking-definitions.md) prove that a result exists on every route to its use? If a branch skips the check this time, a result from a previous pass might still exist. Should a reference require evidence that the check ran on this pass?

## Pass evidence to a repair

Bind the rejected candidate and its findings to the input of `fix`. A proposed retry reuses that input. A later visit can bind a different patch. Should an attempt also receive validation errors from its predecessor? Keep that feedback distinguishable from the visit input.

Collect concurrent results by item identity. If item B finishes before A, the caller still needs to know which findings belong to A. How should a parent inspect a child's earlier visits after the child returns? What storage cost would unrestricted lookback impose on a workflow that never ends?
