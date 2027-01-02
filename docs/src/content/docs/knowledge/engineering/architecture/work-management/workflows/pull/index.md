---
type: Architecture
title: Pull workflow
description: How afakt takes one pull from its first head to the merge, with the states and moves of the workflow and the pulls of an attempt.
x-afakt-id: 01mazymp17f2javgnwhxgj5tz6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Pull workflow

This workflow follows one [pull](../../pulls.md) from its first head to the merge. It gets each head checked and reviewed, and starts a fix if necessary. The forge learns from it when the pull may merge. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), for each pull in a repository of a project. It doesn't matter who opened it |
| ID | `pull/PULL`, with the ID of the pull's record and not its number on the forge |
| Ends | With the pull `Closed`, or `Merged` and judged. If somebody opens it again, or a release [needs a new approval](#moves) of it, the next wake starts a new run. It also ends when somebody removes the integration, which the diagram leaves out |
| Starts | Reviews of its heads, and builds of the kind `Fix` |

A pull without a work item takes the same way. Its reviewer compares it with the [request of its build](../build/index.md#the-record-of-a-build). If afakt didn't build it, there's only its own description.

These pages have the rest:

- [Merges](merges.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![An open pull starts in Checking. A draft or a stranger's pull starts in Draft, until it's ready or accepted. Once all checks have passed, Reviewing follows. A failed check or a conflict leads to Fixing, and so does the verdict `ChangesRequested`. After an approval, the pull is Approved, until the forge has merged it. A changed item or plan leads from there back to Reviewing, and a failed merge to Fixing. From Fixing, a new head or a repeated check goes to Checking, and answers to the findings go to Reviewing. If a merge failed for a reason outside the pull, Fixing leads back to Approved. If the forge merges the pull without an approval that counts, ReviewingMerged comes before Merged. A Merged pull starts there again if its approval stops counting and a release waits for it.](./states.d2)

| State | What happens |
| --- | --- |
| `Draft` | Its author isn't finished, or nobody with access has accepted a stranger's pull |
| `Checking` | The forge runs its checks on the head |
| `Reviewing` | A [review](../review/index.md) judges the head |
| `Approved` | The verdict is there. The pull merges as soon as the [conditions](merges.md#conditions-for-the-merge) hold |
| `Fixing` | A [build](../build/index.md) of the kind `Fix` runs with [the maker](../build/maker.md#the-maker) of the pull, or the person who wrote the pull works on it |
| `ReviewingMerged` | The forge has merged the pull without an approval that counts, or the approval stopped counting later. A review judges the merged head afterward (proposed). Any state can lead there, and the diagram shows only the usual one |
| `Returned` | Only for a [pull of an attempt](#pulls-of-an-attempt). The attempt has the failure, and closes the pull. The diagram leaves this out |
| `Asking` | A [question](../question/index.md) is open. The diagram leaves this out, because each state can lead there |

**The review waits for the checks** (proposed). No agent then judges a head that a program refuses. The one-hour limit of the verdict begins only when the checks have passed.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The pull is open | `Checking` | Switches on merging by the forge, if it isn't yet |
| Start | It's a draft, or a stranger's | `Draft` | Waits |
| Start | It has merged, its approval has stopped counting since then, and a release waits for it (proposed) | `ReviewingMerged` | Opens a review of the merged head |
| `Draft` | It's ready, and accepted if necessary | `Checking` | The same as at the start |
| `Checking` | Each check that the merge needs has passed, apart from afakt's own | `Reviewing` | Opens a review of this head, the items, and the plan |
| `Checking` | A check failed, or the head conflicts with the target branch | `Fixing` | Looks for a [correction on the target branch](merges.md#a-check-that-was-wrong) first, and then starts a `Fix` |
| `Reviewing` | `Approved` | `Approved` | Works out the conditions, and reports afakt's check |
| `Reviewing` | `ChangesRequested` | `Fixing` | Starts a `Fix` with all findings. The same maker gets it, or a new one after the second refusal in a row |
| `Approved` | A merge failed, or a conflict appeared | `Fixing` | Takes the pull out of the queue, and starts a `Fix` with the cause |
| `Approved` | An item, the plan, or a blocker changed so that the verdict no longer counts | `Reviewing` | Takes back afakt's check, and takes the pull out of the queue. Then it opens a review of the same head |
| `Approved` | The effect of its configuration files is [up to the operator](merges.md#targets-of-configuration-files), and there's no answer for this head | `Approved` | Asks the operator, with the effect, the verdict, and a recommendation |
| `Approved` | The operator says no to that effect | `Fixing` | Starts a `Fix` with the operator's words |
| `Fixing` | There's a new head | `Checking` | Starts from the beginning |
| `Fixing` | Each finding has an answer | `Reviewing` | Opens a review with the answers |
| `Fixing` | A check failed for a reason outside the pull | `Checking` | Has the check repeated |
| `Fixing` | A merge failed for a reason outside the pull | `Approved` | Works out the conditions again, and switches automatic merging on. While the verdict still counts, there's no other review |
| `Fixing` | The build ended as [`TooBig`](../build/index.md#results) | `Asking` | Shows the operator the measured size, and asks what to do |
| Any | Somebody pushed a new head | `Checking` | Takes back afakt's check. The old review ends as `Outdated` |
| Any | The pull needs a fix for the third time, or a question from its maker holds it up | `Asking` | In the first case, asks the operator, with a recommendation |
| `Asking` | An answer is there | `Fixing` | Starts a `Fix` with the question and the answer among its inputs. The count of fixes starts again |
| Any | The forge has merged it, and the approval of its head counts | `Merged` | Runs `CompareMerge`, cancels a fix that runs, and ends |
| Any | The forge has merged it without an approval that counts | `ReviewingMerged` | Runs `CompareMerge`, and cancels a fix that runs. If this head has neither an open review nor a verdict that counts, opens a review without waiting for the checks |
| `ReviewingMerged` | The verdict is there | `Merged` | Runs `OpenDefect` if a finding blocks, and ends. For a [release](../../../release-management/workflows/release/build-and-notes.md#proof-for-the-commits), the pull then counts as judged once that `Defect` is `Done`, or its repair has merged and only criteria about a release or an environment are still open |
| Any | The pull closes on the forge | `Closed` | Cancels the review or the fix that runs, and ends |
| Any | Somebody [removed the integration](../../../project-management/integrations.md#open-questions) | The end | Cancels the review or the fix that runs. The pull keeps its last state |

**A pull of an attempt [never goes to `Fixing`](#pulls-of-an-attempt).**

If a person wrote the pull, the workflow doesn't start a `Fix`. It waits for them, and they can hand the pull over to an agent. The first `Fix` then creates the pull's maker.

**A reviewer's [question](../question/index.md) doesn't start a `Fix`,** because only a finding says what to change. Until somebody answers, afakt's check holds the merge back.

### Pulls of an attempt

A step of an [attempt](../../../change-management/workflows/attempt/steps.md#who-does-a-step) can open a pull, and so can a way back. Its permission is for that step alone, so no agent may alter it (proposed). Before each move, the workflow looks whether the pull has a link to an attempt. If it has one, these rules take the place of the moves to `Fixing`:

| When | What the workflow does |
| --- | --- |
| A check failed | Looks for a [correction on the target branch](merges.md#a-check-that-was-wrong) first, as for every pull. Without one, it has the check repeated once on the same head. If that one passes, the reason was outside the pull. The next move is then the same as for every pull |
| The repeated check failed too, the head has a conflict, the verdict is `ChangesRequested`, or a merge failed | Takes back afakt's check, and takes the pull out of the queue. Then `ReturnFailure` gives the failure to the attempt, and the pull is `Returned` |

The step or the way back [has then failed](../../../change-management/workflows/attempt/steps.md#who-does-a-step), and the attempt closes the pull.

**A pause doesn't count for this pull,** and neither does it for its review. Otherwise, the attempt could end up in the middle. A stop still counts. After a stop of everything, afakt takes back its check here too. After a stop of the attempt, that one [closes the pull](../../../change-management/workflows/attempt/going-back.md#a-stop).

## Open questions

1. **Does a pull by a person merge by itself too?** The proposal is yes, as for everybody. Whoever doesn't want that leaves it as a draft, or pauses it.
2. **Is one check enough?** A second one could stand for everything that isn't the verdict. The proposal is one, because the branch rules then need only one entry, and its text says what's missing.
