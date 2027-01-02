---
type: Architecture
title: Activities and waits of the incident workflow
description: What the incident workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmn0fv5vmx80770fs9s6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the incident workflow

This page lists what the [incident workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadIncident` | Reads the incident with its signals, checks, steps, reviews, agents, and pauses, and the changes, releases, work items, and saved logs behind it, in one transaction | It only reads |
| `ReadProblem` | Reads the workarounds and the open fixes of the problem with the same key | It only reads |
| `SaveEvidence` | Saves the logs that the next step would delete, and the measurements from that time | It finds what it has saved for that step |
| `AddCase` | Finds or opens a problem, and adds the incident as a case. It runs when the product works again and nobody knows the cause, and after the time to watch if no `Defect` has an approval. It's a call of problem management | It finds the case |
| `RecordWorkaround` | Writes to the problem that a step used one of its workarounds, and what it did. Adds a new workaround from the responder | It finds the entry of that step, or the workaround from that launch |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../../work-management/workflows/work-item/activities.md#activities) | |
| `ChooseResponder` | Compares the last responder with the agents behind the suspects, and with the rights that the next step needs. If an agent may have acted without permission, it picks another provider | It only reads |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](../common-rules.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the agent's ID to the incident, and the link to the launch | It finds the ID and the link |
| `StoreResponse` | Checks the result of a launch, and stores its notes, suspects, step, cause, summary, changes, and work items | It finds the records of that launch |
| `TakeAction`, `Contain` | Carry out a step. Before each try, they check again that it's still allowed, and that nobody has stopped the work | They look for the effect first |
| `HandOver` | Writes the time and the reason. Alarm delivery does the rest | The time is there already |
| `SetRestored`, `OpenAgain` | Change the state and the holds | The state is there already |
| `DismissIncident`, `CloseIncident` | Check the conditions, write what's left to clean up, and set the last state | The incident is over already |
| `MergeIncidents` | Moves everything to the earlier incident, and dismisses the later one | The later one is over already |

## Signals and waits

`wake` is the only signal of this workflow in Temporal. It comes after a new signal of the incident, a check with another result, the end of a step, a change or a pull that waits only for its logs, or something that the operator did.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A responder | The launch's result | 20 minutes for each launch |
| `SaveEvidence`, before a step that would destroy logs | Its end | 1 minute, and then the step starts |
| A change or a withdrawal | A wake after its end | None, because it has limits of its own |
| The checks after a step or a wait | A wake after each result | 5 minutes, or the end of the launch if an agent has to check |
| An outage outside, or a repair | A wake after it | None. The operator hears about it once the incident's time is over |
| The operator | A wake after an answer or a step | 1 day, and then the entry turns late |
| The time to watch | A timer | 1 day with results |
| What's missing in `closing` | A wake | 1 day, and then somebody hears about it |

## Records

| Writes | Never writes |
| --- | --- |
| The incident's state, notes, suspects, steps, saved logs, and summary | A signal, which comes from whoever noticed it |
| Changes, withdrawals, and work items, without any approval | The result of a change or a withdrawal, or the state `Dropped` of a work item |
| Holds, together with the state | A verdict |
| A case of a problem, only through `AddCase`, a new workaround, and each use of one | The cause of a problem |
| Its questions and its agents, the links to their launches, and each review when it opens one | An answer, or a yes from the operator |
