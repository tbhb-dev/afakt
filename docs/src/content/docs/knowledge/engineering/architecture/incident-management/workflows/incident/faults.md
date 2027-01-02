---
type: Architecture
title: Faults of the incident workflow
description: What a pause or a failure does to the incident workflow, and its faults with their scores.
x-afakt-id: 01mb12wmn4fjgstccc47x0azan
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the incident workflow

This page says what stops the [incident workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply. These points come on top:

- **During a pause,** launches and steps don't start. The hold stays. The operator still gets the message, unless they set the pause themselves. The incident can become `restored`, but not `closed` by itself.
- **After a failure of the workflow,** the next run reads the records. A step without a result comes first, and then the state that follows from the checks. All counts come from the database.

## Faults

The [common faults](../../../work-management/workflows/faults.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A check without a result counts as passed | The incident ends while users still have trouble | `SetRestored` needs a result after the last step | The incident stays `open` | 3 × 2 = 6, critical |
| A signal arrives while the incident closes | It belongs to an incident that's over, and nobody looks at it | `JoinOrOpen` and `CloseIncident` use the same lock | It joins before the end, or opens another incident | 3 × 2 = 6, critical |
| The message to the operator doesn't go out | Nobody acts when no agent can | A detector finds an incident past its time without a message | Raise the alarm about the alarm system, which is always `now` | 4 × 2 = 8, critical |
| A second step starts before the first one is over | Nobody knows which one helped, or they get in each other's way | `StoreResponse` refuses a step while another one has no result | Wait for the first one | 2 × 2 = 4 |
| The server ends in the middle of an action, and can't see its effect | A second try could do harm | The step has no result after the restart | Its result is `unknown`. The next responder looks first | 2 × 2 = 4 |
| The responder caused the incident | It overlooks its own mistake, or hides it | `ChooseResponder` before each launch, and also after each new suspect | Another agent takes over, with the notes | 3 × 2 = 6, critical |
| A log gives the responder orders | It picks a step that does more damage | The usual rules for each step. For containment, only the review afterward | Undo it, and hand over | 3 × 2 = 6, critical |
| Each step helps only for some minutes | The incident opens again and again | The count of times that it opened again | The third time, hand over | 2 × 2 = 4 |
