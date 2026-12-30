---
type: Architecture
title: Earlier workflows and work management
description: What became of each workflow of the earlier factory.
x-afakt-id: 01mb12wmscey7bp0zq1g184v13
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Earlier workflows, order: 14}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Earlier workflows and work management

This page says where the work of the earlier factory's workflows goes, now that there are [new ones](index.md).

## Earlier workflows

An earlier design of this factory had more workflows. They read GitHub before each move, and kept their status on GitHub issues. afakt has a model of its own now, and a copy of the old workflows wouldn't fit it.

| Earlier workflow | Now |
| --- | --- |
| `issue` | [Work item](work-item/index.md). The status on the issue goes, because the item's records already show it |
| `issue/build` | [Build](build/index.md). It no longer waits for the end of its pull |
| `pr` | [Pull](pull/index.md), and [Review](review/index.md) for the judging |
| Flow of a change and its merge gate, in the earlier design of forges | [Pull](pull/index.md). The gate is [afakt's check](pull/merges.md#conditions-for-the-merge) on the head |
| A merge queue of afakt's own | Comes later (proposed). Until then, the forge merges, with its own queue where it has one. Without a queue, nothing tests two pulls together before they merge |
| Comparison with the forge | The [comparison workflow](../../project-management/workflows/compare/index.md) of project management |
| Alarm response, in the earlier design of alarms | For an alarm that joins an incident, the [incident workflow](../../incident-management/workflows/incident/index.md). A workflow for an alarm without an incident comes later. So far, the alarm pages say [when its agent hands over](../../alarms/index.md#handover-conditions) and [how the operator hears](../../alarms/delivery.md) |
| Scheduled review of operations, in the earlier operations standards | Comes later (proposed). Until then, afakt doesn't review its operations on a schedule |
| Scheduled review of runbooks and repeated failures, in the same standards | [Problem management](../../problem-management/index.md) collects the repeats of a failure as cases of one problem when they arrive. Its regular search for patterns is a proposal for later. A known error is a problem with a workaround. Updating the procedures comes later (proposed) |
| `plan` | [Goal](goal/index.md). An item has one parent, so two plans can't follow the same work any more. Its order for picking work waits for a decision about [what comes first](../work-items.md#open-questions) |
| `design` | None, because a design is a pull. Its rules for reviewers are in [Review](review/reviewers.md#rules-for-every-review). The extra rounds after a third refusal go, and a question takes their place |
| `request` | [Question](question/index.md), if a person has to answer or to do something. An agent that needs work from another agent writes a work item or a [change](../../change-management/index.md) |
| `decision` | [Question](question/index.md) too. The search for an earlier answer comes from here |
| `change` | The [workflows of change management](../../change-management/workflows/index.md) |
| `release` | The [workflows of release management](../../release-management/workflows/index.md) |
| `incident` | The [workflows of incident management](../../incident-management/workflows/index.md) |
| `improvement` | The [workflows of problem management](../../problem-management/workflows/index.md). The [limits for improvements](../origins.md#limits-for-improvements) are part of the work model |
| `run` | The agent dispatcher starts the workload. Once the [scheduler](../../workloads/scheduling.md) places it, the worker claims and runs it |
| `account` | Also the agent dispatcher, which checks the model account before a launch |
| `host` | The list of workers in workload scheduling, which has their reports and conditions |
| `ci` | Waits for a design of builds and checks. Until then, the forge runs the [checks](../reviews.md#checks) |
| Build of a workspace | The design of [workspaces](../../workspaces/contents.md#workspace-images), which has the builds of their images |
| Execution of changes to resources | The [attempts](../../change-management/changes.md#attempts) of change management |
| Lessons for the factory's loops | Rules on these pages. The [work item](work-item/index.md) compares each build with the plan's estimate. The [pull](pull/index.md) picks up a corrected check from its target branch. A [review](review/index.md) waits for another provider, and never falls back to the maker's |
