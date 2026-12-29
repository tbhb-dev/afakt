---
type: Index
title: Workflows of work management
description: How Temporal workflows take work from an open item to a finished one. Covers who starts which workflow, the rules that they share, and what became of each workflow of the earlier factory.
status: draft
updated: "2026-12-29"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of work management

The [work model](../index.md) says which records there are. These pages say what moves them. For that, afakt has six workflows in Temporal. They start agents and wait for people and programs. After each result, they take the next step. Everything here is a proposal, and none of it has code yet.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Work item](work-item.md) | One item that isn't a goal | The item is `done` or `dropped` |
| [Goal](goal.md) | One goal, with its children in view | The goal is `done` or `dropped` |
| [Build](build.md) | One attempt at the code of an item, or at the fix of a pull | There's a head, or a reason why not |
| [Pull](pull.md) | One pull | It's `merged` or `closed` |
| [Review](review.md) | One version of something | It has a verdict, or the version is out of date |
| [Question](question.md) | One question | It has an answer, or nobody needs one any more |

A merge is a step of the pull workflow, and a [pause](#pauses-stops-and-cancellation) is something that each workflow obeys. Neither has a workflow of its own.

## Who starts what

![The work service starts the workflows for work items, goals, pulls, and questions. A build starts from the work item workflow for each new pull, and from the pull workflow for each fix. Reviews of an item and its plan come from the work item workflow, those of a goal and its plan from the goal workflow, and those of a head from the pull workflow. On the forge, the build workflow opens the pull, and the pull workflow allows the merge. Dashed lines mark the work service and the forge, because they aren't workflows.](./starts.d2)

Each kind of start has one starter, and no other workflow does it:

| Start | Only starter | When |
| --- | --- | --- |
| Work item or goal workflow | The work service | An item opens, also when it opens again |
| Pull workflow | The work service | A pull is there, whether the build workflow opened it or somebody on the forge did |
| Question workflow | The work service | An agent or a workflow asks, or an answered question gets another answer |
| Review of a work item or its plan | The work item workflow | A version needs a verdict |
| Review of a goal or its plan | The goal workflow | A version needs a verdict |
| Review of a head | The pull workflow | The head has passed its checks |
| Build of the kind `build` or `research` | The work item workflow | An approved item needs a pull that it doesn't have, or a report |
| Build of the kind `fix` | The pull workflow | A verdict, a check, or a merge calls for one |
| Launch of the kind `write`, `plan`, or `verify` | The workflow of the item, or of the goal | Its page says when |
| Launch of the kind `validate` | The goal workflow | Everything else about the goal holds |
| Launch of the kind `build`, `fix`, or `research` | The build workflow | Once for each build, and once more to repair a draft |
| Launch of the kind `review` | The review workflow | An agent has to judge |
| Merge | The forge | The rules of the target branch allow it |

Reviews of changes, problems, and releases come from the workflows of those records, in later designs. The check whether an incident is over belongs there too.

**In these cases, two starters could meet:**

- **An open pull belongs to the pull workflow.** While an item has one for a target branch, the work item workflow doesn't start a build there.
- **An open child belongs to its own workflow.** The one above only watches it.

## How they work

- **The records decide.** Each move begins with an activity that reads the records in afakt's database. The workflow's memory never replaces that read, and neither does a message.
- **The only signal is `wake`.** It means that a record has changed, and doesn't say which one. After each change, the work service sends it to the workflow of that record, and to those of the records that [wait for it](../waiting.md). The look at everything open, every five minutes, sends it too.
- **A wake also starts a missing workflow.** Temporal does both in one call, so an open record can't stay without its workflow for long. A run that finds its record over ends at once.
- **The ID of a workflow contains the ID of its record.** Temporal then refuses a second one. Items and goals share the form `work-item/ID`, so an item that turns into a goal never has two.
- **Builds and reviews are children** of the workflow that starts them, as Temporal understands it. A cancellation then goes on to them, and if their starter fails, they still finish. A starter that had to begin again is no longer their parent, and cancels them by their ID. The other four have no parent, because they go on after whoever caused them has ended.
- **Every result is in a record.** The starter gets it straight from its child. If the starter had to begin again in the meantime, it reads the record.
- **A state on these pages is a step of the workflow.** The record keeps only [its own state](../work-items.md#progress). Screens show what the record waits for, which says the same thing in words.

They run on the Temporal worker in the server, and never on an `afakt-worker`. For an agent, they call [`ExecuteAgentLaunch`](../../../../rfcs/0005-workload-placement/launches.md#the-call), which returns when the launch has ended.

**A long wait doesn't fill the history.** Now and then, a workflow starts over with an empty one, through `ContinueAsNew`. It does that only while it has neither a child nor a launch running, because it would lose the connection.

### Before each launch

An activity called `MayStart` answers whether a launch, a build, or a review can begin right now. It checks these conditions:

1. afakt isn't in [safe mode](../../fdir/responses.md#safe-mode), and no [restriction](../../fdir/responses.md#restrictions) holds launches back.
2. No [pause](../waiting.md#pauses) covers the record.
3. The item has every yes that [its origin](../origins.md#rights-of-each-origin) calls for.
4. If a loop for improvements started the work, its [share of launches](../origins.md#limits-for-improvements) has room.
5. No other launch of the same kind works on the same record.
6. Fewer than three launches of this kind [have failed in a row](../waiting.md#kinds-of-wait).

If the last one isn't true, the operator gets a question. For the others, the workflow waits, and looks again after a wake or a minute.

**Something can still change between this answer and the start.** Then a launch works on an old version. Its result has the versions that it started from, so nobody mistakes it for a current one.

### Numbers for attempts

A second build of the same item needs an ID of its own. Its number is one more than the earlier attempts that are over, which means that they have a result or that their workflow no longer runs. Suppose that the starter had to begin again while an attempt runs. It gets the same number as before, and finds that attempt.

The [link between a launch and its record](../launches.md#parts-of-the-link) keeps the number and the end of an attempt (proposed). Launches count in the same way.

## Pauses, stops, and cancellation

| What happens | What every workflow does |
| --- | --- |
| Somebody pauses the record, or an item above it | It starts nothing new. What runs already can finish, and its result counts after the pause |
| Somebody stops a launch | The launch returns `cancelled`. The server has paused the work behind it, and the workflow waits for the end of that pause. This doesn't count as a failure |
| The operator stops everything | Each launch ends, also with `cancelled`. The workflows stay and start nothing until the operator ends safe mode and says what stays paused |
| Its starter cancels it, because the item is `dropped` or the pull is over | It passes that on to its launch and waits until the agent has stopped. Then it writes what it knows, and ends |
| It fails | [Its agent goes on](../../../../rfcs/0005-workload-placement/launches.md#a-failed-calling-workflow) and finishes. The next wake starts the workflow again, and `MayStart` holds back a second launch until the first one has ended |

**Nobody cancels a work item, goal, pull, or question workflow by hand.** The next wake would start it again. Whoever wants the work to stop pauses or drops the record.

## Time limits

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| An activity that uses only afakt's database | 10 seconds | 1 minute |
| A call to a forge | 30 seconds | 10 minutes |
| Work on a copy of a repository, such as a commit or a push | 5 minutes, with a heartbeat | 30 minutes |
| A launch | Its own time limit. If its worker stops reporting, the workflow waits until the worker is back or a person ends the launch | The next try is a new launch, and the third failure in a row leads to a question |
| A wait | None | None. After [its limit](../waiting.md#kinds-of-wait), afakt tells somebody, and the workflow goes on waiting |

The numbers are first guesses. When an activity has used up its tries, the workflow does what [Faults in workflows](../../fdir/workflows.md#after-the-last-try) says for work that can wait. Taking a pull out of the merge queue is the exception, because that has to finish.

## Common faults

The pages have the faults of each workflow. These can happen in any of the six. The scores mean the same as in [Faults and alarms](../faults.md#faults), and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A wake never arrives | The next step starts late | The look every five minutes finds a step that nobody took | That look sends another one | 1 × 3 = 3 |
| A workflow is gone, but its record is open | The work stands still | The same look | The wake starts it again | 1 × 2 = 2 |
| A workflow can't go on, because of a mistake in its code | The work stands still until somebody corrects the code | A detector for [stuck workflows](../../fdir/workflows.md#stuck-workflows) | Report it. Temporal tries again by itself | 2 × 2 = 4 |
| The server ends in the middle of an activity | The same step runs twice | Nothing, because it's harmless | Every activity first looks for what an earlier try has left | 1 × 3 = 3 |
| A read fails, and the code takes that for “nothing there” | Work starts twice, or an item finishes before its work is over | A test for each read | An error is never an empty answer. Without an answer, no move happens | 3 × 2 = 6, critical |
| A result arrives for a version that's no longer current | An old verdict or build could count | The versions in the result | Store it, and don't count it | 1 × 3 = 3 |

**Some faults of the earlier design are gone.** Its workflows sent each other commands, and needed a list of unanswered ones, which could go out twice or not at all. Now they share a database, and a wake can come any number of times. Temporal keeps their timers through a restart, so a lost timer isn't on the list either.

## Earlier workflows

An earlier design of this factory had more workflows. They read GitHub before each move, and kept their status on GitHub issues. afakt has a model of its own now, and a copy of the old workflows wouldn't fit it.

| Earlier workflow | Now |
| --- | --- |
| `issue` | [Work item](work-item.md). The status on the issue goes, because the item's records already show it |
| `issue/build` | [Build](build.md). It no longer waits for the end of its pull |
| `pr` | [Pull](pull.md), and [Review](review.md) for the judging |
| `plan` | [Goal](goal.md). An item has one parent, so two plans can't follow the same work any more. Its order for picking work waits for a decision about [what comes first](../work-items.md#open-questions) |
| `design` | None, because a design is a pull. Its rules for reviewers are in [Review](review.md#rules-for-every-review). The extra rounds after a third refusal go, and a question takes their place |
| `request` | [Question](question.md), if a person has to answer or to do something. An agent that needs work from another agent writes a work item or a [change](../../change-management/index.md) |
| `decision` | [Question](question.md) too. The search for an earlier answer comes from here |
| `change` | The workflow of [change management](../../change-management/index.md), in a later design |
| `release` | The workflow of [release management](../../release-management/index.md), in a later design |
| `incident` | The workflow of [incident management](../../incident-management/index.md), in a later design |
| `improvement` | The workflow of [problem management](../../problem-management/index.md), in a later design. The [limits for improvements](../origins.md#limits-for-improvements) are part of the work model |
| `run` | The agent dispatcher, the workload dispatcher, and the workload runner of [RFC 0005](../../../../rfcs/0005-workload-placement/index.md) |
| `account` | Also the agent dispatcher, which checks the model account before a launch |
| `host` | The list of workers in RFC 0005, which has their reports and conditions |
| `ci` | Waits for a design of builds and checks. Until then, the forge runs the [checks](../reviews.md#checks) |
| Build of a workspace | The design of [workspaces](../../workspaces/contents.md#workspace-images), which has the builds of their images |
| Execution of changes to resources | The [attempts](../../change-management/changes.md#attempts) of change management |
| Lessons for the factory's loops | Rules on these pages. The [work item](work-item.md) compares each build with the plan's estimate. The [pull](pull.md) picks up a corrected check from its target branch. A [review](review.md) waits for another provider, and never falls back to the maker's |

## Gaps in the model

The workflows need more than the model has today. Each is a proposal, with its reason on the page.

| Gap | Proposal |
| --- | --- |
| Who says whether an item [needs a plan](work-item.md#items-without-a-plan)? | The item says it, and its reviewer agrees or not |
| How does afakt know [which pulls a plan leads to](work-item.md#pulls-of-a-plan)? | The plan lists them, each with an estimate of its size |
| Which launch completes an item [without an intent or criteria](work-item.md#states)? | `write`, as after a review that asked for changes |
| Where are the [number and the end of an attempt](#numbers-for-attempts)? | In the link between the launch and its record |
| When does a record show [its launch](build.md#activities)? | From the start. `ExecuteAgentLaunch` has to give the launch's ID then, and not only at the end |
| Who asks for a merge if [the forge merges by itself](pull.md#merges-by-the-forge)? | Nobody. afakt's check on the head says that the pull may merge, and covers blockers and pauses too |
| Does a stop of everything reach [an approved pull outside the queue](pull.md#pauses-and-stops)? | Yes. afakt takes back its check on every open pull |
| When does the [clock of a verdict](pull.md#states) start? | When the checks have passed, because the review waits for them |
| What does a person see of a question while afakt [looks for an earlier answer](question.md#states)? | Nothing. The question gets a time when afakt sent it, and isn't in their list before that |

## Open questions

1. **Should a new run of a workflow use the result of a launch that the failed run had started?** RFC 0005 says no [for the first version](../../../../rfcs/0005-workload-placement/launches.md#a-failed-calling-workflow). The new run waits for the end of that launch and starts another one, and people can still read the first result. If this happens often, using that result would save hours of work.
2. **Does a review wait for the checks?** The proposal is yes. An agent then never judges a head that a program would refuse, but each pull takes longer by the time of its checks.
