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

The [work model](../index.md) says which records there are. These pages say what moves them. For that, afakt has six workflows in Temporal. They give work to agents, and wait for people and programs. After each result, they take the next step. None of it has code yet. Everything on these pages is a proposal, with one exception: a workflow [creates agents and never launches](#agents-and-their-launches).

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
| Build of the kind `fix` | The pull workflow | A verdict, a check, or a merge calls for one, and the pull [doesn't belong to an attempt](pull.md#pulls-of-an-attempt) |
| Work of the kind `write`, `plan`, or `verify` | The workflow of the item, or of the goal | Its page says when |
| Work of the kind `validate` | The goal workflow | Everything else about the goal holds |
| Work of the kind `build`, `fix`, or `research` | The build workflow | Once for each build, and once more to repair a draft |
| Work of the kind `review` | The review workflow | An agent has to judge |
| Merge | The forge | The rules of the target branch allow it |

Reviews of changes, problems, and releases come from the workflows of [change](../../change-management/workflows/index.md), [problem](../../problem-management/workflows/index.md), and [release management](../../release-management/workflows/index.md). The [incident workflow](../../incident-management/workflows/incident.md) checks whether an incident is over.

**In these cases, two starters could meet:**

- **An open pull belongs to the pull workflow.** While an item has one for a target branch, the work item workflow doesn't start a build there.
- **An open child belongs to its own workflow.** The one above only watches it.

### A failed check on a target branch

A check can fail on a target branch when no pull is open, so no pull workflow could answer for it. The work service does that (proposed), when it sees the result and at each look at everything open:

| The records say | What the work service does |
| --- | --- |
| A check has failed on the newest commit of a target branch, and nobody has repeated it there | Records one repeat for this commit and this check. The [write workflow](../../project-management/workflows/write.md) sends it to the forge |
| The repeat has passed | Reports the failure to problem management, with [`AddCase`](../../problem-management/workflows/index.md#the-first-case) |
| The repeat has failed too, or the forge refuses it, and the check hasn't passed on a newer commit | Writes a `defect` with this check as its [origin](../origins.md#rights-of-each-origin), unless there's an open one for the same check and branch. The item then gets its workflow like any other |

**Each step is one transaction,** and looks for the repeat or the `defect` first. There's never a second repeat for the same commit and check. The pull workflow repeats only the checks of its own head. It [holds its merge back](pull.md#conditions-for-the-merge) until the target branch passes.

## How they work

- **The records decide.** Each move begins with an activity that reads the records in afakt's database. The workflow's memory never replaces that read, and neither does a message.
- **The only signal is `wake`.** It means that a record has changed, and doesn't say which one. After each change, the work service sends it to the workflow of that record, and to those of the records that [wait for it](../waiting.md). The look at everything open, every five minutes, sends it too.
- **A wake also starts a missing workflow.** Temporal does both in one call, so an open record can't stay without its workflow for long. A run that finds its record over ends at once.
- **The ID of a workflow contains the ID of its record.** Temporal then refuses a second one. Items and goals share the form `work-item/ID`, so an item that turns into a goal never has two.
- **Builds and reviews are children** of the workflow that starts them, as Temporal understands it. A cancellation then goes on to them, and if their starter fails, they still finish. A starter that had to begin again is no longer their parent, and cancels them by their ID. The other four have no parent, because they go on after whoever caused them has ended.
- **Every result is in a record.** The starter gets it straight from its child. If the starter had to begin again in the meantime, it reads the record.
- **A state on these pages is a step of the workflow.** The record keeps only [its own state](../work-items.md#progress). Screens show what the record waits for, which says the same thing in words.

They run on the Temporal worker in the server, and never on an `afakt-worker`. [Agents and their launches](#agents-and-their-launches) has the calls that give work to an agent.

**A long wait doesn't fill the history.** Now and then, a workflow starts over with an empty one, through `ContinueAsNew`. It does that only while it has no child and doesn't wait for an agent, because it would lose the connection.

### Before each launch

An activity called `MayStart` answers whether an agent can get work right now. Workflows also run it before they start a build or a review. It checks these conditions:

1. afakt isn't in [safe mode](../../fdir/responses.md#safe-mode), and no [restriction](../../fdir/responses.md#restrictions) holds launches back.
2. No [pause](../waiting.md#pauses) covers the record. This doesn't count for the review of a [pull of an attempt](pull.md#pulls-of-an-attempt), or for [`operate`](../../change-management/workflows/index.md#agents).
3. The item has every yes that [its origin](../origins.md#rights-of-each-origin) calls for. Completing the item's text and the review of that text don't need the operator's yes, because it comes only after the approval. A [stranger's text](../../project-management/integrations.md#edits-from-outside) still needs somebody to accept it first.
4. If a loop for improvements started the work, its [share of launches](../origins.md#limits-for-improvements) has room.
5. No other launch of the same kind works on the same record, and the agent that would get the work has no open launch.
6. Fewer than three launches of this kind [have failed in a row](../waiting.md#kinds-of-wait) for this record. The count goes on when another agent takes over.

If the last one isn't true, the operator gets a question. For the others, the workflow waits, and looks again after a wake or a minute.

**Something can still change between this answer and the start.** Then a launch works on an old version. Its result has the versions that it started from, so nobody mistakes it for a current one.

### Numbers for attempts

A second build of the same item needs an ID of its own. Its number is one more than the earlier attempts that are over, which means that they have a result or that their workflow no longer runs. Suppose that the starter had to begin again while an attempt runs. It gets the same number as before, and finds that attempt.

The [link between a launch and its record](../launches.md#parts-of-the-link) keeps the number and the end of an attempt (proposed). Launches count in the same way.

## Agents and their launches

An [agent](../../../../terms/agent.md) lasts, and a launch is one run of it. A workflow creates an agent, or gives an existing one more work. It never creates a launch. afakt does that in both cases.

These are the calls that the design of agents proposes. That design isn't on `main` yet:

| Call | What it does |
| --- | --- |
| `CreateAgent` | Creates an agent with its first launch, and returns the agent's ID at once |
| `Wait` | Waits for the end of the agent's open launch, and returns its result |
| `Send` | Gives the same agent more work, which makes a new launch. It returns the result after the end of that launch |
| `ExecuteAgent` | `CreateAgent` and `Wait` in one call |

- **These workflows use `CreateAgent` and `Wait`, and not `ExecuteAgent`.** Between the two, an activity called `RecordAgent` writes the agent's ID to the record that the work belongs to. A build and its pull have separate workflows, and the later one finds the agent only there.
- **Whoever has the agent's ID can read its launches,** also while one of them runs. A record can then show a launch from its start.
- **An agent has at most one launch that hasn't ended.**
- **Prompts and results are references.** Their text never goes into the history of a workflow.

### Who gets the work

| Work | Agent |
| --- | --- |
| `build`, `fix`, `research`, and the repair of a draft | The **maker**. An item has one for each target branch, and a pull keeps the one that built it |
| `write` | First a new one, and then always the same for this item or goal |
| `plan` | First a new one, and then whichever wrote the last version of the plan |
| `verify`, `validate` | Each time a new one, which had no part in the work |
| `review` | For each review a new one, and never a maker |

**The maker stays,** because it knows the code and why it's like that. A new one takes over in these cases:

1. Since the maker got its first work, the plan has changed.
2. Its next work needs other rights or another agent profile. An agent's rights [never widen](../../agents/identity.md).
3. Somebody has deleted the maker, or its retention time has passed.
4. Its last two reviews have both asked for changes.

After a third refusal, there's a question, whoever the maker is. Each new maker gets the records, with all findings and answers, but not the conversation of the earlier one. It uses the same provider if that one is free, because each further provider that helps [can't review the pull](../../agents/identity.md#providers).

**`write` and `plan` go back to the same agent after a refusal.** Only the second and third case lead to a new one there.

**A reviewer gets `Send` only to complete its own verdict,** when that's missing or invalid. The next review goes to a new agent, which finds all earlier findings in the records and doesn't need the old conversation. Besides, the agent of an outdated review may still be at work, and couldn't take a second launch. For `verify` and `validate`, the agent completes a missing result in the same way.

### What carries over

An agent's spec sets a default level, and each launch can choose another one. The levels belong to the design of agents:

| Level | What the next launch finds |
| --- | --- |
| `reset` | The harness's state and settings, built again from the spec |
| `memory` | The same, and the harness's memory files |
| `session` | The same as with `memory`, and the conversation |

Settings, hooks, and servers for the Model Context Protocol (MCP) always come from the spec. `/workspace` and `/output` stay at every level.

**Each `Send` on these pages uses `session`.** The maker then knows what it tried, and a reviewer doesn't have to read everything again for one missing line.

**A draft from an earlier launch can look like a new one,** because `/output` stays. For that reason, each prompt has the number of the attempt, and the agent writes it into its drafts. A draft with another number counts as missing.

### After a failed launch

afakt doesn't try again by itself. The workflow does, with `Send`, or with a new agent in the cases of [the list](#who-gets-the-work). Before that, [`MayStart`](#before-each-launch) counts the failures.

**Sometimes a worker stops reporting** while an agent works there:

1. The call keeps waiting until the worker reports again. Only a person can end the launch before that. No second agent starts in the meantime.
2. Once the launch has ended as lost, the workflow gives the same agent the work again, at the level `session`.
3. That prompt says to check first what's already there: what somebody pushed, and what the agent has written or commented.

What a lost workload leaves behind isn't settled, and nobody has tested it. Without the conversation, the agent goes on from its workspace and the records.

## Pauses, stops, and cancellation

| What happens | What every workflow does |
| --- | --- |
| Somebody pauses the record, or an item above it | It starts nothing new. What runs already can finish, and its result counts after the pause. A [pull of an attempt](pull.md#pulls-of-an-attempt) goes on |
| Somebody stops an agent | The call returns `cancelled`. The agent has no launch then until somebody gives it work again. The server has paused the work behind it, and the workflow gives it work only after the end of that pause. This doesn't count as a failure |
| The operator stops everything | Each agent stops, also with `cancelled`. The workflows stay and start nothing until the operator ends safe mode and says what stays paused |
| Its starter cancels it, because the item is `dropped` or the pull is over | It passes that on to its agent and waits until that has stopped. Then it writes what it knows, and ends |
| It fails | [Its agent goes on](../../agents/execution.md#a-failed-calling-workflow) and finishes its launch. The next wake starts the workflow again, and `MayStart` holds back the next launch until that one has ended |

**Nobody cancels a work item, goal, pull, or question workflow by hand.** The next wake would start it again. Whoever wants the work to stop pauses or drops the record.

## Time limits

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| An activity that uses only afakt's database | 10 seconds | 1 minute |
| A call to a forge | 30 seconds | 10 minutes |
| Work on a copy of a repository, such as a commit or a push | 5 minutes, with a heartbeat | 30 minutes |
| A launch | Its own time limit. If its worker stops reporting, the workflow waits until the worker is back or a person ends the launch | The next try is [another launch](#after-a-failed-launch), and the third failure in a row leads to a question |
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
| A draft from an earlier launch is still in `/output` | An old text counts as the new result | The number of the attempt in the draft | Treat the draft as missing | 2 × 2 = 4 |
| The agent is gone when it should get more work | `Send` has nobody to work | The answer to `Send` | Create a new agent, and give it the records | 1 × 2 = 2 |

**Some faults of the earlier design are gone.** Its workflows sent each other commands, and needed a list of unanswered ones, which could go out twice or not at all. Now they share a database, and a wake can come any number of times. Temporal keeps their timers through a restart, so a lost timer isn't on the list either.

## Earlier workflows

An earlier design of this factory had more workflows. They read GitHub before each move, and kept their status on GitHub issues. afakt has a model of its own now, and a copy of the old workflows wouldn't fit it.

| Earlier workflow | Now |
| --- | --- |
| `issue` | [Work item](work-item.md). The status on the issue goes, because the item's records already show it |
| `issue/build` | [Build](build.md). It no longer waits for the end of its pull |
| `pr` | [Pull](pull.md), and [Review](review.md) for the judging |
| Flow of a change and its merge gate, in the earlier design of forges | [Pull](pull.md). The gate is [afakt's check](pull.md#conditions-for-the-merge) on the head |
| A merge queue of afakt's own | Comes later (proposed). Until then, the forge merges, with its own queue where it has one. Without a queue, nothing tests two pulls together before they merge |
| Comparison with the forge | The [comparison workflow](../../project-management/workflows/compare.md) of project management |
| Alarm response, in the earlier design of alarms | For an alarm that joins an incident, the [incident workflow](../../incident-management/workflows/incident.md). A workflow for an alarm without an incident comes later. So far, the alarm pages say [when its agent hands over](../../alarms/index.md#handover-conditions) and [how the operator hears](../../alarms/delivery.md) |
| Scheduled review of operations, in the earlier operations standards | Comes later (proposed). Until then, afakt doesn't review its operations on a schedule |
| Scheduled review of runbooks and repeated failures, in the same standards | [Problem management](../../problem-management/index.md) collects the repeats of a failure as cases of one problem when they arrive. Its regular search for patterns is a proposal for later. A known error is a problem with a workaround. Updating the procedures comes later (proposed) |
| `plan` | [Goal](goal.md). An item has one parent, so two plans can't follow the same work any more. Its order for picking work waits for a decision about [what comes first](../work-items.md#open-questions) |
| `design` | None, because a design is a pull. Its rules for reviewers are in [Review](review.md#rules-for-every-review). The extra rounds after a third refusal go, and a question takes their place |
| `request` | [Question](question.md), if a person has to answer or to do something. An agent that needs work from another agent writes a work item or a [change](../../change-management/index.md) |
| `decision` | [Question](question.md) too. The search for an earlier answer comes from here |
| `change` | The [workflows of change management](../../change-management/workflows/index.md) |
| `release` | The [workflows of release management](../../release-management/workflows/index.md) |
| `incident` | The [workflows of incident management](../../incident-management/workflows/index.md) |
| `improvement` | The [workflows of problem management](../../problem-management/workflows/index.md). The [limits for improvements](../origins.md#limits-for-improvements) are part of the work model |
| `run` | The agent dispatcher, the workload dispatcher, and the workload runner of [workload scheduling](../../workloads/scheduling.md) |
| `account` | Also the agent dispatcher, which checks the model account before a launch |
| `host` | The list of workers in workload scheduling, which has their reports and conditions |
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
| How does it know [which changes a plan leads to](work-item.md#changes-of-a-plan)? | The plan lists them too. Each pull and each change has an ID that later versions keep |
| Who says whether [a person has to do something](work-item.md#a-persons-action) in place of a build? | The item says it, and its reviewer agrees or not |
| Who answers for a [failed check on a target branch](#a-failed-check-on-a-target-branch)? | The work service, with one repeat for each commit and check |
| Which kind of work completes an item [without an intent or criteria](work-item.md#states)? | `write`, as after a review that asked for changes |
| Where are the [number and the end of an attempt](#numbers-for-attempts)? | In the link between the launch and its record |
| Where does the next workflow find [the maker](#who-gets-the-work)? | The item has a field for the agent of each kind of work, and for `build` one for each target branch. The pull has one for its maker. Next to the agent is the version of the plan that it started with |
| Which agent [judges a review](review.md#who-may-review)? | The reviewer in its record is a person or an agent, and no longer a launch |
| What does somebody [stop](../waiting.md#pauses)? | The agent. The page about waits still says that it's a launch |
| Who asks for a merge if [the forge merges by itself](pull.md#merges-by-the-forge)? | Nobody. afakt's check on the head says that the pull may merge, and covers blockers and pauses too |
| Does a stop of everything reach [an approved pull outside the queue](pull.md#pauses-and-stops)? | Yes. afakt takes back its check on every open pull |
| When does the [clock of a verdict](pull.md#states) start? | When the checks have passed, because the review waits for them |
| What does a person see of a question while afakt [looks for an earlier answer](question.md#states)? | Nothing. The question gets a time when afakt sent it, and isn't in their list before that |

### Gaps in the design of agents

These pages also need something from the design of agents:

| Gap | Proposal |
| --- | --- |
| How does a workflow choose [what carries over](#what-carries-over)? | `Send` takes the level. Without one, the default from the agent's spec counts |
| How does a maker get [the start commit of its next work](build.md#the-maker)? | `Send` takes the commit. Before the launch, afakt brings it into the workspace |
| What's left [after a lost workload](#after-a-failed-launch)? | At least the workspace, `/output`, and the conversation as they were at the last copy. Somebody has to test it |

## Open questions

1. **Should a new run of a workflow use the result of a launch that the failed run had started?** [Agent execution](../../agents/execution.md#a-failed-calling-workflow) says no for the first version. The new run waits for the end of that launch, and then gives the same agent the work again. The agent still has its workspace, and people can read the first result. If this happens often, using that result would save the second launch.
2. **Does a review wait for the checks?** The proposal is yes. An agent then never judges a head that a program would refuse, but each pull takes longer by the time of its checks.
3. **Does somebody else write an item or a plan after two refusals?** The proposal is no, unlike for a maker. These texts are short, and the next refusal leads to a question anyway.
