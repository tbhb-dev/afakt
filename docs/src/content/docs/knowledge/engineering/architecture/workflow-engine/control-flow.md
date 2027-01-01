---
type: Architecture
title: Control flow
description: How a workflow chooses a path, repeats a step, and finishes.
x-afakt-id: 01mb6k6zabe05bvpcz16v2p2mt
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Control flow, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Control flow

Follow the [repair graph](abstract-syntax.md#build-and-check-a-patch). When a check reports a defect, it has completed its job. Control passes to `fix` and then back to `verify`. If the checker crashes before it returns a verdict, the interpreter can instead [retry that call](failure-and-cancellation.md).

## Count the work that has a limit

Allow a step to specify a visit limit. The proposed rule tests the limit before opening the next visit. At the limit, follow `onLimit` without incrementing the count or starting work. Leave the limit out for a step that can repeat indefinitely.

| Verdicts in order | Build visits | Fix visits | Verify visits | Return |
| --- | --- | --- | --- | --- |
| Pass | 1 | 0 | 1 | Passed |
| Fail, pass | 1 | 1 | 2 | Passed |
| Fail twice, pass | 1 | 2 | 3 | Passed |
| Fail three times, pass | 1 | 3 | 4 | Passed |
| Fail four times | 1 | 3 | 4 | Unresolved |

A limit of three trips through a loop that checks and then fixes could leave the last patch unchecked. Counting repairs gives the third fix its own verification. Routing failure back to `build` would count the initial build against the same budget as repairs. Use separate steps when they need separate budgets.

## Check cycles

Look for a path that can repeat without consuming a finite budget. Include routes taken when a limit runs out. For example, an exhausted step whose limit route leads back to itself can spin without opening a visit. A cycle that waits for another event can serve a long-lived workflow. Can the checker distinguish those cases and show the author the path?

A visit bound alone says little about elapsed time. One visit can wait for input or make repeated attempts. Check the [attempt budget](dynamic-semantics.md) separately.
