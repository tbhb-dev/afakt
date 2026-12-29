---
type: Architecture
title: Problem workflow
description: How afakt takes one problem from its first case to its end, with the states and moves of the workflow.
x-afakt-id: 01mb0e7j92fypvh96213yj4322
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Problem workflow

This workflow takes one [problem](../../problems.md) from `open` to its end. It has the causes found and judged, and writes a work item for each cause that has to go. After the fixes, it waits until there's evidence that they worked. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), when a problem opens for the first time or again |
| ID | `problem/PROBLEM`, with the ID of the problem's record |
| Ends | With the problem `solved`, `accepted`, or `dropped`. Each of these can [open again](../index.md#the-first-case), and the next wake then starts a new run |
| Starts | Agents for `investigate` and `verify`, and reviews of explanations and of proposals to accept the problem |

These pages have the rest:

- [Investigations](investigation.md)
- [Fixes, watch, and acceptance](fixes.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![A problem starts in fixing if its explanation still counts, in accepting if the severity of an accepted problem has risen to 3 or 4, and otherwise in waiting. With a reason and the turn, waiting leads to investigating, and a new version of the explanation to checking. If the agent needs a change first, investigating leads back to waiting. Checking goes back to investigating if the reviewer asks for changes or a case doesn't fit, and to waiting if the cause is still unknown. After an approval with causes, fixing comes next, and with a proposal to accept the problem, accepting. Once every fix is in use, watching follows. After the watch or a passed test, the problem is solved. But fixing comes again if a place lacks a fix, and waiting after a new case or a failed test. An explanation that's out of date leads from fixing to waiting. A proposal can also lead from waiting to accepting. From there, a yes ends the problem as accepted. After a no, it goes to fixing if the cause is known, and otherwise to waiting. From waiting and checking, a problem can end as dropped.](./states.d2)

| State | What happens |
| --- | --- |
| `waiting` | The problem has no reason for an investigation yet, or it waits for [the turn](investigation.md#the-turn) |
| `investigating` | An agent looks for the causes, and writes a version of the [explanation](../../causes.md#explanations) |
| `checking` | A [review](../../../work-management/workflows/review/index.md) tries to refute that version |
| `fixing` | The work items that remove the causes are open, or their results aren't in use everywhere yet |
| `watching` | A program counts the chances for another case, or an agent runs the test |
| `accepting` | A reviewer or the operator judges a proposal to live with the problem |
| `asking` | The operator has a [question](../../../work-management/workflows/question/index.md) about how to go on |

The diagram leaves out:

- `asking`. Each state apart from `accepting` can lead there, and the table says when,
- the end after a person drops the problem, and the way to `checking` after a person has written a version of the explanation. Both can follow any state,
- moves that stay in the same state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | An approved explanation [still counts](investigation.md#new-cases), and has causes that have to go | `fixing` | Reads which places lack a fix |
| Start | The problem was `accepted`, and has opened again only because its [severity has risen to 3 or 4](fixes.md#acceptance) | `accepting` | Asks the operator whether to go on living with it, with the same reason, limit, and date |
| Start | Otherwise | `waiting` | Looks for a reason |
| `waiting` | There's [a reason](investigation.md#the-start-of-an-investigation), and the problem gets the turn | `investigating` | Creates an agent for `investigate` |
| `waiting` | Somebody has proposed to accept the problem | `accepting` | Has the [proposal](fixes.md#acceptance) judged. A review needs the turn, and a question to the operator doesn't |
| `waiting` | An approved explanation of another problem says that this newer one has the same cause | `dropped` | [Moves the cases](investigation.md#duplicates) to the older one |
| `waiting` | There's no reason, the newest case is 90 days old, and the severity is 1 or 2. For a suspicion, the time starts when the problem opened | `dropped` | Says that it waited too long |
| `waiting` | The same, but the severity is 3 or 4 | `asking` | Asks the operator for a decision. The choices are an end as `dropped` or `accepted`, and another investigation |
| `investigating` | The agent has left a valid version | `checking` | Stores it, and opens a review |
| `investigating` | The launch failed, or left nothing that's valid | `investigating` | Has the draft completed once, and otherwise starts the next launch |
| `investigating` | The agent has requested a [change in a test environment](investigation.md#trials) | `waiting` | Gives the turn back. The end of the change is the next reason |
| `investigating` | The agent can't go on without an answer | `asking` | Waits for the answer to the agent's question |
| `checking` | `changes-requested` | `investigating` | Gives the findings to the agent that wrote the version. If a person wrote it, the workflow gives the turn back and waits for them instead |
| `checking` | Somebody shows that a case [doesn't fit](investigation.md#new-cases) | `investigating` | Withdraws the review, and waits until its agent has ended. Then it starts the next launch |
| `checking` | `approved`, with causes that have to go and no proposal to accept the problem | `fixing` | Runs [`OpenFixes`](fixes.md#from-the-explanation-to-the-fixes) |
| `checking` | `approved`, with a proposal to accept the problem | `accepting` | Has the proposal judged. If the operator decides, it gives the turn back first |
| `checking` | `approved`, but the cause is still unknown, and there's no proposal either | `waiting` | Runs `OpenFixes` for the data that was missing |
| `checking` | `approved`, and an older problem has the same cause | `dropped` | Moves the cases to the older one |
| `checking` | `approved`, a suspicion can't happen, and the problem has no case | `dropped` | Links the explanation as the reason |
| `waiting`, `investigating`, `checking` | An investigation is due, but [three have run](investigation.md#the-third-investigation) since the operator's last answer | `asking` | Gives the operator the choice between another investigation and acceptance |
| `fixing` | There's room for the next fix | `fixing` | Runs `OpenFixes` for it |
| `fixing` | Each cause that has to go has a work item that's `done`, and [each place](fixes.md#places) has the results | `watching` | Runs `StartWatch` |
| `fixing` | All these items are over, but one is `dropped` | `asking` | Gives the operator the choice between a new item, another investigation, and acceptance |
| `fixing` | The explanation is [out of date](investigation.md#new-cases) | `waiting` | Keeps the open fixes. The new case is the reason for the next investigation |
| `watching` | The [watch](fixes.md#the-watch-or-a-test) is over without a new case, or the test has passed | `solved` | Runs `EndProblem` |
| `watching` | A case comes from a place without a fix, a place has lost one, or an item has opened again | `fixing` | Reads the places again. A new watch starts after that |
| `watching` | The explanation is out of date, or the test failed | `waiting` | Takes that as the reason for the next investigation |
| `watching` | The watch can't end within 90 days | `watching` | Takes the turn, and starts the test instead |
| `watching` | Nobody can carry out the test | `asking` | Gives the operator the choice between acceptance and an investigation that finds another proof |
| `accepting` | The answer is yes | `accepted` | Runs `EndProblem` with the limit and the date |
| `accepting` | The answer is no, and an approved explanation has causes that have to go | `fixing` | Runs `OpenFixes` |
| `accepting` | The answer is no, and there's no such explanation, or it's out of date | `waiting` | Stores the reason |
| `accepting` | The proposal has a new version, or the severity rises to 3 or 4 | `accepting` | Withdraws the review or the question, and has the new version judged by whoever decides now |
| `asking` | The answer says to go on | `waiting` | Takes the answer as a reason. The count of investigations starts again |
| `asking` | The answer says to try the dropped fix again | `fixing` | Writes a new item for that cause |
| `asking` | The operator's answer accepts the problem or drops it, and [no fix is open](fixes.md#open-fixes) | `accepted` or `dropped` | Runs `EndProblem`. There's no review, because the operator has decided |
| Any | A person writes a version of the explanation | `checking` | Withdraws an open review, and waits for the end of an agent that's at work. Then it opens a review of the person's version |
| Any | A person [drops the problem](fixes.md#who-can-drop-a-problem), and no fix is open | `dropped` | Cancels its review and its agent, and waits until both have stopped |

**[The turn](investigation.md#the-turn) goes with the agents.** `TakeTurn` runs before each agent and each review, unless the problem has the turn already. `GiveTurnBack` runs in every move after which the problem waits for something else.

The rows for the start apply when a problem opens. After a [failure of the workflow](faults.md#pause-cancel-and-failure), the next run can begin in any state.

## Open questions

1. **Does the reviewer of an explanation need a second launch,** so that they see the data first? The proposal is no at first. With `Send`, the workflow could give them the explanation only after their own list of candidates.
2. **Does a suspicion with a severity of 4 always get an agent?** The proposal is yes, as in the model. Because of the turn, they still run one after the other.
