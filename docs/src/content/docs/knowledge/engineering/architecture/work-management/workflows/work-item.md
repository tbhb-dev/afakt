---
type: Architecture
title: Work item workflow
description: How afakt takes one work item from open to done, with the states and moves of the workflow, its activities, waits, faults, and records.
x-afakt-id: 01mazymmvtfvv8s29qcxg6pes8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Work item, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Work item workflow

This workflow takes one [work item](../work-items.md) from `open` to `done`. It gets the item checked and planned, and starts the builds. After the merges, it has every criterion verified. Goals have [a workflow of their own](goal.md). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), when an item opens for the first time or again |
| ID | `work-item/ITEM`, with the ID of the item. A goal has the same form |
| Ends | With the item `done` or `dropped`. If its type becomes `goal`, this workflow ends too, and the next wake starts the other one |
| Starts | Reviews of the item and its plan, builds, and agents for `write`, `plan`, and `verify` |

## States

![An item starts in checking. After the verdict changes-requested, or if parts are missing, it goes to writing, and back to checking with a new version. After an approval it's ready. From there it goes to planning if it needs a plan, and otherwise straight to delivering. A new version of the plan goes to checking-plan, which leads back to planning or on to delivering. If the approved plan lists children, writing comes first, and then delivering. A build that's too big leads from delivering back to planning. Once the pulls and children are over, verifying follows. A failed criterion leads back to delivering. When the conditions hold, the item is done.](./work-item.d2)

| State | What happens |
| --- | --- |
| `checking` | A program looks for missing parts, and then a [review](review.md) judges the item's current version |
| `writing` | The agent for `write` corrects the item, or says why a finding is wrong. It also writes the children of an approved plan |
| `ready` | The item has its approval. It may still wait for a blocker or for the operator's yes |
| `planning` | The agent for `plan` writes a version of the plan |
| `checking-plan` | A review judges that version |
| `delivering` | Builds run, pulls are open, or children are |
| `verifying` | Programs and new agents for `verify` look at the merged result |
| `asking` | The work waits for the answer to a [question](question.md). It isn't in the diagram, because each state can lead there and back |

The diagram also leaves out `dropped` and the way back to `checking` after a change to the item. Both can follow any state.

An item without an intent or criteria goes to `writing` at once (proposed). An agent as its reviewer would only say what a program already knows. If the text comes from a stranger, nothing starts until somebody with access [accepts it](../../project-management/integrations.md#edits-from-outside).

## Moves

“Starts `write`” and “starts `plan`” mean a new agent only the first time. After that, and so after each refusal, [the same agent](index.md#who-gets-the-work) gets the work with `Send`.

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The item is open | `checking` | Runs `CheckParts`, and opens a review if nothing is missing |
| `checking` | A part is missing, or the verdict is `changes-requested` | `writing` | Starts `write` with the missing parts or the findings. If a person wrote the item, it waits for them instead |
| `checking` | The verdict is `approved` | `ready` | Waits for blockers and for a yes, if the item needs them |
| `writing` | There's a new version, or an answer to each finding | `checking` | Opens the next review |
| `writing` | The launch wrote the children of the approved plan | `delivering` | Leaves them to their own workflows |
| `ready` | The item has no more waits, and needs a plan | `planning` | Starts `plan` with the item, its requirements, and the known faults of its systems |
| `ready` | The item has no more waits, and doesn't need a plan | `delivering` | Starts one build |
| `planning` | There's a version | `checking-plan` | Opens a review of the plan |
| `planning` | The plan says that the work costs more than it gains | `asking` | Asks the operator, with that as the recommendation |
| `checking-plan` | `changes-requested` | `planning` | Starts `plan` with the findings, for the same agent |
| `checking-plan` | `approved`, and the plan lists children | `writing` | Starts `write` with the approved version |
| `checking-plan` | `approved`, and the plan lists pulls | `delivering` | Starts the builds that can begin. If the plan has changed, each gets a new maker |
| `delivering` | A pull that others need has merged | `delivering` | Starts the next builds of the plan |
| `delivering` | A build ended as [`too-big`](build.md#results) | `planning` | Starts `plan` with the measured size |
| `delivering` | Somebody closed a pull without a merge | `asking` | Gives the operator the choice between another build, another plan, and dropping the item |
| `delivering` | Every pull of the plan and every child is over, or a short report is there | `verifying` | Starts what the criteria need |
| `verifying` | A verification failed | `delivering` | Starts a build with the evidence of the failure, for the same maker |
| `verifying` | All [conditions for done](../work-items.md#conditions-for-done) hold | `done` | Runs `FinishItem` |
| Any | The intent, the description, or a criterion changed | `checking` | Opens a review of the new version. Builds that run already can finish |
| Any | The same kind of launch failed three times, whichever agents had them, or a review asked for changes a third time | `asking` | Asks the operator, with a recommendation |
| `asking` | An answer is there | The state before | Goes on with the question and the answer among the inputs. An agent that asked gets them itself, with `Send` |
| Any | Somebody drops the item | `dropped` | Cancels its builds and reviews, and waits until their agents have stopped |

**Children only come from an approved plan** (proposed). After a refused review, `write` corrects the item and nothing else, because the item could otherwise get to `delivering` without an approval. If it's too big, its new version says that it needs a plan.

### Items without a plan

A small fix [doesn't need a plan](../work-items.md#plan), but the model doesn't say who decides that. The proposal is a field on the item, “needs a plan”, which its author sets. The reviewer can disagree with it in a finding. A program sets it to yes if the item's product has two or more repositories, because the item alone doesn't say which one to change.

### Pulls of a plan

A plan leads to one or more pulls. If the item is too big for that, the plan lists children instead, and says which criteria each of them serves. For each pull, it says (proposed):

- the repository and the target branch,
- what it delivers, and which of the plan's other pulls have to merge first,
- an estimate of its size in changed lines, and what the change gains.

The workflow starts every build whose earlier pulls have merged, so work in two repositories can overlap. On one target branch, each build waits for the one before.

**A program compares the estimate with the result.** If a build passes twice the estimate, it doesn't get a pull. The plan was wrong about the cost, and a reviewer has to judge again whether the gain justifies it.

**People can read the approved plan where they read the pull.** The description of each pull has a link to that version of the plan in afakt. On the forge, it also has the plan's list of pulls with their order.

### Verification

Only a merged result counts. For each criterion without a current verification, the workflow looks for a check that already answers it, and creates an agent for `verify` if there's none.

- **A missing result never leads to another build.** The agent that left it out completes it. If somebody has deleted that agent, a new one verifies the criterion.
- **A failed one leads to a build,** with the commit, the evidence, and the criterion as its inputs. The [maker](build.md#the-maker) of the first build gets it.
- **Whoever built it doesn't verify it.** Each verification gets a new agent that had no part in the work.
- **After another merge for the item, everything starts over,** because the [evidence was about an older result](../requirements.md#verifications).

An item of the type `research` takes the same way. Its [build](build.md#kinds) leaves a report instead of code. A short one is a comment on the item, so nothing merges, and the verification looks at that comment.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadItem` | Reads the item with its verdicts, plan, pulls, children, agents with their launches, and pauses, all in one transaction | It only reads |
| `CheckParts` | Lists the missing parts, such as an intent, a criterion, or the method of one | It only reads |
| `MayStart` | Says whether [a launch can begin](index.md#before-each-launch) | It only reads |
| `OpenReview` | Writes the review of one version, before the workflow starts for it | It finds the review of that version |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](index.md#agents-and-their-launches) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `write` or `plan` to the item, as soon as `CreateAgent` returns. For each kind of work, it writes the [link to the launch](../launches.md#parts-of-the-link) | It finds the ID and the link |
| `StoreDraft` | Checks what a launch wrote, and stores it as a version of the item, of the plan, or as children | It finds the records of that launch |
| `StoreVerification` | Stores the result for one version of a criterion, and one commit or the comment with a short report | It finds the result of that launch |
| `Ask` | Writes a question, with the work that waits for it | It finds the question of that step |
| `FinishItem` | Checks all conditions again and sets `done`, in one transaction | The item is `done` already |

## Signals and waits

`wake` is the only signal. The limits come from [What work waits for](../waiting.md#kinds-of-wait).

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A verdict on the item or its plan | The end of the review workflow | 1 hour, or 1 day for a person |
| A new version from a person | A wake after their edit | 1 day |
| A yes from the operator | A wake after it | 7 days |
| A blocker, a pull, or a child | A wake after its end | None, because it has limits of its own |
| A build or an agent | The result of the launch | The launch's own time limit |
| A check on the merged commit | A wake after its result | 1 hour |
| An answer | A wake after it | 1 day |

## Pause, cancel, and failure

The [common rules](index.md#pauses-stops-and-cancellation) apply. For an item, they mean:

- **A pause** covers its reviews, builds, and children too. Only a pull that also belongs to another item, without a pause, goes on.
- **Nobody can drop the item** while a child or a pull is still open. Those have to end or move first.
- **After a failure of the workflow,** the next run reads the records and takes the state that follows from them. It doesn't need to know what the last one was doing.

## Records

| Writes | Never writes |
| --- | --- |
| Reviews of the item and the plan, when it opens them | A verdict |
| Versions of the item and the plan, and children, from the drafts of its launches | A head, a pull, or a merge |
| Verifications, from checks and the agents for `verify` | An answer |
| Its agents, the links to their launches, and its questions | A yes from the operator |
| The state `done` | The state `dropped`, which comes from a person or the integration |

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A criterion counts as met with evidence from another commit | The item is `done`, and the product doesn't do what it says | `FinishItem` compares the commit with the merges of all pulls | Treat the evidence as missing | 3 × 2 = 6, critical |
| A criterion without a result counts as met | The same | `FinishItem` needs a verification for each criterion | Verify again | 3 × 2 = 6, critical |
| A criterion, a child, or a pull changes while the item finishes | The item is over with open work below it | The check and the change are one transaction | The item is still `open`, and the workflow reads it again | 3 × 2 = 6, critical |
| A build begins for a version without an approval | An agent works for nothing, and its head can't merge | The versions in the build's result | Keep the head, and wait for the review of the new version | 1 × 3 = 3 |
| A second build works on the same item and branch | One of them is for nothing | Temporal refuses the second ID, and `MayStart` a second launch | Wait for the first one | 1 × 2 = 2 |
| The third failure doesn't count, because the workflow began again or another agent had the work | Launches go on without an end | The count comes from the database, and not from the workflow | Ask the operator | 2 × 2 = 4 |

## Open questions

1. **Does afakt build again by itself after somebody closed a pull?** The proposal is no. Whoever closed it had a reason, and a new build would ignore it.
2. **Can a verification of the head save time?** The proposal is no. It would show problems earlier, but only the merged result counts.
