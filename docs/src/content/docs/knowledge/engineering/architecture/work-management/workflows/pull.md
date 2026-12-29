---
type: Architecture
title: Pull workflow
description: How afakt takes one pull through checks, reviews, fixes, and merges, with the states and moves of the workflow, the forge's part, its activities, waits, faults, and records.
x-afakt-id: 01mazymp17f2javgnwhxgj5tz6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Pull, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Pull workflow

This workflow follows one [pull](../pulls.md) from its first head to the merge. It gets each head checked and reviewed, and starts a fix if necessary. The forge learns from it when the pull may merge. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), for each pull in a repository of a project. It doesn't matter who opened it |
| ID | `pull/PULL`, with the ID of the pull's record and not its number on the forge |
| Ends | With the pull `merged` or `closed`. If somebody opens it again, the next wake starts a new run |
| Starts | Reviews of its heads, and builds of the kind `fix` |

A pull without a work item takes the same way. Its reviewer compares it only with its own description.

## States

![An open pull starts in checking. A draft or a stranger's pull starts in draft, until it's ready or accepted. Once all checks have passed, reviewing follows. A failed check or a conflict leads to fixing, and so does the verdict `changes-requested`. After an approval, the pull is approved, until the forge has merged it. A changed item or plan leads from there back to reviewing, and a failed merge to fixing. From fixing, a new head or a repeated check goes to checking, and answers to the findings go to reviewing. If a merge failed for a reason outside the pull, fixing leads back to approved.](./pull.d2)

| State | What happens |
| --- | --- |
| `draft` | Its author isn't finished, or nobody with access has accepted a stranger's pull |
| `checking` | The forge runs its checks on the head |
| `reviewing` | A [review](review.md) judges the head |
| `approved` | The verdict is there. The pull merges as soon as the [conditions](#conditions-for-the-merge) hold |
| `fixing` | A [build](build.md) of the kind `fix` runs with [the maker](build.md#the-maker) of the pull, or the person who wrote the pull works on it |
| `returned` | Only for a [pull of an attempt](#pulls-of-an-attempt). The attempt has the failure, and closes the pull. The diagram leaves this out |
| `asking` | A [question](question.md) is open. The diagram leaves this out, because each state can lead there |

**The review waits for the checks** (proposed). No agent then judges a head that a program refuses. The one-hour limit of the verdict begins only when the checks have passed.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The pull is open | `checking` | Switches on merging by the forge, if it isn't yet |
| Start | It's a draft, or a stranger's | `draft` | Waits |
| `draft` | It's ready, and accepted if necessary | `checking` | The same as at the start |
| `checking` | Each check that the merge needs has passed, apart from afakt's own | `reviewing` | Opens a review of this head, the items, and the plan |
| `checking` | A check failed, or the head conflicts with the target branch | `fixing` | Looks for a [correction on the target branch](#a-check-that-was-wrong) first, and then starts a `fix` |
| `reviewing` | `approved` | `approved` | Works out the conditions, and reports afakt's check |
| `reviewing` | `changes-requested` | `fixing` | Starts a `fix` with all findings. The same maker gets it, or a new one after the second refusal in a row |
| `approved` | A merge failed, or a conflict appeared | `fixing` | Takes the pull out of the queue, and starts a `fix` with the cause |
| `approved` | An item, the plan, or a blocker changed so that the verdict no longer counts | `reviewing` | Takes back afakt's check, and takes the pull out of the queue. Then it opens a review of the same head |
| `approved` | The effect of its configuration files is [up to the operator](#targets-of-configuration-files), and there's no answer for this head | `approved` | Asks the operator, with the effect, the verdict, and a recommendation |
| `approved` | The operator says no to that effect | `fixing` | Starts a `fix` with the operator's words |
| `approved` | The forge has merged it | `merged` | Runs `CompareMerge`, and ends |
| `fixing` | There's a new head | `checking` | Starts from the beginning |
| `fixing` | Each finding has an answer | `reviewing` | Opens a review with the answers |
| `fixing` | A check failed for a reason outside the pull | `checking` | Has the check repeated |
| `fixing` | A merge failed for a reason outside the pull | `approved` | Works out the conditions again, and switches automatic merging on. While the verdict still counts, there's no other review |
| `fixing` | The build ended as [`too-big`](build.md#results) | `asking` | Shows the operator the measured size, and asks what to do |
| Any | Somebody pushed a new head | `checking` | Takes back afakt's check. The old review ends as outdated |
| Any | The pull needs a fix for the third time, or a question from its maker holds it up | `asking` | In the first case, asks the operator, with a recommendation |
| `asking` | An answer is there | `fixing` | Starts a `fix` with the question and the answer among its inputs. The count of fixes starts again |
| Any | The pull merges or closes on the forge | `merged` or `closed` | Cancels the review or the fix that runs, and ends |

**A pull of an attempt [never goes to `fixing`](#pulls-of-an-attempt).**

If a person wrote the pull, the workflow doesn't start a `fix`. It waits for them, and they can hand the pull over to an agent. The first `fix` then creates the pull's maker.

**A reviewer's [question](question.md) doesn't start a `fix`,** because only a finding says what to change. Until somebody answers, afakt's check holds the merge back.

### Pulls of an attempt

A step of an [attempt](../../change-management/workflows/attempt.md#who-does-a-step) can open a pull, and so can a way back. Its permission is for that step alone, so no agent may alter it (proposed). Before each move, the workflow looks whether the pull has a link to an attempt. If it has one, these rules take the place of the moves to `fixing`:

| When | What the workflow does |
| --- | --- |
| A check failed | Looks for a [correction on the target branch](#a-check-that-was-wrong) first, as for every pull. Without one, it has the check repeated once on the same head. If that one passes, the reason was outside the pull. The next move is then the same as for every pull |
| The repeated check failed too, the head has a conflict, the verdict is `changes-requested`, or a merge failed | Takes back afakt's check, and takes the pull out of the queue. Then `ReturnFailure` gives the failure to the attempt, and the pull is `returned` |

The step or the way back [has then failed](../../change-management/workflows/attempt.md#who-does-a-step), and the attempt closes the pull.

**A pause doesn't count for this pull,** and neither does it for its review. Otherwise, the attempt could end up in the middle. A stop still counts. After a stop of everything, afakt takes back its check here too. After a stop of the attempt, that one [closes the pull](../../change-management/workflows/attempt.md#a-stop).

## Merges by the forge

afakt doesn't pick the moment of a merge. Each pull gets the forge's own [automatic merge](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/incorporating-changes-from-a-pull-request/automatically-merging-a-pull-request) when it's created, or a stranger's pull when somebody accepts it. The rest follows from the rules of the target branch. With a merge queue, the pull [goes into the queue](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/incorporating-changes-from-a-pull-request/merging-a-pull-request-with-a-merge-queue) once it meets them.

**afakt's part is one check on the head.** Branch rules have to require it, and accept it only from afakt's own app. In the [model](../reviews.md#on-a-forge), this check stands for the verdict. It could also stand for afakt's other conditions (proposed):

### Conditions for the merge

| Condition | Until it holds, the check is |
| --- | --- |
| The newest verdict is `approved`, for this head and the current items and plan, and no finding that blocks is open | `failed` after `changes-requested`, and otherwise `running` |
| Each blocker is `merged` or `closed` | `running` |
| No question from a reviewer of the pull is open | `running` |
| No pause covers the pull, unless it's a [pull of an attempt](#pulls-of-an-attempt). afakt isn't in safe mode | `running` |
| The operator has said yes to the [risk](../origins.md#risk-of-an-improvement) of this head, if an improvement needs that | `running` |
| The target branch passes its checks, or this pull [repairs it](../reviews.md#checks) | `running` |
| For a separate pull with [configuration files](#targets-of-configuration-files): the operator has said yes to the effect of this head, if that's up to them | `running` |
| For the same pulls: no [hold](../../change-management/environments.md#holds) covers a target, unless the pull is for an incident | `running` |
| For the same pulls, as the last condition: the pull has each of its targets | `running` |

The text of the check says which condition is missing. For the queue's own commit, afakt reports the check once it passes for each pull in it.

- **A new head can't merge by itself,** because afakt's check isn't there yet. That protects it as well as a request with the ID of the head would.
- **GitHub sometimes switches automatic merging off.** Examples are a push from an account without write access, or another target branch. On each read, the workflow compares the setting and switches it on again.
- **Each attempt still gets a [merge](../pulls.md#merges) record.** It begins when the forge puts the pull into the queue. Without a queue, it begins with the merge.
- **After each merge, `CompareMerge` looks for what was missing.** Somebody may have merged by hand, or the forge was faster than afakt. If so, the operator gets a message.

### Targets of configuration files

A program such as Argo CD can apply [configuration files](../../change-management/environments.md#configuration-files) as soon as they've merged. For that reason, a [separate pull](../../change-management/workflows/index.md#pulls-with-configuration-files) has three more conditions before the merge (proposed). A pull of an attempt doesn't have them, because its attempt has the permission and the targets already.

1. **The operator's yes.** A check on the head lists what the program would add, replace, and delete. From that list, afakt works out [who has to decide](../../change-management/workflows/change.md#who-has-to-decide), as for the steps of a change. If it's the operator, they get a question after the approval. Their yes counts for this head only.
2. **Holds.** The pull waits while a hold covers one of its targets, unless it's for an incident. A hold that begins before the merge also takes the check back.
3. **The targets.** Once everything else holds, `TakeTargets` checks all conditions again and gives the pull each of its targets or none, in one transaction. The pull [waits for its turn](../../change-management/environments.md#changes-to-the-same-target) like a change. Only after that does afakt's check pass.

**The pull has the targets only while afakt's check passes.** If a condition isn't met any more, or a change for an incident needs a target, the workflow takes back the check and takes the pull out of the queue. Then it reads the forge. A pull that hasn't merged gives its targets up, through `FreeTargets`. As long as the forge doesn't answer, it keeps them.

**A pull that's `closed` has no targets,** even if its workflow isn't running at that moment. After a merge, they [pass to the change](../../change-management/workflows/index.md#who-has-a-target).

### A check that was wrong

Sometimes a check fails because of a mistake in the check itself, and the target branch has the correction already. The pull still has the old files, so repeating the check can't help.

Because of that, the workflow looks at the target branch. If the same check has failed there and passes now, it merges the target branch into the pull. No agent has to do that, and it doesn't count as a fix. Other open pulls where this check failed get the same from their own workflows. The new head needs its checks and a review again, but this reviewer only has to see that the pull's own change is still the same.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadPull` | Reads the pull with its head, maker, checks, verdicts, merges, items, and blockers. It also reads the link to an attempt, and the targets of its configuration files with their holds. Before a step on the forge, it reads the forge as well | It only reads |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](work-item.md#activities) | |
| `SetAutomaticMerge` | Switches merging by the forge on | It's on already |
| `ReportCheck` | Sets afakt's check on the head to what the conditions say | The check has that value already |
| `LeaveQueue` | Takes the pull out of the merge queue | It isn't in the queue any more |
| `RepeatCheck` | Asks the forge to run a check of the pull's own head again on the same commit | It finds the run that's under way |
| `MergeTarget` | Merges the target branch into the source branch, with a signed commit | The head contains that commit already |
| `TakeTargets` | Checks the [conditions](#conditions-for-the-merge) again, and gives the pull all its targets or none, in one transaction | The pull has them already |
| `FreeTargets` | Frees the targets of a pull that hasn't merged, after afakt's check is back | They're free already, or belong to somebody else |
| `ReturnFailure` | Stores the failure of a [pull of an attempt](#pulls-of-an-attempt) with the step or the way back, for the attempt to read | It finds the failure for that head |
| `CompareMerge` | Compares a merge with the conditions, and records what was missing | It finds its own result |

## Signals and waits

`wake` is the only signal. The [integration](../../project-management/integrations.md#events-from-outside) reads what happened on the forge and changes the records, so this workflow never sees an event from there.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A check | A wake after its result | 1 hour. Then the workflow has it repeated once |
| A verdict | The end of the review workflow | 1 hour, or 1 day for a person |
| A fix | The end of the build, or a new head | 1 hour until it starts, or 1 day for a person |
| Another pull | A wake after its end | None |
| The merge queue | A wake after the merge | 1 hour |
| A target branch that fails a check | A wake after it passes. The [work service](index.md#a-failed-check-on-a-target-branch) has it repeated and repaired | 1 hour |
| A target that somebody else has | A wake when it's free | 1 hour |
| The end of a hold on a target | A wake after it | 1 day |
| The attempt, after a failure of its pull | A wake after it has closed the pull | None |
| The end of a draft | A wake after the change | 7 days |
| An answer | A wake after it | 1 day |

## Pauses and stops

The [common rules](index.md#pauses-stops-and-cancellation) apply. The pull has a part that runs outside afakt, so there's more to do:

- **A pause** takes back afakt's check, and takes the pull out of the queue. That merge ends as `withdrawn`. After the pause, the workflow works out the conditions again and switches automatic merging on, if the forge has dropped it. A [pull of an attempt](#pulls-of-an-attempt) goes on during a pause.
- **A stop of everything** has to do the same for each open pull, and not only for those in the queue. Suppose that an approved pull still waits for a slow check. It would otherwise merge in the middle of the stop. If the forge is down, the command can't promise anything, so it lists these pulls and tries until it works.
- **A cancellation** is rare here, because only the end of the pull stops the work. Its review and its fix then end too.
- **After a failure of the workflow,** the forge still has the last value of the check. If a condition changes in that time, the next run takes the check back.

## Records

- **For each merge,** it writes the conditions behind it, and which of them were missing.
- **For a separate pull with configuration files,** it writes the targets.
- **For a pull of an attempt,** it writes the failure, if there is one, so that the attempt can read it and close the pull.
- **For every pull,** it writes its questions, the links to its builds, and each review when it opens one.

The state of the pull, its merges, and its checks come from the forge, and the integration writes those. Heads come from the integration or the [build](build.md), and the pull's maker from the build.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| afakt's check still passes after an approval stopped counting | Code without an approval merges | `CompareMerge` after the merge | Tell the operator, and [record what was missing](../pulls.md#merges) | 3 × 2 = 6, critical |
| The forge doesn't answer during a stop or a pause | A pull merges that the operator wanted to hold | The open `LeaveQueue` or `ReportCheck` | Show the pull to the operator, and try until it works | 3 × 2 = 6, critical |
| The branch rules don't require afakt's check | Every pull merges without a review | A comparison of the rules when a repository joins the project, and once a day | Leave automatic merging off in that repository, and ask the operator to correct the rules | 3 × 2 = 6, critical |
| A check never reports | The pull waits | The check is still `expected` after an hour | Have it repeated once, and then tell somebody | 1 × 3 = 3 |
| The forge has switched automatic merging off | An approved pull doesn't merge, and the screen doesn't say why | Each `ReadPull` | Switch it on again | 1 × 3 = 3 |
| A second fix works on the same head | One of them can't push | Temporal refuses the second ID | Wait for the first one | 1 × 2 = 2 |
| The queue drops a pull without a cause | The workflow waits for a merge that won't come | The next read of the forge | Record the merge as `failed`, and look for a conflict with what merged in the meantime | 1 × 3 = 3 |

## Open questions

1. **Does a pull by a person merge by itself too?** The proposal is yes, as for everybody. Whoever doesn't want that leaves it as a draft, or pauses it.
2. **Is one check enough?** A second one could stand for everything that isn't the verdict. The proposal is one, because the branch rules then need only one entry, and its text says what's missing.
