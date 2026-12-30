---
type: Architecture
title: Activities and waits of the work item workflow
description: What the work item workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmhke4vv6jvmcz25jzrm
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the work item workflow

This page lists what the [work item workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadItem` | Reads the item with its verdicts, plan, pulls, changes, children, questions, requests, agents with their launches, and pauses, all in one transaction | It only reads |
| `CheckParts` | Lists the missing parts, such as an intent, a criterion, or the method of one | It only reads |
| `MayStart` | Says whether [a launch can begin](../common-rules.md#before-each-launch) | It only reads |
| `OpenReview` | Writes the review of one version, before the workflow starts for it | It finds the review of that version |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](../agents.md#agents-and-their-launches) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `Write` or `Plan` to the item, as soon as `CreateAgent` returns. For each kind of work, it writes the [link to the launch](../../agents.md#parts-of-the-link) | It finds the ID and the link |
| `StoreDraft` | Checks what a launch wrote, and stores it as a version of the item, of the plan, or as children | It finds the records of that launch |
| `OpenChanges` | Writes each [change of the approved plan](plans.md#changes-of-a-plan) that can begin, with the item as its work item. Its cause is the plan and the entry there, so two changes of one plan have different causes | It finds the change with that ID in the plan. After a `dropped` one, it writes another only if the operator has chosen that |
| `StoreVerification` | Stores the result for one version of a criterion. It's about one commit, a release, what runs in an environment, the targets after the last change, the ending of an `Action` request, or the comment with a short report | It finds the result of that launch |
| `Ask` | Writes a question, or files or reopens the request for a person's action, with the work that waits for it | It finds the question or request of that step |
| `FinishItem` | Checks all conditions again and sets `Done`, in one transaction | The item is `Done` already |

## Signals and waits

`wake` is the only signal. The limits come from [What work waits for](../../waiting.md#kinds-of-wait).

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A verdict on the item or its plan | The end of the review workflow | 1 hour, or 1 day for a person |
| A new version from a person | A wake after their edit | 1 day |
| A yes from the operator | A wake after it | 7 days |
| A blocker, a pull, a change, or a child | A wake after its end | None, because it has limits of its own |
| For a [criterion about a release or an environment](verification.md#verification), a release with the item's pulls | A wake when it's out, or runs there | None, because it has limits of its own. If the product [releases only on request](../../../release-management/releases.md#start), 1 day while no release with them is open, and then afakt tells somebody |
| A build or an agent | The result of the launch | The launch's own time limit, which counts only [after a worker has claimed the workload](../../../agents/workflows/agent-dispatcher/activities.md#activities). Before that, [1 hour for a place](../../waiting.md#kinds-of-wait), and then afakt tells somebody |
| A check on the merged commit | A wake after its result | 1 hour |
| An answer, or the end of a request | A wake after it | 1 day |

## Records

| Writes | Never writes |
| --- | --- |
| Reviews of the item and the plan, when it opens them | A verdict |
| Versions of the item and the plan, and children, from the drafts of its launches | A head, a pull, or a merge |
| Verifications, from checks and the agents for `Verify` | An answer |
| The changes of an approved plan | The steps or the state of a change |
| Its agents, the links to their launches, and its questions and requests | A yes from the operator |
| The state `Done` | The state `Dropped`, which comes from a person or the integration |
