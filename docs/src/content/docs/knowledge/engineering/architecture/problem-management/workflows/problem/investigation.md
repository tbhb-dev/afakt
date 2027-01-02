---
type: Architecture
title: Investigations in the problem workflow
description: When an investigation of a problem starts and which problem gets the turn, with its results, new cases, and duplicates.
x-afakt-id: 01mb12wmn8e239j5a3vvm9kdtf
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Investigations, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/result-without-worker.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Investigations in the problem workflow

This page says how the [problem workflow](index.md) has the cause of a problem found.

## The start of an investigation

The [reasons](../../problems.md#when-somebody-looks-into-it) are in the model. These come from the workflow itself:

- a test after the fix has failed,
- the [change for a trial](#trials) is over,
- the operator has answered,
- an acceptance has reached its limit or its date.

**A reason counts once** (proposed). Each version of the explanation has the cases and the other reasons that it started from. Only something new leads to another investigation. Otherwise, a problem with two cases and an unknown cause would start one after the other.

**One investigation covers the open problems in the same place,** if their cause isn't known. The oldest of them gets the turn, and the others are its inputs. That uses up their reasons too.

**Its inputs are references** to the cases, the timelines, earlier explanations with their findings, and the workarounds. For the data of a case, the agent gets what's still there:

- what the incident workflow [saved before a step](../index.md#what-incidents-have-to-deliver),
- the [result of a launch](../../../../../../../../requirements/server/result-without-worker.yaml),
- the logs and measurements that the product, or the forge for a check or a merge, hasn't deleted yet.

The rest is gone, and the explanation says which data was missing. A way to keep more of the data is still [a gap](../gaps.md#gaps-in-the-model). As the page about [investigations](../../causes.md#an-investigation) proposes, the agent never gets what looks like a secret, and its network allows only its model and afakt's own tools.

### The turn

Each project has one turn, and a problem needs it for every agent. Whoever has it can go from `investigating` to `checking` and back without a new wait. A review in `accepting` and a test in `watching` need the turn too.

- **The problem gives it back** as soon as it doesn't need an agent any more, and also during a pause. If an agent is still at work, it waits for the end of that launch.
- **Next is a problem that a person asked about.** Then the severity counts, and after that the age. Problems that wait for something else aren't in this line.
- **The reviewer keeps to it as well.** The review workflow asks [`MayStart`](../../../work-management/workflows/common-rules.md#before-each-launch), which says no without the turn (proposed).

A project never has two of these agents at once. That's the point of the turn.

### Results of an investigation

`StoreExplanation` checks the draft before anybody judges it. It's valid under these conditions:

1. Each cause has [evidence](../../causes.md#evidence) of the kind `reproduced` or `observed`. Otherwise, the explanation has to say that the cause is unknown.
2. It rules out at least one other candidate.
3. If there's a cause, it has a proof, which also says what counts as a chance for the failure.
4. Each case is either covered, or named as one that doesn't fit.
5. At least one cause has to go, unless the agent leaves one of the other results.

The other results (proposed) are:

| Result | What follows after the approval |
| --- | --- |
| The cause is still unknown, and which data was missing | The product starts to record that data, and the problem waits for another case |
| Another problem has the same cause | [The newer one ends](#duplicates) |
| A suspicion can't happen | It's `dropped`, if it has no case |
| A proposal to accept the problem, next to the explanation | [Acceptance](fixes.md#acceptance) |

A workaround can come with each of them. It doesn't have to wait for the review, because it [doesn't give anybody more rights](../../problems.md#workaround).

**A case that doesn't fit** goes to another problem after the approval. `AddCase` moves it, and stores on the case which problem it has left. Because of that, the case [never comes back](../index.md#the-first-case).

### Trials

To switch a cause on and off, the agent uses its own workload. Sometimes that's not enough. It then requests a change in a test environment, and its launch ends.

The change has a workflow of its own, with the [usual permission](../../../change-management/permission.md#who-decides). After its end, the problem waits for the turn again, and a new launch goes on with the result. Meanwhile, the turn goes to another problem, because a change can take hours.

### The third investigation

In the model, the operator gets a question after the third investigation [without an approved explanation](../../causes.md#an-investigation). Here, every launch for `investigate` counts since their last answer (proposed). It doesn't matter whether a reviewer refused the version, the cause is still unknown, or the fix didn't help. Each one costs the same.

A launch doesn't count if somebody stopped it, if it only completed a draft, or if [a known fault explains its failure](../../../work-management/waiting.md#kinds-of-wait). The question lists what the three have found, with a recommendation. If the recommendation is to accept the problem, it already has a reason, a limit, and a date.

### New cases

A case can arrive in any state. While there's an approved explanation, a program looks where it comes from:

| The new case comes from | What it means |
| --- | --- |
| A place where every fix is in use | The explanation is out of date |
| A place without a fix | The explanation still counts, and the fix has to get there too |
| Any place, and somebody has shown that it doesn't fit | The explanation is out of date. The agent or person says which part of the data speaks against it |

**After an acceptance, the explanation is out of date too.** The problem has opened again, so somebody has to look before a fix starts.

**An approval counts for one version and the cases that it covers.** When an explanation is out of date, its approval no longer opens a fix. The next version needs a review of its own, even if the causes are the same.

**A case during a review** goes to the reviewer only if the review hasn't started. Otherwise, the workflow looks at it right after the verdict, in the same way.

### Duplicates

Only an approved explanation makes a problem a duplicate, because two failures that look alike can have different causes. The workflow of the newer problem then ends it. In one transaction, everything moves to the older one: cases, workarounds, and open fixes. The newer one keeps a link. For the older one, that's the same as a new case, so a `solved` one can open again. An `accepted` one doesn't open [because of a fix that moved](fixes.md#open-fixes).
