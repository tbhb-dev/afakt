---
type: Index
title: Workflows of incident management
description: How a Temporal workflow takes an incident from its first signal to its end, and who starts what.
status: draft
updated: "2026-12-29"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of incident management

The [incident model](../index.md) says which records there are. These pages say what moves them. For that, afakt has the [incident workflow](incident/index.md) in Temporal. One run takes care of one incident, from its first signal until it's `closed` or `dismissed`. None of it has code yet, and everything on these pages is a proposal.

**The workflow doesn't give anybody more rights.** Whatever alters a product is an action that one of the incident's alarms allows, a [containment](../../change-management/permission.md#containment), a [change](../../change-management/index.md), or a withdrawal. Each keeps the approvals that it always needs.

**The message to the operator isn't a workflow.** [Alarm delivery](incident/operator.md#the-message-to-the-operator) sends it without Temporal, so it also goes out if a workflow is stuck.

These pages have the rest:

- [Common rules](common-rules.md)
- [Gaps in the model](gaps.md)

## Who starts what

![The work service starts the incident workflow for each new incident. The incident workflow starts a review for each containment. It also writes changes, withdrawals, work items, questions, and the cases and workarounds of problems, whose own areas start the workflows. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Incident workflow | The work service | An incident is `open` or `restored` |
| Work of the kind `respond` | The incident workflow | The incident needs its next step, or its summary |
| Work of the kind `Verify`, for an end condition | The incident workflow | No program can check it |
| Work of the kind `reproduce`, for an end condition | The incident workflow | A release has to show whether it still has the effect |
| Review of a containment | The incident workflow | The server has contained something |
| Change, work item, or question workflow | The work service, as for every one of these records | The incident workflow has written the record |
| Problem workflow, and the attempts of a withdrawal | Their own areas | The same |

**Anybody with a [signal](../incidents.md#signals) only writes it.** In the same transaction, it joins an incident or [opens one](incident/signals.md#signals). The work service then sees an open incident, and starts its workflow.

**In these cases, two starters could meet:**

- **An alarm that belongs to an incident doesn't get an agent of its own.** If an agent already works on it, that one finishes, and leaves its notes to the responder.
- **An open change belongs to its own workflow.** The incident workflow only watches it. It never prepares, reviews, or repeats one.
- **For an incident, only this workflow calls `AddCase`.** The call finds the problem or opens one, and the problem's own workflow starts from that record.
- **The repair can have a work item already.** There's only [one for each failure](incident/steps.md#one-work-item-for-the-repair), and the incident links to it.

## Not on these pages

- **CI, and how a release gets onto the computers of an environment.** For an incident, a deployment is a change like any other. [RFC 0007](../../../../rfcs/0007-deployments/index.md) proposes that CI and deployments don't get an area of their own.
- **Objectives for service levels.** They [raise alarms](../../service-levels/budgets.md#incidents), and an incident sees only those.

## Open questions

1. **Does a responder pick only one step for each launch?** The proposal is yes. It costs the start of another launch for each step, about a minute. With the other choice, one launch goes on through all steps. That needs tools inside the workload for requests to the server.
