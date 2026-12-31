---
type: Architecture
title: Signals in the incident workflow
description: How a signal joins an incident or opens one, and how afakt merges two incidents that are the same.
x-afakt-id: 01mb12wmmge1jt9zpnztagazhy
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Signals, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Signals in the incident workflow

This page says how signals get to the [incident workflow](index.md), and what happens to a duplicate.

## Signals

**Whoever has a signal calls `JoinOrOpen` in the work service.** In one transaction, it looks for an incident of the same product and place that isn't over. The signal joins that one. Without one, the same call opens an incident and sets its level and its time, together with [its hold](end.md#the-hold-while-its-open). If the signal is neither an alarm nor a check, the caller also picks the kind of effect, for the [key of the failure](../../../problem-management/workflows/gaps.md#gaps-in-the-model). Alarms that arrive at the same moment still make one incident this way. For an alarm with `affects-users`, that's the transaction that stores the alarm.

A signal that joins adds its check to the end condition. The workflow gets a wake:

| State | What a new signal changes |
| --- | --- |
| `responding`, `acting`, `checking` | The next launch gets it. The one that runs doesn't change |
| `waiting`, `handed-over` | Nothing, unless the incident gets worse. After three failed launches in a row, only the operator hears about that |
| `watching`, `closing` | If its check fails, the incident is `open` again |
| `closed`, `dismissed` | Another incident opens, with a link to this one |

### Duplicate incidents

**Sometimes, two incidents turn out to be one.** An example is an outage of two environments for the same reason. Either the responder of the later one says so in its result, or the operator does. `MergeIncidents` then sets that one to `dismissed`, with a link to the earlier one.

A merge doesn't need the [conditions for dismissing](end.md#not-an-incident), because the earlier incident takes over the failed checks and the temporary steps. These count instead:

1. Neither incident is over.
2. The later one has no step under way. A merge by the operator waits until that step has ended.
3. If the later one is one of the five cases, the operator has agreed.

**Everything moves in one transaction:** the signals, places, checks, holds, saved logs, temporary steps, open reviews, and work items. The earlier one also takes the higher level and the shorter time. Meanwhile, each environment stays on hold. The end condition then has the checks of both. If the earlier one was `restored` and a check that moved fails, it's `open` again.

Signals can also move the other way, to a new incident.
