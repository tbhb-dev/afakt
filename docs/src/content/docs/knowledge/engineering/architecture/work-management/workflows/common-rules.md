---
type: Architecture
title: Common rules of the work management workflows
description: How the workflows of work management wake, start launches, and count attempts, with pauses, stops, and time limits.
x-afakt-id: 01mb12wmrsecf9yax57zgq910n
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Common rules, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common rules of the work management workflows

This page has the rules that the [workflows of work management](index.md) share.

## How they work

- **The records decide.** Each move begins with an activity that reads the records in afakt's database. The workflow's memory never replaces that read, and neither does a message.
- **The only signal is `wake`.** It means that a record has changed, and doesn't say which one. After each change, the work service sends it to the workflow of that record, and to those of the records that [wait for it](../waiting.md). The look at everything open, every five minutes, sends it too.
- **A wake also starts a missing workflow.** Temporal does both in one call, so an open record can't stay without its workflow for long. A run that finds its record over and nothing left to do ends at once.
- **The ID of a workflow contains the ID of its record.** Temporal then refuses a second one. Items and goals share the form `work-item/ID`, so an item that turns into a goal never has two.
- **Builds and reviews are children** of the workflow that starts them, as Temporal understands it. Only a build that a person [asked for without a work item](build/index.md#a-build-without-a-work-item) has no parent. A cancellation then goes on to them, and if their starter fails, they still finish. A starter that had to begin again is no longer their parent, and cancels them by their ID. The other four have no parent, because they go on after whoever caused them has ended.
- **Every result is in a record.** The starter gets it straight from its child. If the starter had to begin again in the meantime, it reads the record.
- **A state on these pages is a step of the workflow.** The record keeps only [its own state](../work-items.md#progress). Screens show what the record waits for, which says the same thing in words.

They run on the Temporal worker in the server, and never on an `afakt-worker`. [Agents and their launches](agents.md#agents-and-their-launches) has the calls that give work to an agent.

**A long wait doesn't fill the history.** Now and then, a workflow starts over with an empty one, through `ContinueAsNew`. It does that only while it has no child and doesn't wait for an agent, because it would lose the connection.

### Before each launch

An activity called `MayStart` answers whether an agent can get work right now. Workflows also run it before they start a build or a review. It checks these conditions:

1. afakt isn't in [safe mode](../../fdir/responses.md#safe-mode), and no [restriction](../../fdir/responses.md#restrictions) holds launches back.
2. No [pause](../waiting.md#pauses) covers the record. This doesn't count for the review of a [pull of an attempt](pull/index.md#pulls-of-an-attempt), or for [`operate`](../../change-management/workflows/common-rules.md#agents).
3. The item, if there is one, has every yes that [its origin](../origins.md#rights-of-each-origin) calls for. Completing the item's text and the review of that text don't need the operator's yes, because it comes only after the approval. A [stranger's text](../../project-management/integrations.md#edits-from-outside) still needs somebody to accept it first.
4. If a loop for improvements started the work, its [share of launches](../origins.md#limits-for-improvements) has room.
5. No other launch of the same kind works on the same record, and the agent that would get the work isn't in the middle of a turn. A launch that waits for the next message doesn't count.
6. Fewer than three launches of this kind [have failed in a row](../waiting.md#kinds-of-wait) for this record. The count goes on when another agent takes over.

If the last one isn't true, the operator gets a question. For the others, the workflow waits, and looks again after a wake or a minute.

**Something can still change between this answer and the start.** Then a launch works on an old version. Its result has the versions that it started from, so nobody mistakes it for a current one.

### Numbers for attempts

A second build of the same item needs a [record](build/index.md#the-record-of-a-build) of its own, and so a key of its own. Its number is one more than the earlier attempts that are over, which means that they have a result or that their workflow no longer runs. Suppose that the starter had to begin again while an attempt runs. It gets the same number as before, and finds that attempt.

The build's record keeps the number and the end of the attempt. A person's request without a work item has no number, because nothing repeats it. A `Fix` of its pull has one. Launches count in the same way, and their [link to the record](../agents.md#parts-of-the-link) keeps both (proposed).

## Pauses, stops, and cancellation

| What happens | What every workflow does |
| --- | --- |
| Somebody pauses the record, or an item above it | It starts nothing new. What runs already can finish, and its result counts after the pause. A [pull of an attempt](pull/index.md#pulls-of-an-attempt) goes on |
| Somebody cancels a task or interrupts a conversation | A task ends as `Cancelled`, and any further work needs a new task. The current turn of a conversation ends as `Interrupted`, and the conversation can take another message. The server pauses the work in either case. The workflow waits for the pause to end before it gives out more work. The workflow excludes both outcomes from its count of failures |
| The operator stops everything | Each agent stops. A task ends as `Cancelled`, and the current turn of a conversation as `Interrupted`. The workflows stay and start nothing until the operator ends safe mode and says what stays paused |
| Its starter cancels it, because the item is `Dropped` or the pull is `Closed`. Or a person cancels the build that they asked for without a work item | It passes that on to its agent and waits until that has stopped. Then it writes what it knows, and ends |
| It fails | [Its agent goes on](../../agents/execution.md#a-failed-calling-workflow) and finishes its launch. The next wake starts the workflow again, and `MayStart` holds back the next launch until that one has ended |

**Nobody cancels a work item, goal, pull, or question workflow by hand.** The next wake would start it again. Whoever wants the work to stop pauses or drops the record.

## Time limits

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| An activity that uses only afakt's database | 10 seconds | 1 minute |
| A call to a forge | 30 seconds | 10 minutes |
| Work on a copy of a repository, such as a commit or a push | 5 minutes, with a heartbeat | 30 minutes |
| A launch | Its own time limit. If its worker stops reporting, the workflow waits until the worker is back or a person ends the launch | The next try is [another launch](agents.md#after-a-failed-launch), and the third failure in a row leads to a question |
| A wait | None | None. After [its limit](../waiting.md#kinds-of-wait), afakt tells somebody, and the workflow goes on waiting |

The numbers are first guesses. When an activity has used up its tries, the workflow does what [Faults in workflows](../../fdir/workflows.md#after-the-last-try) says for work that can wait. Taking a pull out of the merge queue is the exception, because that has to finish.
