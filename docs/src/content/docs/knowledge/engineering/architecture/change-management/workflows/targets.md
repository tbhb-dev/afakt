---
type: Architecture
title: Targets in the change management workflows
description: Who has the target of a change, with rules for configuration files and for targets that afakt can't read.
x-afakt-id: 01mb12wmsyee29wsps0fw98nmb
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Targets, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Targets in the change management workflows

This page says how the [workflows of change management](index.md) share the targets of changes.

## Who has a target

At most one attempt that's `running` has a target. Any number that ended `halfway` can have it too, since they do nothing there. Each of these moves is one transaction, so a target is never free by accident:

| What happens | What becomes of the targets |
| --- | --- |
| An attempt starts | It gets each of them, or none |
| It's the next attempt of a change that's `halfway` | It also takes over everything that the `halfway` attempt still has, together with its place in the line (proposed) |
| A step's check has passed, and no later step alters its target | That target is free |
| The attempt goes back | It takes back the targets that were free already |
| It ends as `succeeded` or `undone` | Each of them is free |
| It ends as `halfway` | It keeps the ones that it has |
| The targets of a `halfway` attempt [remain unchanged](attempt/going-back.md#after-a-halfway-attempt), and `DropChange` ends the change | They're free |
| A [separate pull with configuration files](#pulls-with-configuration-files) meets [every other condition](../../work-management/workflows/pull/merges.md#targets-of-configuration-files) for its merge | It gets each of them, or none |
| afakt takes back its check on that pull, or the pull closes | They're free |
| That pull merges | The target passes from the pull to its change, and then to the attempt |

**While a `halfway` attempt has a target, only these can work there,** one after the other:

1. An attempt for an incident. The `halfway` one keeps its place, and is there again afterward. Its next steps start from what the targets look like then.
2. Another attempt that goes back. It waits only for one that's `running`.
3. The next attempt of the same change. If two changes are `halfway` there, one for an incident goes first, and otherwise the older one. The other waits until that change is over.

A `halfway` attempt stays `halfway` in the history, also after another one has taken its targets over. For that reason, `DropChange` checks whether an attempt still has targets, and not how it ended.

## Pulls with configuration files

Some of these pulls are the work of an attempt, because one of its steps or ways back opened them. Every other one is a **separate pull**. The [model](../environments.md#configuration-files) treats the two differently, and so do the workflows:

| | Separate pull | Pull of an attempt |
| --- | --- | --- |
| Who opens it | The build of a work item, or a person | The attempt workflow |
| Does the merge wait for the target? | Yes, for its turn. The pull takes the target as the last condition, right before afakt's check passes | No, because its attempt has the target already |
| Does it wait for a [hold](../environments.md#holds)? | Yes. One for an incident waits only until afakt [has saved the logs](../../incident-management/workflows/incident/steps.md#evidence-before-a-step) | No |
| Does it wait for a pause? | Yes, like every pull | No, and neither does its review. Otherwise, a pause could leave the attempt in the middle (proposed) |
| What follows `ChangesRequested`, a failed check, a conflict, or a failed merge? | The pull workflow starts a `Fix` | The pull workflow [returns the failure](../../work-management/workflows/pull/index.md#pulls-of-an-attempt), and the step has failed. A `Fix` would alter what somebody has approved (proposed). A failed check gets one repeat first, because the reason can be outside the pull |
| What follows the merge? | A change with one step, which has the target from the beginning | The check of the step. There's no second change |

**A separate pull can lose its target again.** If afakt takes its check back, or the pull closes, the target is free. A change for an incident goes first here too. The pull then leaves the merge queue before it gives the target up. A change that has the target from a merge gives it up as well, as long as its attempt hasn't started.

**The change after a merge doesn't wait for a hold that began later** (proposed), because the program applies the files anyway. A pause and safe mode still count.

**After a merge, these workflows rely on the integration.** It records the merge, and its own workflows are a separate design. This is what it has to do:

1. **Tell the two kinds apart.** Before `OpenPull` calls the forge, it writes the repository and the source branch into the attempt's record, with the step (proposed). The branch's name contains the attempt's ID. Even the first event about the pull then finds the attempt. The pull also has to come from afakt's own account and the same repository, because others can copy a name.
2. **For a separate pull, write the change.** That happens in the transaction that records the merge. The change has the commit as its cause, one step that applies this commit, and the verdict and the yes from the pull. It also gets the target there.
3. **For the pull of an attempt, record only the merge.** The attempt workflow gets a wake, and nobody writes a change.
4. **Find the change again after a second read.** The same commit never leads to two.
5. **Write the change after a merge by hand too.** If another attempt has the target at that moment, the change gets in line like any other. The pull workflow [records what was missing](../../work-management/workflows/pull/merges.md#merges-by-the-forge).

## Targets that afakt can't read

Without an [integration](../environments.md#targets), afakt neither reaches nor reads a target. A person does both, and agents don't get steps there. Whatever the person sees becomes an **observation** (proposed), which has the target, the facts, the time, and the name of that person.

| When | With an integration | Without one |
| --- | --- | --- |
| An agent writes the steps | It reads the target | It asks a person for the facts that it needs, and the version names them as the source |
| Right before the start | `ReadTargets` compares the target with the version | A person gets a question once nothing else is missing. `ReadTargets` compares their observation |
| A step, or its way back | A program, an agent, or a person does it | Only a person. `CheckSteps` refuses any other step |
| The check | `RunCheck` looks at the target | When the person closes the request as `Fulfilled`, the reply says what they see now. `RunCheck` compares that with what the step says. If the check comes later, that's another question |
| A look after a failure | `LookAtStep` reads the target | It asks a person |

- **A person says what's there, and not whether it worked.** The version has the values that the check expects, and a program compares them. That's less certain than a reading, so the result says who saw it.
- **An observation before the start counts for one attempt,** and for an hour (a guess). It also stops counting if afakt has altered the target since. Then the workflow asks again.
- **Without an answer, nothing counts as seen.** The change waits before the start. During an attempt, the check says “not yet” until the step's time is over.
- **These changes are always up to the operator,** because no integration has a list that says what an operation there does. That's the [stricter row](change/permission.md#who-has-to-decide).
- **An integration that's down is something else.** Then the change waits, and nobody looks in its place.
