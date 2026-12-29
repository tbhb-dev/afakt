---
type: Architecture
title: Build workflow
description: How one attempt turns an agent's work into a signed commit on a pull, with the states and moves of the workflow, its results, activities, limits, faults, and records.
x-afakt-id: 01mazymnndeb8828bamt53en7m
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Build, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Build workflow

One run of this workflow is one attempt at the code of an item, or at the fix of a pull. An agent writes the code. The workflow then checks what it left, and makes the commit, the push, and the pull itself, because [an agent never pushes](../pulls.md#heads). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work item workflow](work-item.md) or the [pull workflow](pull.md), as a child of theirs |
| Ends | With one of the [results](#results). It doesn't wait for reviews, checks, or the merge |
| Starts | One agent launch, and a second one only to repair a draft |

## Kinds

| Kind | Started by | ID | What the agent leaves |
| --- | --- | --- | --- |
| `build` | Work item workflow | `build/ITEM/BRANCH/NUMBER` | A patch for a new pull, and the pull's title and description |
| `research` | Work item workflow | `research/ITEM/NUMBER` | A report. It becomes a pull with one file, or a comment if it's short |
| `fix` | Pull workflow | `fix/PULL/NUMBER` | A patch for the same pull, or an answer to each finding |

`BRANCH` is the ID of the target branch's record. The [number](index.md#numbers-for-attempts) says which attempt this is.

## States

![The build starts in working, after the commit and the inputs are fixed. When the agent has ended, checking looks at the result. If only a draft is invalid, the build goes back to working once. With a usable patch, committing comes next. Without a patch, the build ends as explained if there are answers or a reason, and as failed if there's nothing usable. A patch over the size limit ends it as too-big. After committing comes pushing. If the branch has moved, the build is outdated. A head for an open pull ends it as delivered. For a first head, opening makes the pull, and then it's delivered too.](./build.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | `MayStart` says yes | `working` | Fixes the start commit and the version of each input, and starts the launch |
| `working` | The agent has ended | `checking` | Reads the patch and the drafts from the launch's result |
| `checking` | The patch is good, but a draft is missing or invalid | `working` | Continues the session once, for the drafts alone. It ignores any change to the code from then on |
| `checking` | There's a usable patch | `committing` | Makes the commit in afakt's own copy of the repository |
| `checking` | A `fix` has no patch, but an answer to each finding or a reason outside the pull | `explained` | Stores the answers |
| `checking` | The patch is [over the limit for its size](#before-the-commit) | `too-big` | Keeps the patch with the launch, and pushes nothing |
| `checking` | None of these | `failed` | Stores the reason |
| `committing` | The commit is there | `pushing` | Pushes it |
| `pushing` | The source branch isn't where the build started | `outdated` | Pushes nothing |
| `pushing` | The pull exists | `delivered` | Records the head with its launch |
| `pushing` | It's the first head | `opening` | Opens the pull |
| `opening` | The pull is open | `delivered` | Records the pull and its head, and links the work items |

## Results

| Result | What the starter does next |
| --- | --- |
| `delivered` | Nothing more. The pull has a new head, and the pull workflow goes on |
| `explained` | The pull workflow opens another review with the answers, or repeats the check or the merge that failed for a reason outside |
| `too-big` | The work item workflow goes back to the plan. For a `fix`, the operator gets a question |
| `outdated` | The pull workflow looks at the head that somebody else has pushed |
| `failed` | The starter tries again. The third failure in a row leads to a question |
| `cancelled` | Whoever stopped the launch has also paused the work |

An agent may also end with a question, because it can't go on without the answer. In that case, the build ends as `failed` with a link to the question, and the starter waits. It doesn't count as one of the three failures.

## Inputs for the agent

- **The current item and the approved plan,** each in the version that the review was about.
- **For a `fix`, everything that's wrong at once.** That includes the findings, each failed check, and the cause of a failed merge, so that one fix can settle them together.
- **Each question with its answer,** in the person's own words.
- **The command that runs the repository's checks.** The agent runs it before it ends, so that CI has nothing new to say. Its word for that isn't proof. The [checks](../reviews.md#checks) on the head are.
- **The limit for the size, and what to do there:** leave out a part that works without the rest, and say so.

It doesn't get credentials for the forge.

## Before the commit

A program checks what came back, because so far it's only the agent's claim:

1. The patch applies to the start commit.
2. It leaves the files alone that this kind of work [may not change](../origins.md#risk-of-an-improvement).
3. It doesn't contain a secret.
4. The title, the description, and the commit message have the form that the project's settings require.
5. Its size, counted from the patch itself, is at most twice the estimate. Without a plan, the project's limit for one pull takes the place of the estimate.

A patch with a secret never leaves the server. The build ends as `failed`, and the operator gets a message with the name of the file and the kind of secret, but without the secret itself.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `MayStart` | Says whether [the launch can begin](index.md#before-each-launch) | It only reads |
| `FixInputs` | Reads the newest commit of the branch, and the versions of the item, the plan, and the findings | The first answer stays in the workflow's history |
| `ExecuteAgentLaunch` | Runs the agent, as a [child workflow](../../../../rfcs/0005-workload-placement/launches.md#the-call) | It finds the launch with the same ID |
| `LinkLaunch` | Writes the [link between the launch and its subject](../launches.md#parts-of-the-link) | It finds the link |
| `CheckResult` | Runs the checks from the last section | It only reads |
| `Commit` | Makes one signed commit. The workflow fixes its author, time, and parent before the first try | It makes the same commit again, with the same ID |
| `Push` | Moves the source branch to that commit, if the branch is where the build expects it | The branch is there already |
| `OpenPull` | Opens the pull, and switches on [merging by the forge](pull.md#merges-by-the-forge) | It finds the open pull of that source branch |
| `StoreHead` | Records the head, the pull, and the links to its work items | It finds the head |

**The link should exist while the agent works,** and not only afterward. Otherwise, the item would look as if nobody had started. For that, `ExecuteAgentLaunch` has to say the launch's ID as soon as there is one (proposed).

## Signals and waits

A build doesn't listen to `wake`. It keeps the inputs that it started with, so a change to the item can't confuse it. The one thing that it reacts to is a cancellation.

| It waits for | Limit |
| --- | --- |
| A place for the workload, and then the agent | The launch's own time limit |
| The forge, for example during the push | [10 minutes for all tries](index.md#time-limits). Then it goes on when the forge answers again |

## Pause, cancel, and failure

These cases add to the [common rules](index.md#pauses-stops-and-cancellation):

- **During a pause,** a build that runs already can finish and push its head. Nobody reviews it, and it can't merge before the pause is over.
- **After a cancellation while the agent works,** the build waits until the agent has stopped. It keeps the patch with the launch and pushes nothing.
- **After one during the push,** it finishes the step that it's in and records the result. A pull without a record would be worse than a needless one. The pull workflow then closes a pull whose items are all over.
- **If the build itself fails,** its agent finishes. The patch stays with the launch, and a person can still use it.

## Records

It writes the head, the pull, and the pull's links to the work items. The answers to findings, the comment with a short report, and the links to its launches come from here too. It never writes a verdict, a check, or a merge, and it doesn't change the item or its plan.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The patch contains a secret | It could get out with the push | The check before the commit | Push nothing, and tell the operator | 4 × 2 = 8, critical |
| The launch ends without its patch, because its worker never came back | Hours of work are missing | The fault [An agent run's result is incomplete](../../../faults/agent-result-incomplete.md) | End as `failed`, and leave the rest to that fault | 4 × 1 = 4, critical |
| The forge's answer to the push or to the new pull never arrives | A second pull for the same work | The search for the source branch, before every try | Go on with the pull that's there | 1 × 2 = 2 |
| The pull is open, but the server ends before it has a record | The pull belongs to no item | `StoreHead` runs again after the restart. Without the workflow, the comparison with the forge finds the pull | Record it with the item from its source branch | 2 × 2 = 4 |
| The search finds somebody else's pull with the same branch name | A stranger's code counts as the agent's | The pull has to come from afakt's own account, and from the same repository | Refuse it, and end as `failed` | 3 × 2 = 6, critical |
| The forge refuses the push | The work waits | [Refused credentials](../faults.md#integration-service) | Keep the commit, and push it once the forge accepts the credentials | 2 × 2 = 4 |
| The agent says that it's finished, and the patch is empty | The item still needs its code, and nobody notices | `CheckResult` | End as `failed` | 1 × 3 = 3 |

## Open questions

1. **Does a program run the repository's checks again before the push?** The proposal is no. It would take another workload for each build, and the forge does the same right after the push.
2. **How short is a report that fits into a comment?** The proposal is 300 words.
