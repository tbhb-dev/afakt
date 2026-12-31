---
type: Architecture
title: Activities and waits of the review workflow
description: What the review workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmk1e2h8hxj5sj36c9pp
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/integration-service/verdicts-on-the-forge.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the review workflow

This page lists what the [review workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadReview` | Reads the review, its subject, and whether that version is still current | It only reads |
| `ChooseReviewer` | Lists the providers that didn't help, and picks one with room | It may pick another one, as long as there's no agent |
| `MayStart` | Says whether [the launch can begin](../common-rules.md#before-each-launch) | It only reads |
| `CreateAgent`, `Wait`, `Send` | The [calls for the reviewer](../agents.md#agents-and-their-launches) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the agent's ID to the review as soon as `CreateAgent` returns, and the link to the launch | It finds the ID and the link |
| `Ask` | The same as [for a work item](../work-item/activities.md#activities) | |
| `CheckVerdict` | Compares the draft with the rules in the next list | It only reads |
| `StoreVerdict` | Stores the verdict with its findings, if the version is still current. Otherwise, it stores the verdict and withdraws the review | It finds the verdict of that message |

A verdict is invalid in each of these cases:

- It names another review or another version.
- It asks for changes, but has no finding.
- It approves the version, but a finding that blocks is still open.
- It leaves out an earlier finding.
- Its author isn't somebody who may judge this.

An agent's verdict is a draft in the output of its message until `StoreVerdict` accepts it. The integration then [shows it on the forge](../../../../../../../../requirements/server/integration-service/verdicts-on-the-forge.yaml).

## Signals and waits

A `wake` comes when the subject has changed, when a person has taken the review or judged, or when there's an answer. The result of an agent comes straight from `Wait` or `Send`.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A reviewer with room | Another look, every minute | 1 hour, together with the agent's work. Then afakt says that it's late |
| The agent | The output of its message, also while the launch goes on. If the launch ends during that turn, its reason | The launch's own time limit, which counts only [after a worker has claimed the workload](../../../agents/workflows/agent-dispatcher/activities.md#activities). The hour in the row above includes the time before that |
| A person | A wake after their verdict | 1 day. Then an agent takes over, if one may judge this |
| An answer | A wake after it | 1 day |

## Records

It writes the verdict and its findings, the outcome of earlier findings, the reviewer, the state of the review, its questions, and the link to the launch. The review itself comes from the starter. This workflow never changes the subject.
