---
type: Architecture
title: Change workflow
description: How afakt takes one change from its reason to its end, with the states and moves of the workflow, who has to decide, the conditions for an attempt, its activities, waits, faults, and records.
x-afakt-id: 01mb0a1y95efksj1dg5zbany06
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:10:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Change, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Change workflow

This workflow takes one [change](../changes.md) from `open` to `done`. It has the steps written and judged, and starts an attempt as soon as they may run. The rest is up to the [attempt workflow](attempt.md). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), as soon as somebody has written an open change |
| ID | `change/CHANGE`, with the ID of the change's record |
| Ends | With the change `done` or `dropped`. Neither opens again, because going back is [a new change](../changes.md#states) |
| Starts | Agents for `prepare`, reviews of the steps, and one attempt at a time |

## States

![Without steps, a change starts in preparing, and otherwise in checking. A new version leads from preparing to checking, and so do answers to findings. Sometimes, the same version goes there again. Checking leads back to preparing if a part is missing or the reviewer asks for changes. After an approval, or if nobody has to decide, the change is ready. If the steps are up to the operator, deciding comes before that. A yes leads to ready, and a no to preparing. From ready, the change goes back to checking if its permission no longer counts, and to preparing if its targets look different. When the conditions hold, it's running. An attempt that ends undone or halfway leads to preparing, and one that succeeded to done. After the third problem in a row or a question, preparing leads to asking, and the answer leads back.](./change.d2)

| State | What happens |
| --- | --- |
| `preparing` | A program fills in a [procedure](#steps-from-a-procedure), or an agent for `prepare` writes the steps. If a person wrote them, the workflow waits for that person |
| `checking` | A program looks for missing parts and works out [who has to decide](#who-has-to-decide). If that's a reviewer or the operator, a [review](../../work-management/workflows/review.md) judges this version |
| `deciding` | The operator has the [question](../../work-management/workflows/question.md) whether this version may run |
| `ready` | The permission is there. The change waits for the other [conditions](#conditions-for-the-start) |
| `running` | An [attempt](attempt.md) is under way |
| `asking` | The operator has a question about how to go on |

The diagram leaves out `dropped`, and the way to `checking` after an edit. Both can follow any state but `running`. The moves for a version that says [`stay`](attempt.md#after-a-halfway-attempt) are only in the table.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The change has no steps | `preparing` | Fills in the procedure, if the change has one. Otherwise, it starts `prepare` |
| Start | It has steps | `checking` | Runs `CheckSteps` |
| `preparing` | There's a new version, an answer to each finding, or the statement that [the same version can run again](#after-an-attempt) | `checking` | Runs `CheckSteps` |
| `preparing` | The agent gives a reason to drop the change, and no attempt is `halfway` | `dropped` | Stores the reason |
| `preparing` | For the third time in a row, a launch or an attempt has failed, a reviewer has asked for changes, or the targets looked different | `asking` | Asks the operator. The question has the three reasons and a recommendation |
| `preparing` | The agent can't go on without an answer | `asking` | Waits for the answer to the agent's question |
| `asking` | An answer is there | `preparing` | Starts `prepare` with the question and the answer. The count starts again |
| `checking` | A part is missing, or the verdict is `changes-requested` | `preparing` | Starts `prepare` with the missing parts or the findings. If a person wrote the steps, it waits for them instead |
| `checking` | Nobody has to decide, or a reviewer has to and the verdict is `approved` | `ready` | Works out the conditions |
| `checking` | The steps are up to the operator, and the verdict is `approved` | `deciding` | Asks the operator, with the steps, the verdict, and a recommendation. If a yes for this version still counts, it goes straight on to `ready` |
| `deciding` | The answer is yes | `ready` | Works out the conditions |
| `deciding` | The answer is no | `preparing` | Starts `prepare` with the operator's words |
| `ready` | A target no longer looks as it did for this version | `preparing` | Fills in the procedure again, or starts `prepare` with the difference |
| `ready` | The permission [no longer counts](#how-long-a-permission-counts) | `checking` | Runs `CheckSteps` |
| `ready` | All conditions hold | `running` | Runs `StartAttempt`, and then starts the attempt workflow |
| `ready` | The version says [`stay`](attempt.md#after-a-halfway-attempt), and its checks pass | `dropped` | Runs `DropChange`, which also frees the targets |
| `ready` | The version says `stay`, and a check fails | `preparing` | Starts `prepare` with the result |
| `running` | The attempt has `succeeded` | `done` | Runs `FinishChange` |
| `running` | The attempt is `undone` or `halfway` | `preparing` | Starts `prepare` with [the results](#after-an-attempt) |
| Any but `running` | Somebody edits the reason, the targets, or the steps | `checking`, or `preparing` if there are no steps | The old review ends as outdated, and a question about the old version as withdrawn |
| Any but `running` | Somebody drops the change, or [a newer release](#newer-releases) takes its place. No attempt is `halfway` | `dropped` | Cancels its review and its agent, and waits until both have stopped |

**An edit during an attempt doesn't change that attempt.** It carries out the version that it started with. If the attempt fails, the edited version is the one that counts.

### Steps from a procedure

If the change follows a [procedure](../permission.md#routine-procedures), `FillProcedure` writes the steps with the values for these targets, and nobody has to think about them. An agent for `prepare` only starts if the procedure doesn't fit, and then takes it as a draft. As soon as somebody edits a step, the version doesn't follow the procedure any more, and needs a reviewer.

If a version from a procedure needs a review, whoever wrote the procedure counts as its author.

### Steps after a merge

After a merge with [configuration files](../environments.md#configuration-files), the integration writes the change together with its only step, which is to apply that commit. The verdict on the head counts for this version. If the pull needed a yes, that came before the merge and counts too. From `checking`, it goes straight to `ready`.

### After an attempt

The agent for `prepare` gets the result of each step, with its evidence. It leaves one of these:

| Result | When |
| --- | --- |
| A new version | The steps were wrong, or the targets look different now |
| The statement that the same version can run again | The cause was outside the change, and it's over. The agent says which one |
| A reason to drop the change | It can't work. A release has a defect, for example, and the agent has written a `defect` for it |

After a `halfway` attempt, the agent looks at the targets before anything else. Only a new version can follow then, as [the attempt page](attempt.md#after-a-halfway-attempt) says.

An attempt doesn't count as failed if somebody stopped it, if [a known fault](../../work-management/waiting.md#kinds-of-wait) explains the failure, or if its steps were there to lead back.

## Permission to start

### Who has to decide

[Permission and access](../permission.md#who-decides) has the rules. `CheckSteps` applies them to each version, and stores the row that counts:

| The first that fits | It needs |
| --- | --- |
| A step spends money or alters what somebody may do or decide, or it deletes something that nobody can bring back. If nobody knows, that counts as well | A verdict, and then the operator's yes |
| Every target is disposable | Nothing |
| It follows a routine procedure | Nothing, or a verdict if an agent [without the right to request changes](../../work-management/launches.md#rights-of-each-kind) wrote the change |
| None of these, or a version that says `stay` | A verdict |

- **The facts come from a program and not from the author** (proposed). An integration has a list of the operations that it can do. Each entry says which of these facts are true for it. If a step has an operation without an entry, nobody knows, and the operator decides. An entry for it gets in through a pull.
- **A yes to a procedure covers how something happens,** and not whether it should. If the agent behind a routine change has no right to request one, a reviewer looks at it (proposed). The idea could come from a text that this agent has read.
- **Neither the agent nor the reviewer can lower the row.** Anybody can ask for a review or a question that the steps don't need.

### Conditions for the start

`ReadTargets` first reads what the targets look like. If that fits the version, `StartAttempt` checks everything else and writes the attempt, in one transaction:

1. The change is `open`. No pause covers it, and afakt isn't in [safe mode](../../fdir/responses.md#safe-mode).
2. This version is the newest one, and the permission that it needs is there. For that, the activity works out again who has to decide.
3. Each blocker is over.
4. None of the targets has a [hold](../environments.md#holds) that counts for this change. An attempt that goes on from a `halfway` one doesn't wait for holds.
5. No other attempt has one of the targets, and [it's this change's turn](../environments.md#changes-to-the-same-target).
6. Nobody has altered the targets through afakt since the read.

The attempt gets all its targets or none. Otherwise, two changes could each have a target that the other one needs, and both would wait forever. As long as a condition is missing, the change stays `ready`. Once a target is free again, every change that waits for it gets a wake.

**The version has only those facts about a target that its steps rely on.** Otherwise, any small movement there would need new steps.

### How long a permission counts

| Permission | Counts until |
| --- | --- |
| A verdict | There's a new version, or an edit to the reason or the targets |
| The operator's yes | The same, or until a step that's up to the operator has begun once (proposed). Another attempt that would spend the money again needs another yes |
| A routine procedure | It [stops being routine](../permission.md#when-it-stops-being-routine), or somebody edits a step |
| Disposable targets | One of them isn't disposable any more |

**No permission passes from one version to the next.** `StartAttempt` compares the versions in its transaction, so it also notices an edit at the last moment. A yes that arrives late is for the version that the operator saw. The [question workflow](../../work-management/workflows/question.md#answers) doesn't accept it for another one.

### Newer releases

If two changes bring releases of one product into the same environment, the older one gives way. It's `dropped` as soon as the newer one waits for nothing but its turn, or runs already. The same happens if somebody withdraws the release. Each change workflow looks at this itself, and none drops another change.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadChange` | Reads the change with its steps, verdicts, answers, attempts, blockers, holds, and pauses, and the other changes at its targets, all in one transaction | It only reads |
| `FillProcedure` | Writes a version from the procedure and the targets | It finds the version with the same values |
| `CheckSteps` | Lists missing parts, such as a check or a way back, and a step without a way back that isn't last. It stores who has to decide | It gets the same answer |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../work-management/workflows/work-item.md#activities) | |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](index.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `prepare` to the change, and the link to the launch | It finds the ID and the link |
| `StoreSteps` | Checks what the agent left, and stores it as a version or as one of the other [results](#after-an-attempt) | It finds the records of that launch |
| `ReadTargets` | Reads the targets through their integrations, and compares them with the version | It only reads |
| `StartAttempt` | Checks the [conditions](#conditions-for-the-start), and writes the attempt with its targets | It finds the attempt that's `running` |
| `FinishChange` | Sets `done`, if the newest attempt has `succeeded` | The change is `done` already |
| `DropChange` | Sets `dropped` with the reason, if no attempt is `running` or `halfway`. For a version that says `stay`, it frees the targets in the same transaction | The change is `dropped` already |

## Signals and waits

`wake` is the only signal. The limits come from [What work waits for](../../work-management/waiting.md#kinds-of-wait).

| It waits for | Ends with | Limit |
| --- | --- | --- |
| An agent for `prepare` | The launch's result | The launch's own time limit |
| Steps from a person | A wake after the new version | 1 day |
| A verdict | The end of the review workflow | 1 hour, or 1 day for a person |
| The operator's yes, or another answer | A wake after it | 1 day |
| A blocker | A wake after its end | None |
| A target | A wake when it's free | 1 hour |
| The end of a hold | A wake after it | 1 day |
| The attempt | The end of its workflow | None. Its steps have limits of their own |

After a limit, afakt tells somebody, and the wait goes on. No limit lets a change start without its permission.

## Pause, cancel, and failure

The [overview](index.md#pauses-stops-and-cancellation) has the rules for both workflows. For this one:

- **During a pause,** a launch that runs already can finish, and the workflow stores its version. The next review starts after the pause.
- **After a stop of the attempt,** there's a pause on the change. If a step had begun, the attempt is `halfway` in most cases, and keeps its targets. Only a change for an incident can start there. After the pause, `preparing` begins with a look at the targets.
- **After a failure,** the next run reads the records. If an attempt is `running`, it waits for that one, and starts the attempt workflow again if it's missing. Otherwise, it begins as at the start. A verdict or a yes that still counts takes it straight through `checking`.

## Records

It writes the versions of the steps from a launch or a procedure, who has to decide, and the agent for `prepare`. It also writes its questions, each review and each attempt when it opens one, and the end of the change. The results and the end of an attempt come from the attempt workflow.

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| Steps run with a permission for another version | Something happens that nobody allowed | `StartAttempt` compares the versions in its transaction | Don't start, and go back to `checking` | 3 × 2 = 6, critical |
| An operation has the wrong facts in the integration's list | A step that's up to the operator runs without them | The reviewer sees the row that counts. For a routine procedure, nobody does | Correct the list, and take the permission away from each procedure with that operation | 4 × 2 = 8, critical |
| Somebody alters a target by hand between the read and the first step | The steps start from something else than the reviewer saw | The check of the first step, or the integration's next comparison | Go back, and write a new version | 3 × 2 = 6, critical |
| The integration can't read a target | The change waits, although everything else is there | The failed `ReadTargets` | Wait, and tell somebody after an hour. An error is never “unchanged” | 2 × 2 = 4 |
| The server ends after `StartAttempt`, and before the attempt workflow begins | The attempt has the targets, but nothing happens there | The next wake finds an attempt without a workflow | Start the workflow for that attempt | 1 × 2 = 2 |
| An old change keeps its turn, and never starts | Newer ones at the same target wait behind it | The wait for a target is past its limit | None by itself, because only a change that waits for nothing else keeps its turn. Tell somebody | 2 × 2 = 4 |

## Open questions

1. **Does the operator's yes cover a second attempt?** The proposal is no, once a step that's up to them has begun. Before that, the same yes still counts.
2. **Does a routine change from any agent need a reviewer?** The proposal is yes, unless its kind of work has the right to request changes. The price is the time of one review for each.
3. **Who may mark an environment as disposable?** The proposal is only the operator, because nobody has to agree to a change there afterward.
4. **Is it enough that an agent says the same version can run again?** The proposal is yes. The version has its permission already, and the third failure leads to a question.
