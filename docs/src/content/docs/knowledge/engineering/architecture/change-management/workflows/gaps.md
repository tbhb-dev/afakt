---
type: Architecture
title: Gaps in the model behind the change management workflows
description: What the workflows of change management still need from other designs, and what became of the earlier workflow.
x-afakt-id: 01mb12wmt6e79swyk4vzn76kbn
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Gaps in the model, order: 13}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Gaps in the model behind the change management workflows

This page says what the [workflows of change management](index.md) still need from other designs.

## Gaps in the model

The workflows need more than the [change model](../index.md) has today. Each row here is an addition to it and a proposal, with its reason on the page.

| Gap | Proposal |
| --- | --- |
| How does afakt know [whether a step is up to the operator](change/permission.md#who-has-to-decide)? | The integration's list of operations says it for each one. For anything that isn't in the list, the operator decides |
| May an agent start a [routine change by itself](change/permission.md#who-has-to-decide)? | Only one whose kind of work has the right to request changes. For any other, a reviewer judges first whether the change should happen |
| How long does [a yes count](change/permission.md#how-long-a-permission-counts)? | Until a step that's up to the operator has begun once |
| Where does afakt see [which way the steps lead](attempt/going-back.md#after-a-halfway-attempt)? | Each version says `forward`, `back`, or `stay` |
| What does an attempt that [begins `halfway`](attempt/going-back.md#after-a-halfway-attempt) end as if it goes back? | As `halfway`, because that's where it began |
| How does a new run know that an attempt [is going back](attempt/faults.md#after-a-failure-of-the-workflow)? | The attempt's record has the time and the cause of the turn |
| Which function does the [permit for a step](attempt/steps.md#before-each-step) belong to? | A new one, `alter-target`. It needs `store-records` and `use-secret` |
| Where does the next launch find the agent that wrote the steps? | The change has a field for it, as an item has for its plan |
| How does a `halfway` attempt [pass its targets on](targets.md#who-has-a-target)? | `StartAttempt` does it for the next attempt of the same change, in one transaction |
| Who decides about a version that says [`stay`](change/permission.md#who-has-to-decide)? | Always a reviewer, also if every target is disposable. That row comes before the one for disposable targets |
| Where are the results of its checks? | With the version, because there's no attempt |
| How does afakt know what a target [without an integration](targets.md#targets-that-afakt-cant-read) looks like? | From an observation by a person |
| Which [pulls belong to an attempt](targets.md#pulls-with-configuration-files)? | The attempt's record has the repository, the source branch, the step, and the direction |
| Which files belong to which target? | The target's integration knows which folder of which repository it applies |
| What makes two tries of a step [the same action](attempt/steps.md#one-key-for-each-action)? | The attempt, the number of the step, and its direction |

### Gaps in work management

| Gap | Proposal |
| --- | --- |
| Which agents [may write a change](index.md#who-writes-a-change)? | Every kind of work, as with work items. The [table of rights](../../work-management/agents.md#rights-of-each-kind) has only two kinds for it. This one gives agents more rights, so it's also an [open question](index.md#open-questions) |
| Can a work item wait for a change? | Yes. A change can be a blocker of an item, and has a row among the [kinds of wait](../../work-management/waiting.md#kinds-of-wait) |
| Who writes the changes that an approved [plan](../../work-management/work-items.md#plan) contains? | The work item workflow, [with `OpenChanges`](../../work-management/workflows/work-item/plans.md#changes-of-a-plan). It then waits for them as for its pulls |
| Who has the target between the merge of [configuration files](../environments.md#configuration-files) and the change for it? | The pull, if it's [a separate one](targets.md#pulls-with-configuration-files). A free target without a hold is then one more [condition for its merge](../../work-management/workflows/pull/merges.md#conditions-for-the-merge), and the pull takes the target with it. After the merge, the change has it. For a pull of an attempt, that condition doesn't exist |
| How does the pull workflow treat a [pull of an attempt](targets.md#pulls-with-configuration-files)? | A `fix` [never starts for it](../../work-management/workflows/pull/index.md#pulls-of-an-attempt), and its failure goes back to the attempt. Neither the merge nor the review waits for a pause |
| Can [`MayStart`](common-rules.md#agents) leave out the pause? | Yes, for `operate`, and for the review of a pull that belongs to an attempt |
| What does the integration do [after a merge](targets.md#pulls-with-configuration-files) of configuration files? | It writes the change and passes the target on, or only records the merge if the pull belongs to an attempt |
| What does the [reviewer of a change](../../work-management/workflows/review/reviewers.md#inputs-for-the-reviewer) get? | The steps, what the targets looked like and who saw it, what else uses them, the results of earlier attempts, the procedure, and who wrote the change |

## The earlier workflow

An earlier design of this factory had one workflow for a change. Its parts are here, or have another place:

| Earlier part | Now |
| --- | --- |
| It held a pull back until the change could merge | The [pull workflow](../../work-management/workflows/pull/merges.md#conditions-for-the-merge) does that. A free target is one more condition |
| It followed the merged change until the computer itself showed the result | The [check after each step](attempt/steps.md#checks) |
| Each change had a class, and that decided who approves it | The [facts about its steps](change/permission.md#who-has-to-decide). Nobody picks a class |
| The approval was for one exact plan | It's for [one version of the steps](change/permission.md#how-long-a-permission-counts) |
| A change waited while a question was open, or while the whole factory ran in a restricted mode | The state `asking`, and [safe mode or a pause](common-rules.md#pauses-stops-and-cancellation) |
| Issues on GitHub had the state | Dropped, because the records in afakt's database have it |
