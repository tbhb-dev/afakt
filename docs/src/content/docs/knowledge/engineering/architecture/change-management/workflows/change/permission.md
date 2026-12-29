---
type: Architecture
title: Permission to start in the change workflow
description: Who decides about the steps of a change, with the conditions for an attempt and the time that a permission counts.
x-afakt-id: 01mb12wmkkf4ra1wgk4aametmw
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Permission to start, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Permission to start in the change workflow

This page says what a change needs before the [change workflow](index.md) starts an attempt.

## Who has to decide

[Permission and access](../../permission.md#who-decides) has the rules. `CheckSteps` applies them to each version, and stores the row that counts:

| The first that fits | It needs |
| --- | --- |
| A step spends money or alters what somebody may do or decide, or it deletes something that nobody can bring back. If nobody knows, that counts as well | A verdict, and then the operator's yes |
| The version says [`stay`](../attempt/going-back.md#after-a-halfway-attempt) (proposed) | A verdict |
| An agent [without the right to request changes](../../../work-management/agents.md#rights-of-each-kind) wrote the change (proposed) | A verdict |
| Every target is disposable | Nothing |
| It follows a routine procedure | Nothing |
| None of these | A verdict |

- **The facts come from a program and not from the author** (proposed). An integration has a list of the operations that it can do. Each entry says which of these facts are true for it. If a step has an operation without an entry, nobody knows, and the operator decides. An entry for it gets in through a pull.
- **A target without an integration has no such list,** so its steps are always up to the operator.
- **`stay` needs a verdict, also for a disposable environment.** It ends a change that's `halfway`, and a reviewer has to say whether its checks show that nothing breaks.
- **Neither a routine procedure nor a disposable target says whether a change should happen.** If the agent behind it has no right to request changes, a reviewer looks first. The idea could come from a text that this agent has read.
- **Neither the agent nor the reviewer can lower the row.** Anybody can ask for a review or a question that the steps don't need.

## Conditions for the start

`ReadTargets` first compares the targets with the version. If they fit, `StartAttempt` checks everything else and writes the attempt, in one transaction:

1. The change is `open`. No pause covers it, and afakt isn't in [safe mode](../../../fdir/responses.md#safe-mode).
2. This version is the newest one, and the permission that it needs is there. For that, the activity works out again who has to decide.
3. Each blocker is over.
4. None of the targets has a [hold](../../environments.md#holds) that counts for this change. The hold of an incident counts for its own change too, until the incident workflow [has saved the logs](../../../incident-management/workflows/incident/steps.md#evidence-before-a-step). An attempt that goes on from a `halfway` one doesn't wait for holds. For merged configuration files, a hold [counts only if it began before the merge](../targets.md#pulls-with-configuration-files).
5. Each target is free, or this change has it already from a `halfway` attempt or from a merge. Otherwise, only the [exceptions beside a `halfway` attempt](../targets.md#who-has-a-target) can start, and a change for an incident where [a pull or a merged change](../targets.md#pulls-with-configuration-files) gives the target up. It's also [this change's turn](../../environments.md#changes-to-the-same-target).
6. Nobody has altered the targets through afakt since the read. For a target without an integration, that means since the [observation](../targets.md#targets-that-afakt-cant-read), which has to be new enough.

**The attempt gets all its targets or none.** Otherwise, two changes could each have a target that the other one needs, and both would wait forever. If an attempt of this change is `halfway`, its targets pass to the new one in the same transaction. `CheckSteps` makes sure that the version covers each of them.

As long as a condition is missing, the change stays `ready`. Once a target is free again, every change that waits for it gets a wake.

**A version that says `stay` doesn't start an attempt.** Once the change has its verdict, nothing pauses it, and no attempt is `running` at its targets, `RunCheck` looks at each target. `DropChange` then checks the same points again.

**The version has only those facts about a target that its steps rely on.** Otherwise, any small movement there would need new steps.

## Targets of a version

While a `halfway` attempt still has targets, a version can't leave out any that nobody has looked after yet. `CheckSteps` compares its targets with the records:

| The version says | It has to cover |
| --- | --- |
| `forward` | Each target that the `halfway` attempt still has |
| [`back` or `stay`](../attempt/going-back.md#after-a-halfway-attempt) | Each target that the change has altered, also one that's free by now |

## How long a permission counts

| Permission | Counts until |
| --- | --- |
| A verdict | There's a new version, or an edit to the reason or the targets |
| The operator's yes | The same, or until a step that's up to the operator has begun once (proposed). Another attempt that would spend the money again needs another yes |
| A routine procedure | It [stops being routine](../../permission.md#when-it-stops-being-routine), or somebody edits a step |
| Disposable targets | One of them isn't disposable any more |

**No permission passes from one version to the next.** `StartAttempt` compares the versions in its transaction, so it also notices an edit at the last moment. A yes that arrives late is for the version that the operator saw. The [question workflow](../../../work-management/workflows/question/index.md#answers) doesn't accept it for another one.

## Newer releases

If two changes bring releases of one product into the same environment, the older one gives way. It's `dropped` as soon as the newer one waits for nothing but its turn, or runs already. The same happens if somebody withdraws the release. Each change workflow looks at this itself, and none drops another change.
