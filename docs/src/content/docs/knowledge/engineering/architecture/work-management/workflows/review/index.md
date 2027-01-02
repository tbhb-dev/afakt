---
type: Architecture
title: Review workflow
description: How one version of something gets its verdict, with the states and moves of the workflow.
x-afakt-id: 01mazympc0e6qss3s99d7ks376
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Review workflow

One run gets one version of something judged, by a reviewer who didn't make it. It ends with a [verdict](../../reviews.md#verdicts), or as `Outdated` if the version isn't current any more. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The workflow of the subject, as a child: [work item](../work-item/index.md), [goal](../goal/index.md), [pull](../pull/index.md), [change](../../../change-management/workflows/change/index.md), [problem](../../../problem-management/workflows/problem/index.md), or [release](../../../release-management/workflows/release/index.md). For a containment, it's the one of the [incident](../../../incident-management/workflows/incident/index.md). The [overview](../index.md#who-starts-what) says which one |
| ID | `review/REVIEW`, with the ID of the review's record. The record has the subject and its version |
| Ends | With the review `Finished` or `Withdrawn` |
| Starts | One agent for `Review` at a time. It gets a second launch only to complete its verdict |

It doesn't know what comes next. From the verdict, the starter works out whether there's a fix, a new version, or a question.

A review that somebody writes on the forge doesn't need this workflow, because its verdict is there from the beginning. The integration stores both records.

These pages have the rest:

- [Reviewers](reviewers.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![A review starts in Choosing. Once an agent has the work or a person has taken it, Judging begins. After a day without a verdict from that person, Choosing comes again. When the reviewer is finished, Checking looks at the verdict, and goes back to Choosing if it isn't usable. After three failed launches, or if nobody may judge the version, Choosing leads to Asking. An answer leads back. With a verdict for the current version, the review is Finished. A change to the subject makes it Outdated in each of the four states before that.](./states.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The version is current | `Choosing` | Works out who [may judge it](reviewers.md#who-may-review) |
| `Choosing` | There's a free provider that may judge it, and `MayStart` says yes | `Judging` | Creates an agent with the [fixed inputs](reviewers.md#inputs-for-the-reviewer) |
| `Choosing` | This review's agent hasn't left a valid verdict yet, and `MayStart` says yes | `Judging` | Gives the same agent the review again with `Send`, and says what's missing |
| `Choosing` | A person takes the review, or [only a person may judge it](reviewers.md#who-may-review) | `Judging` | Waits for them |
| `Choosing` | The third launch in a row has failed, or nobody may judge it | `Asking` | Asks the operator, with a recommendation |
| `Asking` | An answer is there, or a person takes the review | `Choosing` | Goes on with that. The count of failed launches starts again |
| `Judging` | The agent's turn has ended, or the person has judged | `Checking` | Reads the verdict |
| `Judging` | A person hasn't judged within a day, and an agent may | `Choosing` | Gives the review to an agent |
| `Judging` | A day has passed, but no agent may judge it | `Judging` | Marks the review as late, and goes on waiting |
| `Checking` | The verdict is valid, and the version is still current | `Finished` | Stores the verdict and closes the review, in one transaction |
| `Checking` | There's no verdict, or an invalid one | `Choosing` | Counts a failed launch |
| `Choosing`, `Asking`, `Judging`, `Checking` | The subject has a new version | `Outdated` | Marks the review as `Withdrawn` at once. If an agent is at work, the workflow stays for its verdict. It stores that one, but doesn't count it |

**An outdated review doesn't stop its agent.** The starter opens the next review at once, with another agent, and doesn't wait. The agent can finish, and its verdict stays in the history without counting. If the pull is `Closed` or the item is over, the starter cancels the review instead, and the agent stops.

## Open questions

1. **Should a risky change get two reviewers?** The proposal is one for everything at first. The first row of the faults shows the price of that. afakt should count how often it happens.
2. **Can an approval come with exact edits?** It would save a round for a plan with one wrong word. The proposal is no, because the reviewer would then approve their own text.
