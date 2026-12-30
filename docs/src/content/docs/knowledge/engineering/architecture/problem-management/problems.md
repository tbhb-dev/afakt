---
type: Architecture
title: Problems
description: The parts of a problem, when afakt opens one, and what shows that it's solved. Covers cases, states, workarounds, the watch after a fix, and acceptance.
x-afakt-id: 01mayqnsxzfyptjt6fb4ghf7nq
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T17:10:00Z"
tags: [afakt, problem-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Problems

A **problem** is what's behind failures that have happened or could happen. It belongs to one [project](../project-management/index.md).

This page is a proposal, except for the [settled points](index.md#settled-points).

## Parts of a problem

| Part | Meaning | Number |
| --- | --- | --- |
| Title | What keeps failing, without a guess about the cause | 1 |
| [Cases](#cases) | The failures that belong to it | Any, and none for a suspicion |
| Affects | The products, systems, and environments of its cases | Any |
| Severity | The worst harm that it can do, from 1 to 4 as on the [fault pages](../../../processes/fault-management/fault-pages.md#scores) | 1 |
| [Explanation](causes.md#explanations) | Why it happens | 0 or 1 |
| [Workarounds](#workaround) | What helps in the meantime | Any |
| Faults | The [conditions](../fdir/index.md) that play a part in it | Any |
| [Work items](causes.md#from-the-explanation-to-the-work) | The work that removes a cause, or helps the next time | Any |
| [Acceptance](#acceptance) | The decision to live with it | 0 or 1 |

## Cases

A **case** is one failure that belongs to the problem. Most are [incidents](../incident-management/incidents.md). It can also be a failed [launch](../work-management/agents.md), [check](../work-management/reviews.md#checks), or [merge](../work-management/pulls.md#merges), because these cost time too.

**A program can see that two failures look the same,** for example because the same test failed. Only an investigation can show that the cause is the same. If it isn't, the case moves.

**If its incident is `dismissed`, a case stops counting.** That happens after a false alarm, and after a merge with another incident. For a duplicate, the earlier incident is the case, and counts once.

**A hidden failure is a case too.** When a test fails and then passes on the same commit, the check is green, but the cause still exists. A longer time limit or a workaround can also hide a failure.

**Finding a mistake is the job of a check.** Its failure counts only if it also passed on the same commit, or if it ran on the target branch.

## When afakt opens a problem

A program first looks for a problem with the same failure, in any state. If there's one, it gets another case. If that one is a duplicate, the older problem gets it. Otherwise, these signs open a new one:

| Sign | When |
| --- | --- |
| An incident without a known cause | When it's [`restored`](../incident-management/incidents.md#states) |
| Any other incident | When its time to watch is over, unless somebody other than the responder has approved a `Defect` for the cause |
| The same failure again, although its cause has a `Defect` | For an incident, when it's `restored`. For any other failure, at once. It doesn't matter whether the `Defect` is still open |
| A failed launch, check, or merge | The second time within 90 days that it looks the same for another subject |
| A failure that a finished work item should have ended | The same: an incident when it's `restored`, and any other failure at once |
| The budget of an [objective](../service-levels/budgets.md#when-afakt-acts) runs out, or would within a week or two | At once |
| Somebody suspects a cause, before anything has failed | At once, with what could happen |

**A condition isn't a cause.** “The disk was full” only says what happened, and the next question is what filled it. Agents often stop there after a repair, so somebody else has to agree.

**The second time and the 90 days are a guess.** One failure can be chance.

## When somebody looks into it

An investigation takes [an agent](causes.md#work-for-agents) away from other work, so most problems wait for a reason. It starts with the first of these:

- the second case,
- a case despite the fix, or after an investigation that didn't find the cause,
- a severity of 4, such as lost work, even if it's only a suspicion,
- something that can't go on without the cause, such as a stopped release,
- another open problem in the same environment or the same system,
- a person who asks for it.

When there's another open problem, one investigation covers both. If the cause is the same, the newer one ends as a duplicate, with a link to the older one, which gets its cases.

## States

| State | Meaning |
| --- | --- |
| `open` | It can happen again, as far as anybody knows |
| `solved` | Evidence shows that the cause no longer exists |
| `accepted` | It can happen again, and somebody has decided to live with it |
| `dropped` | It's a duplicate or a wrong suspicion, or it waited for 90 days without another case |

afakt works out the rest from other records:

| An open problem is | When | It waits for |
| --- | --- | --- |
| Waiting | It has no reason for [an investigation](#when-somebody-looks-into-it) yet | Another case |
| Without a known cause | It has no approved explanation, or that one says that the cause is unknown | The investigation, its reviewer, or another case |
| With a known cause | A work item that removes a cause isn't `Done`, or its result isn't in use yet | Whoever works on it |
| Under watch | The results are in use | [Enough time or tries](#the-watch) without a new case |

## Workaround

A **workaround** ends a failure without removing its cause. It says:

- how to recognize the failure,
- the steps, and how to undo them,
- what it costs or hides,
- each use, and whether it helped.

**It's a part of the problem, and doesn't need a pull.** Whoever handles an incident can write one, and the incident workflow [adds it to the problem](../incident-management/workflows/incident/end.md#after-the-product-works-again). The responder of the next incident gets the workarounds of the problem with the [same key](workflows/gaps.md#gaps-in-the-model), also if it's `accepted`.

**It doesn't give anybody more rights.** A step that alters something is a change, with the usual rules.

## Conditions for solved

A problem is `solved` under these conditions:

1. It has an approved explanation with at least one cause that has to go. For each of these causes in its current version, the work item is `Done`.
2. The result is in use where the cases were. A test only needs the merge. For a service, that means a [deployment](../change-management/environments.md#deployments) in each of these environments, and for a library or an app, a [release](../release-management/releases.md) that people can get.
3. The [watch](#the-watch) is over without a new case, or the test in its place has passed.

## The watch

During the watch, a program counts the chances for the failure to happen again. It lasts for **three times the number of chances that led to one case.**

| Before the fix | The watch |
| --- | --- |
| A test failed in 1 of 50 runs | 150 runs. They can all be tonight |
| One failure a week | Three weeks |
| One case so far, or nobody can count the chances | None. A test decides |

Without an effect of the fix, a new case would come in that time with a probability of 95%, if the earlier rate was right. Statisticians call this the [rule of three](https://doi.org/10.1136/bmj.311.7005.619).

- **A chance counts only if somebody would notice.** If the alarm was off, silence means nothing.
- **Watch the cause, if something can measure it.** The number of images after each deployment says more than a disk that isn't full yet.
- **Without a rate, a test decides.** It fails with the cause. Without it, it passes. That's also the rule if the watch would take more than 90 days (proposed). A library's problems end this way, because nobody can count how often other people's programs call it.
- **If there's neither, a problem can't become `solved`.** Somebody can still accept it.

The result is a [verification](../work-management/requirements.md#verifications). Its subject is the explanation, and its object is the product in use over that time.

**A new case opens a `solved` or `dropped` problem again.** An `accepted` one opens [at its limit or on its date](#acceptance).

- **If the case comes from a place that had the fix,** the explanation is out of date. The next investigation shows what the fix missed. If the new version has the same cause again, that cause gets a new work item. It also starts if the last one didn't find the cause.
- **If it comes from an environment without the fix,** the explanation stays, and the fix has to get there too.
- **A report about an old version of a library doesn't count,** because its users pick the version.

If another cause leads to the same failure, that one gets a problem of its own. The finished work items stay `Done`.

## Acceptance

Somebody can accept a problem whose fix would cost more than its harm, or whose cause nobody in the project can remove. An acceptance has:

- the reason,
- a limit, such as two cases a month,
- a date for another look, within half a year (proposed).

**With a severity of 3 or 4, the operator decides,** with an answer to a [question](../work-management/questions.md).

**For any other problem, an agent can propose it, and another one [reviews](../work-management/reviews.md) the proposal.** The operator can always open it again.

New cases still count. At its limit or on its date, the problem opens again.

## Open questions

1. **May agents accept a problem at all?** The proposal is yes, up to a severity of 2. Otherwise, the operator gets a question about every small thing.
2. **What's the limit for investigations at once?** The proposal is one for each project, by severity.
3. **What if the cause is in a product of another project?** Links [don't leave a project](../project-management/index.md#rules). The proposal is a problem in each of them.
