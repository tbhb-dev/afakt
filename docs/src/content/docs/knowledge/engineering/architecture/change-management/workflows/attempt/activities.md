---
type: Architecture
title: Activities and waits of the attempt workflow
description: What the attempt workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmm8fx4rdqjdrv5p286a
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the attempt workflow

This page lists what the [attempt workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadAttempt` | Reads the attempt with its version, results, targets, and the failures of its pulls, and the mark of a stop | It only reads |
| `MayStart` | Says whether [a launch can begin](../common-rules.md#agents), without the condition about pauses | It only reads |
| `MayStep` | Gives the [permit](steps.md#before-each-step) for one try, and stores the start of the step | It gives a new permit for the same step |
| `OpenGrant` | Allows the operations of this version at its targets | It finds the grant of this attempt |
| `RunStep` | Tries the action of one step or one way back once. If the answer has a new secret, it stores that, and returns only the name | It first looks whether the action has happened. The outside system gets the [key of the action](steps.md#one-key-for-each-action), if it takes one |
| `CreateAgent`, `Wait`, `Send`, `RecordAgent` | The [calls for an agent](../common-rules.md#agents), and the link between the launch and the attempt | They find what the first try has made |
| `Ask` | The same as [for a work item](../../../work-management/workflows/work-item/activities.md#activities) | |
| `OpenPull`, `ClosePull` | Opens the pull of a step or a way back, or closes it if it hasn't merged. Before the call to the forge, `OpenPull` writes the [link between the pull and the attempt](../targets.md#pulls-with-configuration-files) | It finds the pull with the same key, or sees that somebody has closed it |
| `RunCheck` | Looks once whether the targets are as the step says. For a target without an integration, it compares the observation | It only reads |
| `LookAtStep` | Says whether a step has altered its target, from afakt's own records and from the target or an observation | It only reads |
| `StoreResult` | Stores the result of each step and each way back with its time and evidence, also of the last one. If another step follows, it frees the targets that nothing later alters. At a turn, it also stores the time and the cause. If the step's [request](steps.md#steps-for-a-person) is still open, it closes it as `Withdrawn` | It finds the result of that step in that direction |
| `RetakeTarget` | Takes a freed target again, or keeps the place in the line | It has the target or the place already |
| `EndAttempt` | Checks that each step that has begun has a result, and that no launch of the attempt is open. Then it ends the grant and stores the state of the attempt. Unless that's `halfway`, it frees the targets in the same transaction | The attempt has ended already |

**An action has at most three tries** (a guess). Temporal doesn't repeat `RunStep` or `OpenPull` by itself, because a stop can arrive between two tries. The workflow repeats them, each time with a new permit from `MayStep`. Unless it's a clear refusal, a failure doesn't say whether the action has happened. The next try looks first. After the last one, the result is `unknown`. `ClosePull` has no such limit, because it has to work after a stop too.

## Signals and waits

`wake` comes after an answer, a request's ending, a merge, a stop, or a change that the integration has seen at a target.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A step by an outside system or a person | The system's answer, or the [end of the person's request](steps.md#steps-for-a-person) | The step's own time limit, and then the attempt goes back |
| A step by an agent | The launch's result | The step's own time limit, and then the workflow [ends the launch](steps.md#steps-for-an-agent). If its worker doesn't report, [the open launch comes first](steps.md#an-agent-on-an-unreachable-worker) |
| The merge of a pull | A wake after it, or after the pull workflow has [returned a failure](../../../work-management/workflows/pull/index.md#pulls-of-an-attempt) | The step's own time limit, and then the attempt goes back |
| A check | A look with a clear answer, or a person's observation | The same |
| The end of a restriction | Another look, every minute | 1 hour, and then afakt tells somebody |
| A freed target, on the way back | A wake when it's free | 1 hour, and then afakt tells somebody |

There's no limit for the whole attempt, because each part has one. During a long check, it sometimes starts over with an empty history, but never while an agent works.

## Records

For each step and each way back, also for the last one, this workflow writes the result with its evidence. A person's observations during the attempt are part of that evidence. The time and the cause of the turn come from here too, and so do the state of the attempt and the list of targets that are free. Its launches, requests, questions, and pulls get a link, which has the step and the direction. It never changes the steps or the state of the change.

**It doesn't open an incident.** The [checks of the environment](../../environments.md#deployments) do that, if they still fail after the attempt has gone back. The incident then gets a link to the change.
