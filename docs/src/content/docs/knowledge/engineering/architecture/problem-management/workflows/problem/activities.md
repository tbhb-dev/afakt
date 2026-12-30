---
type: Architecture
title: Activities and waits of the problem workflow
description: What the problem workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmngfxgs3m4evven4azj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the problem workflow

This page lists what the [problem workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadProblem` | Reads the problem with its cases, explanations, verdicts, proposals, fixes, and pauses, and the other problems of the project that could go first, all in one transaction | It only reads |
| `TakeTurn` | Gives the project's turn to this problem, if it's free and the problem is next | The problem has the turn already |
| `GiveTurnBack` | Ends the turn, if no agent of the problem is at work, and wakes the next problem | The turn is free already |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../../work-management/workflows/work-item/activities.md#activities) | |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](../common-rules.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `investigate` or `Verify` to the problem, and the link to the launch | It finds the ID and the link |
| `StoreExplanation` | [Checks what a launch left](investigation.md#results-of-an-investigation), and stores it as a version. It stores a workaround and a proposal next to it | It finds the version of that launch |
| `AddCase` | [Moves a case that doesn't fit](investigation.md#results-of-an-investigation) to another problem | The case has left this one already |
| `OpenFixes` | Writes the work items for which there's room, in one transaction | It finds the item for that version and cause |
| `ReadPlaces` | Says for each place whether every fix is in use | It only reads |
| `StartWatch` | Stores what counts as a chance, the length, and the start | It finds the watch for the same version and the same fixes |
| `CountWatch` | Counts the chances and cases since the start | It gets the same number, or a newer one |
| `StoreVerification` | Stores the result of the test for one version | It finds the result of that launch |
| `MoveCases` | Ends the problem as a duplicate, and gives its cases, workarounds, and fixes to the older one | The problem is a duplicate already |
| `EndProblem` | Checks the conditions again, and sets the state with its reason, in one transaction | The problem has that state already |

## Signals and waits

`wake` is the only signal. A new case, a verdict, an answer, the end of a fix, a deployment, and a release each send one. The end of a [trial](investigation.md#trials) does too, and so does the end of an incident that has a fix among its suspects.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A reason | A wake after a new case or a request | 90 days, and then [the move for that](index.md#moves) |
| The turn | A wake when it's free | 1 day |
| The change for a trial | A wake after its end | None, because the change has limits of its own |
| An agent | The launch's result | The launch's own time limit |
| A verdict | The end of the review workflow | 1 hour, or 1 day for a person |
| A version from a person | A wake after it | 1 day |
| Room for a fix | A wake after the end of another item | 1 day |
| A fix | A wake after its end | None, because the item has limits of its own |
| A place without the fix | A wake after a deployment or a release | 7 days |
| An incident with a fix among its suspects | A wake when it's `closed` or `dismissed` | None, because the incident has limits of its own |
| The watch | The daily count | 90 days, and then the test |
| An answer | A wake after it | 1 day |

After a limit, afakt tells somebody, and the wait goes on. Only the first and the watch have a move of their own.

## Records

It writes the versions of the explanation from its launches, workarounds and proposals that come with them, and the fixes when it opens them. The watch, the turn, and the end of the problem come from here too. That's also true for the questions, the verifications of the explanation, and each review when it opens one. A verdict, an answer, and the state of an item come from others. Cases come only from `AddCase` and `MoveCases`. The incident workflow records new workarounds from a responder, and each use of one with what it did. This workflow only reads those.
