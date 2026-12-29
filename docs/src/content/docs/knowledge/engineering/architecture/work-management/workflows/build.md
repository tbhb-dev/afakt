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
| Starts | One launch of [the maker](#the-maker), and a second one only to repair a draft |

## Kinds

| Kind | Started by | ID | What the agent leaves |
| --- | --- | --- | --- |
| `build` | Work item workflow | `build/ITEM/BRANCH/NUMBER` | A patch for a new pull, and the pull's title and description |
| `research` | Work item workflow | `research/ITEM/NUMBER` | A report. It becomes a pull with one file, or a comment if it's short |
| `fix` | Pull workflow | `fix/PULL/NUMBER` | A patch for the same pull, or an answer to each finding |

`BRANCH` is the ID of the target branch's record. The [number](index.md#numbers-for-attempts) says which attempt this is.

## The maker

The agent that makes the code is the maker. It stays from the first build to the last fix:

| Situation | What the build calls |
| --- | --- |
| The item has no maker for this target branch, or the pull has none, such as one that a person hands over | `CreateAgent` and `Wait` |
| The maker is there, as for most fixes and for each repair of a draft | `Send`, at the level [`session`](index.md#what-carries-over) |
| One of the [four cases](index.md#who-gets-the-work) for a new maker is true, for example a changed plan | `CreateAgent` and `Wait`. The new maker takes the place of the earlier one in the record |

- **The record has the maker's ID from the start.** As soon as `CreateAgent` returns, `RecordAgent` writes the agent's ID to the item, or to the pull for a `fix`. When the build opens a pull, that gets the ID too. Each `fix` finds the maker there. Another build of the item takes the maker of its last pull on that branch, because a `fix` may have created a new one.
- **One agent can do every kind.** `build` and `fix` have [the same rights](../launches.md#rights-of-each-kind). The fix of a report needs no more than `research` has.
- **Its workspace has to be at the start commit.** The maker still has its files from last time, but the branch may have moved, for example because the pull workflow merged the target branch. Before the launch, afakt brings the start commit into the workspace and keeps what the maker hasn't delivered yet. Otherwise, the next patch would take back somebody else's change.

## States

![The build starts in working, after the commit and the inputs are fixed. When the maker's launch has ended, checking looks at the result. If only a draft is invalid, the build goes back to working once. With a usable patch, committing comes next. Without a patch, the build ends as explained if there are answers or a reason. A short report ends it as delivered, and nothing usable as failed. A patch over the size limit ends it as too-big. After committing comes pushing. If the branch has moved, the build is outdated. A head for an open pull ends it as delivered. For a first head, opening makes the pull, and then it's delivered too.](./build.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | `MayStart` says yes | `working` | Fixes the start commit and the version of each input, and gives the work to the maker |
| `working` | The launch has ended | `checking` | Reads the patch and the drafts from the launch's result |
| `checking` | The patch is good, but a draft is missing or invalid | `working` | Gives the same agent the drafts alone, once, with `Send`. It ignores any change to the code from then on |
| `checking` | There's a usable patch | `committing` | Makes the commit in afakt's own copy of the repository |
| `checking` | A `fix` has no patch, but an answer to each finding or a reason outside the pull | `explained` | Stores the answers |
| `checking` | A `research` has no patch, but a [short report](#open-questions) | `delivered` | Stores the report as a comment on the item |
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
| `delivered` | Nothing more, if the pull has a new head. The pull workflow goes on. After a short report, the work item workflow has the criteria verified |
| `explained` | The pull workflow opens another review with the answers, or repeats the check or the merge that failed for a reason outside |
| `too-big` | The work item workflow goes back to the plan. For a `fix`, the operator gets a question |
| `outdated` | The pull workflow looks at the head that somebody else has pushed |
| `failed` | The starter tries again with another build, and the same maker gets the work. The third failure in a row leads to a question |
| `cancelled` | Whoever stopped the agent has also paused the work. After the pause, the starter begins another build |

An agent may also end with a question, because it can't go on without the answer. In that case, the build ends as `failed` with a link to the question, and the starter waits. After the answer, the next build gives it to the same maker. This doesn't count as one of the three failures.

## Inputs for the agent

- **The current item and the approved plan,** each in the version that the review was about.
- **For a `fix`, everything that's wrong at once.** That includes the findings, each failed check, and the cause of a failed merge, so that one fix can settle them together.
- **Each question with its answer,** in the person's own words.
- **After a lost launch, the order to look first** at [what's already there](index.md#after-a-failed-launch).
- **The command that runs the repository's checks.** The agent runs it before it ends, so that CI has nothing new to say. Its word for that isn't proof. The [checks](../reviews.md#checks) on the head are.
- **The limit for the size, and what to do there:** leave out a part that works without the rest, and say so.

It doesn't get credentials for the forge.

## Before the commit

A program checks what came back, because so far it's only the agent's claim:

1. The patch applies to the start commit.
2. It leaves the files alone that this kind of work [may not change](../origins.md#risk-of-an-improvement).
3. It doesn't contain a secret.
4. The title, the description, and the commit message have the form that the project's settings require.
5. Its size, counted from the patch itself, is at most twice the estimate. Without a plan, the project's limit for one pull takes the place of the estimate. If the operator has allowed more in an answer, that number counts.

A short report only has to pass the third check, because it never becomes a commit.

A patch or a report with a secret never leaves the server. The build ends as `failed`, and the operator gets a message with the name of the file and the kind of secret, but without the secret itself.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `MayStart` | Says whether [the launch can begin](index.md#before-each-launch) | It only reads |
| `FixInputs` | Reads the newest commit of the branch, and the versions of the item, the plan, and the findings | The first answer stays in the workflow's history |
| `CreateAgent`, `Wait`, `Send` | The [calls for the maker](index.md#agents-and-their-launches) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the maker's ID to the item or the pull, and the [link between the launch and its subject](../launches.md#parts-of-the-link) | It finds the ID and the link |
| `CheckResult` | Runs the checks from the last section | It only reads |
| `Commit` | Makes one signed commit. The workflow fixes its author, time, and parent before the first try | It makes the same commit again, with the same ID |
| `Push` | Moves the source branch to that commit, if the branch is where the build expects it | The branch is there already |
| `OpenPull` | Opens the pull, and switches on [merging by the forge](pull.md#merges-by-the-forge) | It finds the open pull of that source branch |
| `StoreText` | Writes the answers of a `fix` to their findings, or a short report as a comment on the item | It finds the text of that launch |
| `StoreHead` | Records the head, the pull with its maker, and the links to its work items | It finds the head |

**The link exists while the agent works,** and not only afterward. Otherwise, the item would look as if nobody had started. `CreateAgent` returns the agent's ID at once, and `RecordAgent` runs before `Wait`. With that ID, everybody can read the launch's ID too. `Send` returns only at the end of the launch, so `RecordAgent` runs beside it. The record has the agent's ID already. With that ID, `RecordAgent` looks for the agent's open launch, and tries again until there is one. It's the right one, because an agent has at most one, and `MayStart` found none before. What if the launch is over before `RecordAgent` finds it? Then the result of `Send` has the launch's ID.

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
- **If the build itself fails,** its agent finishes. The patch stays with the launch, and a person can still use it. The next build waits for the end of that launch and then goes to the same maker.

## Records

It writes the head, the pull, and the pull's links to the work items. The maker's ID, the answers to findings, the comment with a short report, and the links to the launches come from here too. It never writes a verdict, a check, or a merge, and it doesn't change the item or its plan.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The patch contains a secret | It could get out with the push | The check before the commit | Push nothing, and tell the operator | 4 × 2 = 8, critical |
| The launch ends without its patch, because its worker never came back | Hours of work are missing | The fault [An agent run's result is incomplete](../../../faults/agent-result-incomplete.md) | End as `failed`. The next build gives [the same maker](index.md#after-a-failed-launch) the work again | 4 × 1 = 4, critical |
| The maker's workspace is behind the start commit | Its patch takes back somebody else's change | `CheckResult` compares the workspace's commit with the start commit | End as `failed`, before the commit | 3 × 2 = 6, critical |
| The build fails after `CreateAgent` and before the record has the ID | The next build doesn't find the maker, and creates a second one | The [work key](../launches.md#open-questions) of the first launch, while that one is open | Wait for the end of that launch | 1 × 1 = 1 |
| The forge's answer to the push or to the new pull never arrives | A second pull for the same work | The search for the source branch, before every try | Go on with the pull that's there | 1 × 2 = 2 |
| The pull is open, but the server ends before it has a record | The pull belongs to no item | `StoreHead` runs again after the restart. Without the workflow, the comparison with the forge finds the pull | Record it with the item from its source branch | 2 × 2 = 4 |
| The search finds somebody else's pull with the same branch name | A stranger's code counts as the agent's | The pull has to come from afakt's own account, and from the same repository | Refuse it, and end as `failed` | 3 × 2 = 6, critical |
| The forge refuses the push | The work waits | [Refused credentials](../faults.md#integration-service) | Keep the commit, and push it once the forge accepts the credentials | 2 × 2 = 4 |
| The agent says that it's finished, but there's no patch, answer, or short report | The item still needs its result, and nobody notices | `CheckResult` | End as `failed` | 1 × 3 = 3 |

## Open questions

1. **Does a program run the repository's checks again before the push?** The proposal is no. It would take another workload for each build, and the forge does the same right after the push.
2. **How short is a report that fits into a comment?** The proposal is 300 words.
