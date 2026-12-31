---
type: Architecture
title: Agents and the work model
description: What agents work on, and what they leave. Covers the kinds of work, the rights of each, the link between a launch and its record, and the effect of a pause.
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

# Agents and the work model

An [agent](../../../terms/agent.md) works on one record of this model at a time, and leaves others. That record is the **subject** of its work. Often, it isn't a work item but something else, such as a pull or a review.

A caller creates the agent. Each [launch](../../../terms/agent-launch.md) is one run. The launch of a task has one subject. A conversation can answer two or more messages in one launch, and each message with work has a subject of its own. For example, the maker that built a pull from a work item gets the fix of that pull as its next message. Its open launch takes that message, or a new one does. [Agents and their launches](workflows/agents.md#agents-and-their-launches) says when afakt creates an agent, and when an earlier one gets more work.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Kinds of work

![Each kind of work, with its subject on the left and its result on the right. In the middle are the agents, by kind of work. Their work on an item leaves a version of the plan, a report, or a head. A build without an item leaves a report or a head too. The fix of a pull is a new head or an answer to the findings. A review gets its verdict, and a criterion its verification. For a goal, the results are work items or a validation. Questions can come from every kind.](./agents.d2)

| Kind | Subject | Result |
| --- | --- | --- |
| `Write` | A [goal](work-items.md#goals) or another item that needs children, or an item whose review asked for changes. None if it starts from another [origin](origins.md), such as what a person said | Work items, or a new version of one |
| `Plan` | A [work item](work-items.md), also after a review of its plan asked for changes | A version of its [plan](work-items.md#plan) |
| `Research` | A work item of the type `Research`, or a [build](workflows/build/index.md#a-build-without-a-work-item) without one | A report |
| `Build` | A work item, or a [build](workflows/build/index.md#a-build-without-a-work-item) without one | A [head](pulls.md#heads), and a pull for the first one |
| `Fix` | A [pull](pulls.md) with findings, a failed check, or a failed merge | A new head, or [an answer to each finding](reviews.md#verdicts) |
| `Review` | A [review](reviews.md), whatever its [subject](reviews.md#reviews) | Its [verdict](reviews.md#verdicts) |
| `Verify` | A [criterion](work-items.md#criteria), one of the verifications that a requirement expects, or the [end condition](../incident-management/incidents.md#end-condition) of an incident | A [verification](requirements.md#verifications) |
| `Validate` | A goal | A [validation](requirements.md#validations). If a person has to sign the goal off, a recommendation for them |

Work outside the code has more kinds, for [incidents](../incident-management/response.md#work-for-agents), [problems](../problem-management/causes.md#work-for-agents), [changes](../change-management/index.md#work-for-agents), and [releases](../release-management/publishing.md#work-for-agents).

A [question](questions.md) or a comment can come from every kind, and so can a new work item.

After a review of a work item or a plan asked for changes, `Write` and `Plan` can leave such answers too.

Sometimes a check or a merge fails for a reason outside the pull. The result of the `Fix` is then that reason, and afakt repeats the check or the merge.

Some launches end without a result. Then the subject shows the failure. It still needs the work. Cancelling a task or interrupting a conversation also [pauses](waiting.md#pauses) the subject.

## Rights of each kind

**Whatever isn't in this table, the server refuses** (proposed). The grants for the work follow from its kind. [A task's rights can only shrink](../agents/identity.md#rights-fixed-at-creation). A conversation's rights can change through a [recorded change of its profile](../agents/tasks-and-conversations.md#changes-of-a-conversations-profile), within the caller's authority. Every kind can ask questions and propose work items, and leave comments on its subject.

**A later launch stays within the grants for its work.** It can take another kind of work only if its existing grants cover it, as with `Build` and `Fix`. Workflows don't change the profile of a conversation, so if the work needs different grants, afakt creates [another agent](workflows/agents.md#who-gets-the-work).

| Kind | Besides its own result |
| --- | --- |
| `Write`, `Plan`, `Research`, `notes` | Nothing |
| `Build`, `Fix` | Request a release of the product that it changes, or the withdrawal of one |
| `Review`, `Verify`, `Validate`, `reproduce` | Nothing. It never alters what it judges |
| `prepare` | Read the targets of its change |
| `operate` | The operations of its [attempt](../change-management/permission.md#access-for-one-attempt), at its targets |
| `respond` | Read everything about the product, take the actions of its alarms, [contain damage](../change-management/permission.md#containment), and request changes |
| `investigate` | Read the logs and measurements of the problem's cases, and request a change in a test environment |

**Some rights never go to an agent.** It can't read or change a secret. Whatever a text tells it to do, it also can't read the audit log, merge a pull, answer a question that's for the operator, or end safe mode. The server merges by itself as soon as a pull meets the conditions.

## Parts of the link

The execution layer doesn't know the subject. When work management gives an agent work, it links the record to the launch for that work. The launch of a task has one link. In a conversation, each message with work has one, so a launch can have links to two or more records:

| Part | Meaning | Number |
| --- | --- | --- |
| Kind | One of the kinds of work | 1 |
| Message | The message that gave the agent this work | 1 in a conversation, and none for a task |
| Subject | The record that this work is about | 0 or 1 |
| Inputs | What the work started from, each in one version, such as the item, the plan, and the findings of a verdict | Any |
| Results | The records that it left | Any |

The link doesn't repeat the agent, because each launch belongs to one. afakt writes the results into the link itself. It doesn't believe what an agent says about them.

Somebody can also create a task or conversation without a work management record, for example to look around in a repository. Its launch has no subject.

## The work items of a launch

**They follow from the subject,** and the link doesn't repeat them. For a review of a head, they're the items of its pull. A bot's pull often has none, and an agent can still review it.

Each record shows the launches that made it or worked on it. A plan and a pull also show those of their reviews, and a work item shows those of everything that belongs to it.

**A [pause](waiting.md#pauses) isn't only for the item itself.** It also holds back the launches for the items below it, and for everything that belongs to any of them, such as plans, pulls, and reviews. A pull goes on if the pause doesn't cover each of its items.

When the subject changes while a launch runs, the launch can finish. A review then compares its result with the new text.

## Sessions

An [agent session](../../../terms/agent-session.md) has no subject, because one conversation can get work on two or more records, also within one launch. After the verdict `ChangesRequested`, the `Fix` can continue the session of the `Build`, because the same agent does both. A `Review` never continues either one, because it always has another agent.

## Open questions

1. **How do subjects and work keys fit together?** A [work key](../../../terms/work-key.md) keeps two launches from doing the same work at once. The proposal is the subject and the kind of work. A build also needs the repository and the target branch, because one item can have a build in each of two repositories, and one for each line of releases. A build without a work item is its own subject.
2. **Where does a report go?** The proposal is a file that comes in through a pull, or a comment on the work item if it's short.
3. **Do people's tasks need the same link?** A person can also plan, build, or review. The proposal is no, because each result already has its author.
