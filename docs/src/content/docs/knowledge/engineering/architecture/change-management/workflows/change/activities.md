---
type: Architecture
title: Activities and waits of the change workflow
description: What the change workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmkqe4crcy7n8cjdwfmy
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the change workflow

This page lists what the [change workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadChange` | Reads the change with its steps, verdicts, answers, attempts, blockers, holds, and pauses, and the other changes at its targets, all in one transaction | It only reads |
| `FillProcedure` | Writes a version from the procedure and the targets | It finds the version with the same values |
| `CheckSteps` | Lists missing parts, such as a check or a way back, and a step without a way back that isn't last. The list also has the [targets that the version has to cover](permission.md#targets-of-a-version) and doesn't, and each step for a program or an agent at a target without an integration. It stores who has to decide | It gets the same answer |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../../work-management/workflows/work-item/activities.md#activities) | |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](../common-rules.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `prepare` to the change, and the link to the launch. Next to the ID are the targets that this agent may read | It finds the ID and the link |
| `StoreSteps` | Checks what the agent left, and stores it as a version or as one of the other [results](index.md#after-an-attempt) | It finds the records of that launch |
| `ReadTargets` | Reads the targets through their integrations, and compares them with the version. For a target without one, it takes the observation | It only reads |
| `StartAttempt` | Checks the [conditions](permission.md#conditions-for-the-start), and writes the attempt with its targets. From a `halfway` attempt of this change, it takes them over in the same transaction | It finds the attempt that's `running` |
| `RunCheck` | Looks once at each target, for a version that says `stay`, and stores the result with the version | It only looks again |
| `FinishChange` | Sets `done`, if the newest attempt has `succeeded` | The change is `done` already |
| `DropChange` | Sets `dropped` with the reason, if no attempt of the change is `running` or still has targets. A `halfway` attempt with targets is no obstacle if [the version says `stay`](#the-end-of-a-halfway-change). In both cases, the targets are free in the same transaction | The change is `dropped` already |

### The end of a halfway change

While a `halfway` attempt still has targets, `DropChange` accepts the change only under these conditions, and checks them in its transaction:

1. The newest version says `stay`, and covers each target that the change has altered.
2. That version has the verdict `Approved`.
3. Each of its checks has passed, after the end of the last attempt at these targets. That can also be one for an incident.
4. No attempt is `running` there.

The targets are then free for others. The attempt stays `halfway` in the history. After a later attempt has led back, no attempt has targets any more, and somebody can drop the change without `stay`.

## Signals and waits

`wake` is the only signal. The limits come from [What work waits for](../../../work-management/waiting.md#kinds-of-wait).

| It waits for | Ends with | Limit |
| --- | --- | --- |
| An agent for `prepare` | The output of its message, also while the launch goes on. If the launch ends during that turn, its reason | The launch's own time limit |
| Steps from a person | A wake after the new version | 1 day |
| A verdict | The end of the review workflow | 1 hour, or 1 day for a person |
| The operator's yes, or another answer | A wake after it | 1 day |
| What a person sees at a target | A wake after their answer | 1 day |
| A blocker | A wake after its end | None |
| A target | A wake when it's free | 1 hour |
| The end of a hold, or the saved logs if it's the hold of its own incident | A wake after it | 1 day |
| The attempt | The end of its workflow | None. Its steps have limits of their own |

After a limit, afakt tells somebody, and the wait goes on. No limit lets a change start without its permission.

## Records

It writes the versions of the steps from a launch or a procedure, who has to decide, and the agent for `prepare`. Observations before the start and the results of the checks for `stay` come from here too. It also writes its questions, each review and each attempt when it opens one, and the end of the change. The results and the end of an attempt come from the attempt workflow.
