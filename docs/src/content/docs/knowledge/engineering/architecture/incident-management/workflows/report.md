---
type: Architecture
title: Report workflow
description: How afakt finds out whether a stranger's report about a release is true, before it opens an incident. Covers the states and moves of the workflow, its activities, waits, faults, and records.
x-afakt-id: 01mb0eakqefys9abnvtnt5sbc9
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Report, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Report workflow

A stranger's [report](../response.md#reports-from-strangers) can be wrong, or a trap. This workflow has an agent try the same thing with the same release. Only if the agent sees the effect too does the report become a [signal](incident.md#signals). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), once somebody with access has [accepted the report](../../project-management/integrations.md#edits-from-outside). It has to be about a release that people can install |
| ID | `report/ITEM`, with the ID of the work item that the report became |
| Ends | With an answer: `seen` or `not-seen` |
| Starts | One agent for `reproduce` at a time |

**The work item doesn't wait for this.** Its [own workflow](../../work-management/workflows/work-item.md) gets it checked and built, as for any other.

**There's only [one work item for the repair](incident.md#one-work-item-for-the-repair).** If the report opens an incident, its item is that one. An incident that has an item already keeps it, and `JoinOrOpen` makes it a blocker of the report's item. No second build starts then.

**A report about a hosted service starts nothing here** (proposed). Nobody tries anything on a service in use. The checks of its environment show whether users have trouble. An agent that works on the item can also open an incident, if it notices some.

## States

![An accepted report starts in trying. If the effect happens, it's seen, and otherwise not-seen. After the third failed launch, asking follows. The operator can then say that it's real or leave it. A third choice is another try.](./report.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The report has no answer yet | `trying` | Creates an agent for `reproduce`, in an empty workload without secrets |
| `trying` | The form says that the effect happened | `seen` | Runs `JoinOrOpen` with the form and a link to the item, and never with the text of the report |
| `trying` | The form says that it didn't | `not-seen` | Stores the form with the item |
| `trying` | The launch didn't leave a valid form | `trying` | Counts a failed launch, and starts the next one |
| `trying` | The third launch in a row has failed | `asking` | Asks the operator, with a recommendation |
| `asking` | The operator wants another try | `trying` | Starts the count again |
| `asking` | The operator says that the effect is real | `seen` | Runs `JoinOrOpen`, with the operator as the source |
| `asking` | The operator wants to leave it | `not-seen` | Stores the answer |
| `trying`, `asking` | The item is over | `not-seen` | Cancels its agent, and waits until it has stopped |

The incident's level follows from the kind of effect in the form. Damage that nobody can undo makes it `now`.

**`not-seen` doesn't say that the report is wrong.** The agent may have had another system than the user. The item is still open, with the form next to it.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadReport` | Reads the item, the acceptance, the release, and earlier forms | It only reads |
| `MayStart`, `Ask` | The same as [for a work item](../../work-management/workflows/work-item.md#activities) | |
| `CreateAgent`, `Wait` | The [calls for an agent](index.md#agents) | They find the agent of that step |
| `RecordAgent` | Writes the link between the launch and the report | It finds the link |
| `StoreForm` | Checks that the form has only its fixed choices, and stores it | It finds the form of that launch |
| `JoinOrOpen` | Makes the form a [signal](incident.md#signals) of an incident, and links the item to the repair | It finds the signal of that form |

## Signals and waits

`wake` is the only signal in Temporal. It comes after a change to the item, or after an answer.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| The agent | The launch's result | 30 minutes |
| The operator | A wake after the answer | 1 day |

## Pause, cancel, and failure

The [common rules](index.md#pauses-stops-and-cancellation) apply. A pause of the item covers this workflow too. After a failure, the next run finds the form, if there's one.

## Records

It writes the form and the link to each launch. The signal and the question come from it too. The incident's own workflow does everything after that. The report workflow never drops the work item, and never changes its text.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The text gives the agent orders | It fills in a form for something that it hasn't seen | The incident's responder and its checks, and nothing before that | The workload has no secrets, and the form has only fixed choices. A withdrawal can be undone | 2 × 2 = 4 |
| The agent doesn't see an effect that's real | Users go on having trouble until somebody reads the item | More reports about the same release, each with a trial of its own | The first one that shows the effect opens the incident | 3 × 2 = 6, critical |
