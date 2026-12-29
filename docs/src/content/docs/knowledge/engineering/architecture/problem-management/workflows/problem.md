---
type: Architecture
title: Problem workflow
description: How afakt takes one problem from its first case to evidence that the cause is gone, with the states and moves of the workflow, investigations and their limits, fixes, the watch, acceptance, activities, waits, faults, and records.
x-afakt-id: 01mb0e7j92fypvh96213yj4322
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Problem, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Problem workflow

This workflow takes one [problem](../problems.md) from `open` to its end. It has the causes found and judged, and writes a work item for each cause that has to go. After the fixes, it waits until there's evidence that they worked. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), when a problem opens for the first time or again |
| ID | `problem/PROBLEM`, with the ID of the problem's record |
| Ends | With the problem `solved`, `accepted`, or `dropped`. Each of these can [open again](index.md#the-first-case), and the next wake then starts a new run |
| Starts | Agents for `investigate` and `verify`, and reviews of explanations and of proposals to accept the problem |

## States

![A problem starts in fixing if its explanation still counts, in accepting if the severity of an accepted problem has risen to 3 or 4, and otherwise in waiting. With a reason and the turn, waiting leads to investigating, and a new version of the explanation to checking. If the agent needs a change first, investigating leads back to waiting. Checking goes back to investigating if the reviewer asks for changes or a case doesn't fit, and to waiting if the cause is still unknown. After an approval with causes, fixing comes next, and with a proposal to accept the problem, accepting. Once every fix is in use, watching follows. After the watch or a passed test, the problem is solved. But fixing comes again if a place lacks a fix, and waiting after a new case or a failed test. An explanation that's out of date leads from fixing to waiting. A proposal can also lead from waiting to accepting. From there, a yes ends the problem as accepted. After a no, it goes to fixing if the cause is known, and otherwise to waiting. From waiting and checking, a problem can end as dropped.](./problem.d2)

| State | What happens |
| --- | --- |
| `waiting` | The problem has no reason for an investigation yet, or it waits for [the turn](#the-turn) |
| `investigating` | An agent looks for the causes, and writes a version of the [explanation](../causes.md#explanations) |
| `checking` | A [review](../../work-management/workflows/review.md) tries to refute that version |
| `fixing` | The work items that remove the causes are open, or their results aren't in use everywhere yet |
| `watching` | A program counts the chances for another case, or an agent runs the test |
| `accepting` | A reviewer or the operator judges a proposal to live with the problem |
| `asking` | The operator has a [question](../../work-management/workflows/question.md) about how to go on |

The diagram leaves out:

- `asking`. Each state apart from `accepting` can lead there, and the table says when,
- the end after a person drops the problem, and the way to `checking` after a person has written a version of the explanation. Both can follow any state,
- moves that stay in the same state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | An approved explanation [still counts](#new-cases), and has causes that have to go | `fixing` | Reads which places lack a fix |
| Start | The problem was `accepted`, and has opened again only because its [severity has risen to 3 or 4](#acceptance) | `accepting` | Asks the operator whether to go on living with it, with the same reason, limit, and date |
| Start | Otherwise | `waiting` | Looks for a reason |
| `waiting` | There's [a reason](#the-start-of-an-investigation), and the problem gets the turn | `investigating` | Creates an agent for `investigate` |
| `waiting` | Somebody has proposed to accept the problem | `accepting` | Has the [proposal](#acceptance) judged. A review needs the turn, and a question to the operator doesn't |
| `waiting` | An approved explanation of another problem says that this newer one has the same cause | `dropped` | [Moves the cases](#duplicates) to the older one |
| `waiting` | There's no reason, the newest case is 90 days old, and the severity is 1 or 2. For a suspicion, the time starts when the problem opened | `dropped` | Says that it waited too long |
| `waiting` | The same, but the severity is 3 or 4 | `asking` | Asks the operator for a decision. The choices are an end as `dropped` or `accepted`, and another investigation |
| `investigating` | The agent has left a valid version | `checking` | Stores it, and opens a review |
| `investigating` | The launch failed, or left nothing that's valid | `investigating` | Has the draft completed once, and otherwise starts the next launch |
| `investigating` | The agent has requested a [change in a test environment](#trials) | `waiting` | Gives the turn back. The end of the change is the next reason |
| `investigating` | The agent can't go on without an answer | `asking` | Waits for the answer to the agent's question |
| `checking` | `changes-requested` | `investigating` | Gives the findings to the agent that wrote the version. If a person wrote it, the workflow gives the turn back and waits for them instead |
| `checking` | Somebody shows that a case [doesn't fit](#new-cases) | `investigating` | Withdraws the review, and waits until its agent has ended. Then it starts the next launch |
| `checking` | `approved`, with causes that have to go and no proposal to accept the problem | `fixing` | Runs [`OpenFixes`](#from-the-explanation-to-the-fixes) |
| `checking` | `approved`, with a proposal to accept the problem | `accepting` | Has the proposal judged. If the operator decides, it gives the turn back first |
| `checking` | `approved`, but the cause is still unknown, and there's no proposal either | `waiting` | Runs `OpenFixes` for the data that was missing |
| `checking` | `approved`, and an older problem has the same cause | `dropped` | Moves the cases to the older one |
| `checking` | `approved`, a suspicion can't happen, and the problem has no case | `dropped` | Links the explanation as the reason |
| `waiting`, `investigating`, `checking` | An investigation is due, but [three have run](#the-third-investigation) since the operator's last answer | `asking` | Gives the operator the choice between another investigation and acceptance |
| `fixing` | There's room for the next fix | `fixing` | Runs `OpenFixes` for it |
| `fixing` | Each cause that has to go has a work item that's `done`, and [each place](#places) has the results | `watching` | Runs `StartWatch` |
| `fixing` | All these items are over, but one is `dropped` | `asking` | Gives the operator the choice between a new item, another investigation, and acceptance |
| `fixing` | The explanation is [out of date](#new-cases) | `waiting` | Keeps the open fixes. The new case is the reason for the next investigation |
| `watching` | The [watch](#the-watch-or-a-test) is over without a new case, or the test has passed | `solved` | Runs `EndProblem` |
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
| `asking` | The operator's answer accepts the problem or drops it, and [no fix is open](#open-fixes) | `accepted` or `dropped` | Runs `EndProblem`. There's no review, because the operator has decided |
| Any | A person writes a version of the explanation | `checking` | Withdraws an open review, and waits for the end of an agent that's at work. Then it opens a review of the person's version |
| Any | A person [drops the problem](#who-can-drop-a-problem), and no fix is open | `dropped` | Cancels its review and its agent, and waits until both have stopped |

**[The turn](#the-turn) goes with the agents.** `TakeTurn` runs before each agent and each review, unless the problem has the turn already. `GiveTurnBack` runs in every move after which the problem waits for something else.

The rows for the start apply when a problem opens. After a [failure of the workflow](#pause-cancel-and-failure), the next run can begin in any state.

## The start of an investigation

The [reasons](../problems.md#when-somebody-looks-into-it) are in the model. These come from the workflow itself:

- a test after the fix has failed,
- the [change for a trial](#trials) is over,
- the operator has answered,
- an acceptance has reached its limit or its date.

**A reason counts once** (proposed). Each version of the explanation has the cases and the other reasons that it started from. Only something new leads to another investigation. Otherwise, a problem with two cases and an unknown cause would start one after the other.

**One investigation covers the open problems in the same place,** if their cause isn't known. The oldest of them gets the turn, and the others are its inputs. That uses up their reasons too.

**Its inputs are references** to the cases, the timelines, earlier explanations with their findings, and the workarounds. For the data of a case, the agent gets what's still there:

- what the incident workflow [saved before a step](index.md#what-incidents-have-to-deliver),
- the [result of a launch](../../../../../../../requirements/server/result-without-worker.yaml),
- the logs and measurements that the product, or the forge for a check or a merge, hasn't deleted yet.

The rest is gone, and the explanation says which data was missing. A way to keep more of the data is still [a gap](index.md#gaps-in-the-model). As the page about [investigations](../causes.md#an-investigation) proposes, the agent never gets what looks like a secret, and its network allows only its model and afakt's own tools.

### The turn

Each project has one turn, and a problem needs it for every agent. Whoever has it can go from `investigating` to `checking` and back without a new wait. A review in `accepting` and a test in `watching` need the turn too.

- **The problem gives it back** as soon as it doesn't need an agent any more, and also during a pause. If an agent is still at work, it waits for the end of that launch.
- **Next is a problem that a person asked about.** Then the severity counts, and after that the age. Problems that wait for something else aren't in this line.
- **The reviewer keeps to it as well.** The review workflow asks [`MayStart`](../../work-management/workflows/index.md#before-each-launch), which says no without the turn (proposed).

A project never has two of these agents at once. That's the point of the turn.

### Results of an investigation

`StoreExplanation` checks the draft before anybody judges it. It's valid under these conditions:

1. Each cause has [evidence](../causes.md#evidence) of the kind `reproduced` or `observed`. Otherwise, the explanation has to say that the cause is unknown.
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
| A proposal to accept the problem, next to the explanation | [Acceptance](#acceptance) |

A workaround can come with each of them. It doesn't have to wait for the review, because it [doesn't give anybody more rights](../problems.md#workaround).

**A case that doesn't fit** goes to another problem after the approval. `AddCase` moves it, and stores on the case which problem it has left. Because of that, the case [never comes back](index.md#the-first-case).

### Trials

To switch a cause on and off, the agent uses its own workload. Sometimes that's not enough. It then requests a change in a test environment, and its launch ends.

The change has a workflow of its own, with the [usual permission](../../change-management/permission.md#who-decides). After its end, the problem waits for the turn again, and a new launch goes on with the result. Meanwhile, the turn goes to another problem, because a change can take hours.

### The third investigation

In the model, the operator gets a question after the third investigation [without an approved explanation](../causes.md#an-investigation). Here, every launch for `investigate` counts since their last answer (proposed). It doesn't matter whether a reviewer refused the version, the cause is still unknown, or the fix didn't help. Each one costs the same.

A launch doesn't count if somebody stopped it, if it only completed a draft, or if [a known fault explains its failure](../../work-management/waiting.md#kinds-of-wait). The question lists what the three have found, with a recommendation. If the recommendation is to accept the problem, it already has a reason, a limit, and a date.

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

Only an approved explanation makes a problem a duplicate, because two failures that look alike can have different causes. The workflow of the newer problem then ends it. In one transaction, everything moves to the older one: cases, workarounds, and open fixes. The newer one keeps a link. For the older one, that's the same as a new case, so a `solved` one can open again.

## From the explanation to the fixes

`OpenFixes` is a program. It runs only while the newest version of the explanation has an approval and isn't out of date. For each cause that has to go, it writes a work item:

| Part of the item | Comes from |
| --- | --- |
| Intent | The cause, with the problem as its [origin](../../work-management/origins.md) |
| Criteria | The proof of the explanation |
| System | The part of the product that has the cause |

- **The approval of the explanation isn't one for the item.** The [work item workflow](../../work-management/workflows/work-item.md) has it reviewed like any other. A plan can remove the cause with pulls or [changes](../../change-management/index.md), or with both.
- **One item for each cause.** If the cause already has an open `defect`, that one counts. If the same cause is back after a fix, it gets a new item.
- **The fix waits if there's no room.** A project has at most [five open items](index.md#agents-that-nobody-asked-for) of this kind. The next one goes to the problem with the highest severity, and then to the oldest.
- **If the cause is in another project's product,** a problem opens there too, [as the model proposes](../problems.md#open-questions). Here, a fix makes this product cope with it, or somebody accepts the problem.

**The rest of the explanation helps the next time,** such as a better alarm or a check. `OpenFixes` writes these items [as improvements](index.md#gaps-in-work-management), each with its risk. If one is over a limit, it stays in the list of the explanation and gets its item when there's room, for as long as the problem is open. After that, a person can still have it written. The problem never waits for them.

### Open fixes

**A problem can't be over while a fix for one of its causes is open.** Only the causes in the newest approved explanation count. Otherwise, somebody would work on a problem that everybody has agreed to live with. `EndProblem` refuses it, and names the items. As soon as they're `done` or `dropped`, the end goes on by itself. A duplicate can end at once, because its fixes move.

A cause can be missing from the newest approved explanation while its fix is still open. That fix goes on like any other item, and the problem can end without it.

### Places

A place is an [environment](../../change-management/environments.md#environments) or, for a library or an app, a release. `ReadPlaces` answers for each place with a case whether every fix is in use there, as the [conditions for solved](../problems.md#conditions-for-solved) say. A place that no longer exists doesn't count. This workflow doesn't bring a fix anywhere.

If a fix still isn't in use somewhere after 7 days, afakt tells somebody and goes on waiting.

## The watch or a test

`StartWatch` stores how the problem can end, before the first count:

1. It takes the chances from the proof. Examples are the runs of a test, the deployments in an environment, or the days.
2. It works out the number of chances that led to one case. Only the time before the first fix was in use counts.
3. Three times that number is the [length of the watch](../problems.md#the-watch).
4. With only one case, without a way to count, or if the watch would take more than 90 days, a test decides instead.

**Nobody can change these numbers after the fix.** They come from the records and from an explanation that somebody has reviewed. Whoever wrote the fix can't make the watch shorter.

**`CountWatch` runs once a day** and after each wake. A chance counts only if it came after the last place got its fix, and if somebody would have noticed the failure. It leaves out the time in which a detector or an alarm was off.

**The test is the proof of the explanation.** If a check has already run it on a merged commit with every fix, and it failed without them, that's the result. Otherwise, an agent for `verify` runs it. A missing result isn't a failure, and the agent completes it.

### Conditions for the end

`EndProblem` checks these for `solved`, in the transaction that ends the problem:

1. The newest version of the explanation has an approval, and isn't out of date.
2. Each cause in it that has to go has an item that's `done`.
3. Each place with a case has every fix.
4. The watch is over, or a verification of this version has passed. Its author had no part in the fix.
5. No open incident has one of the fixes among its suspects (proposed). A fix that breaks something else hasn't helped.
6. No pause covers the problem.

It then writes the verification. If a case arrives a moment later, the problem opens again.

## Acceptance

A proposal to [accept the problem](../problems.md#acceptance) comes from an investigation, or from a person in `waiting`. It has the reason, a limit, and a date. The severity says who decides:

| Severity | Who decides |
| --- | --- |
| 1 or 2 | A review by an agent that didn't write the proposal |
| 3 or 4 | The operator, with an answer to a question |

- **A verdict or an answer counts for one version of the proposal,** and `EndProblem` compares that and the severity again. If the severity has risen since the verdict, the operator decides.
- **After the end, a yes doesn't cover a higher severity** (proposed). If the severity of an `accepted` problem rises to 3 or 4, the problem opens again and the operator gets the question. It doesn't matter whether a case, a duplicate, or an agent has raised it, or who said yes before.
- **Only the operator lowers a severity** (proposed), so nobody can turn a severe problem into a small one to avoid the question.
- **A no is final for that proposal.** The next one needs another investigation or a person.

**This workflow doesn't wait for any of that.** The work service counts the cases, and has a timer for the date. It also compares the severity each time that changes. Each of the three can open the problem again.

### Who can drop a problem

If the severity is 1 or 2, any person who may work in the project can. If it's 3 or 4, it takes the operator. An agent can't. It needs an approved explanation, which says that the problem is a duplicate or can't happen.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadProblem` | Reads the problem with its cases, explanations, verdicts, proposals, fixes, and pauses, and the other problems of the project that could go first, all in one transaction | It only reads |
| `TakeTurn` | Gives the project's turn to this problem, if it's free and the problem is next | The problem has the turn already |
| `GiveTurnBack` | Ends the turn, if no agent of the problem is at work, and wakes the next problem | The turn is free already |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../work-management/workflows/work-item.md#activities) | |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](index.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `investigate` to the problem, and the link to the launch | It finds the ID and the link |
| `StoreExplanation` | [Checks what a launch left](#results-of-an-investigation), and stores it as a version. It stores a workaround and a proposal next to it | It finds the version of that launch |
| `AddCase` | [Moves a case that doesn't fit](#results-of-an-investigation) to another problem | The case has left this one already |
| `OpenFixes` | Writes the work items for which there's room, in one transaction | It finds the item for that version and cause |
| `ReadPlaces` | Says for each place whether every fix is in use | It only reads |
| `StartWatch` | Stores what counts as a chance, the length, and the start | It finds the watch for the same version and the same fixes |
| `CountWatch` | Counts the chances and cases since the start | It gets the same number, or a newer one |
| `StoreVerification` | Stores the result of the test for one version | It finds the result of that launch |
| `MoveCases` | Ends the problem as a duplicate, and gives its cases, workarounds, and fixes to the older one | The problem is a duplicate already |
| `EndProblem` | Checks the conditions again, and sets the state with its reason, in one transaction | The problem has that state already |

## Signals and waits

`wake` is the only signal. A new case, a verdict, an answer, the end of a fix, a deployment, and a release each send one. The end of a [trial](#trials) does too, and so does the end of an incident that has a fix among its suspects.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A reason | A wake after a new case or a request | 90 days, and then [the move for that](#moves) |
| The turn | A wake when it's free | 1 day |
| The change for a trial | A wake after its end | None, because the change has limits of its own |
| An agent | The launch's result | The launch's own time limit |
| A verdict | The end of the review workflow | 1 hour, or 1 day for a person |
| A version from a person | A wake after it | 1 day |
| Room for a fix | A wake after the end of another item | 1 day |
| A fix | A wake after its end | None, because the item has limits of its own |
| A place without the fix | A wake after a deployment or a release | 7 days |
| An incident with a fix among its suspects | A wake when it's `closed` or `dismissed` | None, because the incident has limits of its own |
| The watch | The daily count | 90 days, and then the test |
| An answer | A wake after it | 1 day |

After a limit, afakt tells somebody, and the wait goes on. Only the first and the watch have a move of their own.

## Pause, cancel, and failure

The [overview](index.md#pauses-stops-and-cancellation) has the rules. These come on top:

- **During a pause,** the count of the watch goes on, because it only reads. The problem isn't `solved` before the pause is over.
- **After a cancellation of the agent,** the workflow waits until it has stopped, and then gives the turn back.
- **After a failure,** the next run reads the records and takes the state that follows from them. An agent that's still at work finishes. The workflow waits for the end of that launch and then has the version completed. The turn is in the database, so nobody else gets it in the meantime.

## Records

It writes the versions of the explanation from its launches, workarounds and proposals that come with them, and the fixes when it opens them. The watch, the turn, and the end of the problem come from here too. That's also true for the questions, the verifications of the explanation, and each review when it opens one. A verdict, an answer, and the state of an item come from others. Cases come only from `AddCase` and `MoveCases`. The incident workflow records each use of a workaround and what it did, and this workflow only reads that.

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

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

## Open questions

1. **Does the reviewer of an explanation need a second launch,** so that they see the data first? The proposal is no at first. With `Send`, the workflow could give them the explanation only after their own list of candidates.
2. **Does a suspicion with a severity of 4 always get an agent?** The proposal is yes, as in the model. Because of the turn, they still run one after the other.
