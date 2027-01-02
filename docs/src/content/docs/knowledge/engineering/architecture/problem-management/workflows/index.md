---
type: Index
title: Workflows of problem management
description: How a Temporal workflow takes a problem from its first case to the evidence that its cause is gone, and who starts what.
status: draft
updated: "2026-12-29"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of problem management

Which records there are is up to the [problem model](../index.md). These pages say what moves them. For that, afakt has one workflow in Temporal, the [problem workflow](problem/index.md). One run takes care of one problem, from its first case until it's `solved`, `accepted`, or `dropped`. None of it has code yet, and everything here is a proposal.

**An investigation doesn't have a workflow of its own.** Like the watch after the fix, it's a step of the problem workflow. For the fix itself, there's a [work item](../../work-management/workflows/work-item/index.md) with its own workflow.

These pages have the rest:

- [Common rules](common-rules.md)
- [Gaps in the model](gaps.md)

## Who starts what

![The work service starts the problem workflow when a problem opens. The problem workflow starts the review of an explanation or of a proposal to accept. It also writes the work items for the fixes, and the work service starts their workflows. The work service does the same for a change that an investigation requests, and for each question. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Problem workflow | The work service | A problem opens, also when it opens again |
| Work of the kind `investigate` | The problem workflow | The problem has [a reason and the turn](problem/investigation.md#the-start-of-an-investigation) |
| Review of an explanation, or of a proposal to accept a problem | The problem workflow | A version needs a verdict |
| Work of the kind `Verify` for an explanation | The problem workflow | The fixes are in use, and [a test decides](problem/fixes.md#the-watch-or-a-test) |
| Work item workflow | The work service, as for every item | The problem workflow has written the item for a fix |
| Change workflow | The work service, as for every change | An `investigate` agent has requested a change in a test environment |
| Question workflow | The work service, as for every question | An agent or the problem workflow asks |

**Builds and attempts don't start here.** The problem workflow writes work items, and each item then needs its own review. If a fix alters something outside the code, the plan of its item contains the change.

### The first case

One function of the work service finds the problem for a failure or creates one. It's called `AddCase`, and it's the only call that attaches a failure to a problem. In one transaction, it looks for a problem [with the same key](gaps.md#gaps-in-the-model) and adds the case. It creates a problem only if there's none. If the same failure happens twice at the same moment, there's still only one problem.

**A case never goes back to a problem that it didn't fit** (proposed). `AddCase` leaves that problem out, and also its duplicates. If more than one other problem has the key, an `open` one comes first, and then the one with the newest case.

The [signs](../problems.md#when-afakt-opens-a-problem) that lead to a call are in the model, and these are the callers:

| Sign | Who calls `AddCase` |
| --- | --- |
| An incident | The [workflow for incidents](#what-incidents-have-to-deliver) |
| A failed launch, check, or merge | The work service, when it stores the failure. For a check on a target branch, it waits until [the repeat](../../work-management/workflows/index.md#a-failed-check-on-a-target-branch) has passed. For the first one, it only stores what failed. The second one within 90 days, for another subject, opens the problem, with both as cases |
| The same failure again, although its cause has a `Defect` | For an incident, its workflow, once it's `restored`. The older `Defect` doesn't count as a known cause (proposed). For any other failure, the work service, without waiting for a second one |
| A failure that a finished work item should have ended | The same |
| A budget that runs out | The program that works out the objectives |
| A suspicion | The person or the agent that has it, with a command |

What happens next depends on the problem that it finds:

| The problem is | A new case |
| --- | --- |
| `open` | Wakes its workflow, which looks [whether the explanation still counts](problem/investigation.md#new-cases) |
| `solved` | Opens it again, unless the case is about an old version of a library |
| `accepted` | Counts. At the limit of the acceptance, the problem opens again. Its date does the same, without a case. A severity that rises to 3 or 4 also opens it, for [a question to the operator](problem/fixes.md#acceptance) |
| `dropped` | Opens it again. For a duplicate, the older problem gets the case |

**A failed launch, check, or merge isn't a case if an active fault explains it** (proposed), as in the [count of failed launches](../../work-management/waiting.md#kinds-of-wait).

## What incidents have to deliver

The workflows for incidents are a design of their own. This side expects the following from them:

1. **They call `AddCase` at two points.** One is when the incident is `restored` and nobody knows the cause. The other is after the time to watch, if there's no `Defect` for the cause, or nobody other than the responder has approved it.
2. **They leave the problem workflow and its agents to this side.** An incident can be `closed` as soon as the problem or the `Defect` is there. By then, nobody has to know the cause.
3. **Each incident says what failed.** The [comparison of failures](gaps.md#gaps-in-the-model) needs that. The investigation also needs the product, the places, the suspects, and the timeline.
4. **They save what a step would delete.** The incident workflow does that before every step that would destroy logs, and it takes a minute at most. This is the first step of the [response to incidents](../../incident-management/response.md#order-of-steps). It also applies after a step that failed, after a handover, and after an incident opens again.
5. **At its start, an incident only reads.** Its workflow looks for the problem with the same key, in the same order as `AddCase`, and gives the workarounds to the responder. That doesn't add a case.
6. **The incident workflow records on the problem which workarounds the responder used,** and what each one did. It also adds a new one that the responder wrote. This side only reads both.
7. **A fix can be a suspect,** like any other change or release. Until that incident is over, the problem [can't be `solved`](problem/fixes.md#conditions-for-the-end).

## Not on these pages

- **A loop that looks for improvements.** Here, a failure has to happen first, or somebody has to suspect one. A loop that searches by itself is another [origin](../../work-management/origins.md), and its items go through the same work item workflow.
- **How a fix gets to its users.** Merges, releases, and changes do that. This side only reads whether it's there. [RFC 0007](../../../../rfcs/0007-deployments/index.md) proposes that builds, checks, and deployments don't get an area of their own.
- **Objectives and their budgets.** They [have their own pages](../../service-levels/budgets.md), and only call `AddCase`.

## Open questions

1. **Is one agent for each project enough?** The proposal is yes, because most problems wait for their second case anyway. If the turn is often the longest wait, the operator can raise the number.
2. **Does a pause of a problem cover its fixes too?** The proposal is no. The price is a pause for each item, if the operator wants all the work to stop.
