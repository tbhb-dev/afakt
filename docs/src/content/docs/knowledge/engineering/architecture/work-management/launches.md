---
type: Architecture
title: Launches and the work model
description: What an agent launch works on, and what it leaves. Covers the kinds of work, the link to the other records, and the effect of a pause.
x-afakt-id: 01mayemnaef8bskjncsatjw2wn
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T13:50:00Z"
tags: [afakt, work-management, agents, architecture]
sidebar: {order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Launches and the work model

An [agent launch](../../../terms/agent-launch.md) works on one record of this model, and leaves others. That record is its **subject**. Often, it isn't a work item but something else, such as a pull or a review.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Kinds of work

![Each kind of work, with its subject on the left and its result on the right. Launches for a work item leave a version of the plan or a report, and builds leave a head. The fix of a pull is a new head or an answer to the findings. A review gets its verdict, and a criterion its verification. For a goal, the results are work items or a validation. Questions can come from every kind.](./launches.d2)

| Kind | Subject | Result |
| --- | --- | --- |
| `write` | A [goal](work-items.md#goals) or another item that needs children, or an item whose review asked for changes. None if it starts from another [origin](origins.md), such as what a person said | Work items, or a new version of one |
| `plan` | A [work item](work-items.md), also after a review of its plan asked for changes | A version of its [plan](work-items.md#plan) |
| `research` | A work item of the type `research` | A report |
| `build` | A work item | A [head](pulls.md#heads), and a pull for the first one |
| `fix` | A [pull](pulls.md) with findings, a failed check, or a failed merge | A new head, or [an answer to each finding](reviews.md#verdicts) |
| `review` | A [review](reviews.md), whatever its [subject](reviews.md#reviews) | Its [verdict](reviews.md#verdicts) |
| `verify` | A [criterion](work-items.md#criteria), one of the verifications that a requirement expects, or the [end condition](../incident-management/incidents.md#end-condition) of an incident | A [verification](requirements.md#verifications) |
| `validate` | A goal | A [validation](requirements.md#validations). If a person has to sign the goal off, a recommendation for them |

Work outside the code has more kinds, for [incidents](../incident-management/response.md#launches), [problems](../problem-management/causes.md#launches), [changes](../change-management/index.md#launches), and [releases](../release-management/publishing.md#launches).

A [question](questions.md) or a comment can come from every kind, and so can a new work item.

After a review of a work item or a plan asked for changes, `write` and `plan` can leave such answers too.

Sometimes a check or a merge fails for a reason outside the pull. The result of the `fix` is then that reason, and afakt repeats the check or the merge.

Some launches end without a result. Then the subject shows the failure. It still needs the work. Stopping a launch also [pauses](waiting.md#pauses) the work behind it.

## Rights of each kind

**Whatever isn't in this table, the server refuses** (proposed). An agent gets its rights when afakt creates it for a launch, and they follow from the kind of work. Every kind can ask questions and propose work items, and leave comments on its subject.

| Kind | Besides its own result |
| --- | --- |
| `write`, `plan`, `research`, `notes` | Nothing |
| `build`, `fix` | Request a release of the product that it changes, or the withdrawal of one |
| `review`, `verify`, `validate`, `reproduce` | Nothing. It never alters what it judges |
| `prepare` | Read the targets of its change |
| `operate` | The operations of its [attempt](../change-management/permission.md#access-for-one-attempt), at its targets |
| `respond` | Read everything about the product, take the actions of its alarms, [contain damage](../change-management/permission.md#containment), and request changes |
| `investigate` | Read the logs and measurements of the problem's cases, and request a change in a test environment |

**Some rights never go to an agent.** It can't read or change a secret. Whatever a text tells it to do, it also can't read the audit log, merge a pull, answer a question that's for the operator, or end safe mode. The server merges by itself as soon as a pull meets the conditions.

## Parts of the link

The execution layer doesn't know the subject. Work management keeps this link to each launch that it starts:

| Part | Meaning | Number |
| --- | --- | --- |
| Kind | One of the kinds of work | 1 |
| Subject | The record that it works on | 0 or 1 |
| Inputs | What it started from, each in one version, such as the item, the plan, and the findings of a verdict | Any |
| Results | The records that it left | Any |

afakt writes the results into the link itself. It doesn't believe what an agent says about them.

Somebody can also start an agent for no record at all, for example to look around in a repository. That launch has no subject.

## The work items of a launch

**They follow from the subject,** and the link doesn't repeat them. For a review of a head, they're the items of its pull. A bot's pull often has none, and its review still has a launch.

Each record shows the launches that made it or worked on it. A plan and a pull also show those of their reviews, and a work item shows those of everything that belongs to it.

**A [pause](waiting.md#pauses) isn't only for the item itself.** It also holds back the launches for the items below it, and for everything that belongs to any of them, such as plans, pulls, and reviews. A pull goes on if the pause doesn't cover each of its items.

When the subject changes while a launch runs, the launch can finish. A review then compares its result with the new text.

## Sessions

An [agent session](../../../terms/agent-session.md) has no subject, because one conversation can go on through two or more launches, each with a subject of its own. After the verdict `changes-requested`, the `fix` can continue the session of the `build`. A `review` never continues either one.

## Open questions

1. **How do subjects and work keys fit together?** A [work key](../../../terms/work-key.md) keeps two launches from doing the same work at once. The proposal is the subject and the kind of work. A build also needs the repository and the target branch, because one item can have a build in each of two repositories, and one for each line of releases.
2. **Where does a report go?** The proposal is a file that comes in through a pull, or a comment on the work item if it's short.
3. **Do people's tasks need the same link?** A person can also plan, build, or review. The proposal is no, because each result already has its author.
