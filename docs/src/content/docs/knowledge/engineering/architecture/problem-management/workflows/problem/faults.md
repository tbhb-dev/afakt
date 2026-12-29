---
type: Architecture
title: Faults of the problem workflow
description: What a pause, a cancellation, or a failure does to a problem, and the faults of the problem workflow with their scores.
x-afakt-id: 01mb12wmnmeqdrcxx35gmypmt7
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the problem workflow

This page says what stops the [problem workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply. These come on top:

- **During a pause,** the count of the watch goes on, because it only reads. The problem isn't `solved` before the pause is over.
- **After a cancellation of the agent,** the workflow waits until it has stopped, and then gives the turn back.
- **After a failure,** the next run reads the records and takes the state that follows from them. An agent that's still at work finishes. The workflow waits for the end of that launch and then has the version completed. The turn is in the database, so nobody else gets it in the meantime.

## Faults

The [common faults](../../../work-management/workflows/faults.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The explanation is wrong, and nobody refutes it | The fix changes something else, and the failure comes back | The watch, or the test | Look again, with a new agent | 2 × 3 = 6, critical |
| Silence counts as success, because the detector was off | The problem is `solved` while the cause is still there | `CountWatch` leaves out that time. If the detector has failed without a report, nothing does | The next case opens the problem again | 3 × 2 = 6, critical |
| The fix hides the failure | The cases stop, but the cause is still there | The proof measures the cause, and the reviewer of the item compares it with the intent | The finding goes back to the maker | 3 × 2 = 6, critical |
| A log gives the agent orders | A wrong explanation, or data that gets out | The review, and the network of the agent, which allows only its model and afakt's tools | The reviewer refuses it. Whoever notices the text reports it | 3 × 2 = 6, critical |
| A severe problem ends without the operator | Somebody else has taken their risk | `EndProblem` compares the severity and the author of the yes. After an acceptance, the work service compares each new severity | Refuse, and ask the operator | 4 × 1 = 4, critical |
| The turn stays with a problem that no longer needs it | No other problem of the project gets an agent | The turn is past its limit, and no agent is at work | The look every five minutes gives it back | 1 × 2 = 2 |
| Failures with different causes have the same name | One explanation can't fit both | The investigation, or the reviewer | The case that doesn't fit goes to another problem | 2 × 2 = 4 |
| A case arrives while the problem ends | The case belongs to a problem that seems over | `AddCase` and `EndProblem` can't both change the problem at once | The later one sees the result of the first. A case after the end opens the problem again | 2 × 2 = 4 |
