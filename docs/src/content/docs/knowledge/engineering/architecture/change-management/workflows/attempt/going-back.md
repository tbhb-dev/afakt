---
type: Architecture
title: Going back and stops in the attempt workflow
description: How an attempt undoes its steps, what follows after a halfway attempt, and what a stop does.
x-afakt-id: 01mb12wmm3e0j8ckwakpy0a1gm
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Going back and stops, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Going back and stops in the attempt workflow

This page says what the [attempt workflow](index.md) does when it can't go on to the end.

## Going back

Nobody has to approve this, because the reviewer has seen each [way back](../../changes.md#steps).

1. **Look at the step that failed.** `LookAtStep` says whether it has altered something. If not, there's nothing to undo there.
2. **Run its way back, and check the target.** A way back is a step as well, for a program, an agent, or a person. It has its own permit and its own time limit.
3. **Go on with the step before it,** until the first one.
4. **Take a freed target again.** If another attempt runs there, this one [is next](../../environments.md#changes-to-the-same-target). It doesn't wait for one that's `halfway`. Then it reads the target, because the way back may no longer fit.
5. **Stop at the first one that doesn't work.** If a step without a way back has already happened, or a way back fails, the attempt is `halfway`. It leaves the earlier steps alone, because their ways back expect that the later ones have worked. Take a key that somebody has deleted. If the attempt then removed the new one as well, the product would have none.

**The workflow closes a pull that hasn't merged yet.** If it has merged, the outside system stops applying the files and returns to the earlier state. A second pull then corrects them, and the attempt isn't over before that one [has merged](../../environments.md#configuration-files). After that, the system applies the files again.

**That second pull belongs to the attempt too.** As with every [pull of an attempt](../targets.md#pulls-with-configuration-files), its merge doesn't wait for the target, a hold, or a pause, and doesn't lead to another change. It still needs a verdict. If the pull workflow [returns a failure](../../../work-management/workflows/pull/index.md#pulls-of-an-attempt), such as a reviewer who asks for changes, this way back has failed. The workflow closes the pull, and the attempt is `halfway`.

## After a halfway attempt

The attempt has ended, but keeps its targets. The change workflow has an agent look at them and write new steps, which need [their own permission](../change/permission.md#who-has-to-decide). When the next attempt of this change starts, it takes the targets over in the same transaction. [Who has a target](../targets.md#who-has-a-target) says who else may work there until then.

Each version says which way it leads (proposed):

| Way | Meaning | If its last check passes |
| --- | --- | --- |
| `forward` | To what the change is for. That's the usual case | The attempt has `succeeded`, and the change is `done` |
| `back` | From a `halfway` attempt to the state before the change, at each target that the change has altered | The attempt is `undone`, and the change is still `open`. It has no targets any more, so somebody can also drop it |
| `stay` | The targets remain as is. It has checks but no actions, for each target that the change has altered. This version always needs a verdict, also for a [disposable environment](../change/permission.md#who-has-to-decide), because a reviewer has to judge whether the checks show that nothing breaks | There's no attempt. The change workflow runs the checks. Then [`DropChange`](../change/activities.md#the-end-of-a-halfway-change) ends the change and frees the targets of the `halfway` attempt |

If an attempt began `halfway` and fails, its ways back lead only to where it began. That isn't the state before the change, so it's `halfway` again, and not `undone`.

## A stop

The operator can stop one attempt, or everything. During an incident, an agent that [contains damage](../../permission.md#containment) can also stop an attempt, but only at the targets of that incident. A stop is a mark on the attempt that never goes away. A wake follows, and if it doesn't arrive, the next `MayStep` finds the mark.

First, what's under way comes to its end:

| Under way at that moment | What happens |
| --- | --- |
| A step by a program | It finishes this step, and the check looks once. If the try has failed, there's no other |
| A step by an outside system | That's a program too, so it finishes. The workflow waits for the answer until the step's time is over, and then the check looks once. Without an answer, the result is `unknown` |
| A step by an agent | The agent's grant ends first, and then its launch. The result is `unknown`. If its worker doesn't report, the attempt [ends after the launch](steps.md#an-agent-on-an-unreachable-worker) |
| A step by a person | The question ends as `Withdrawn`, and the result is `unknown` |
| A wait for a pull | The workflow closes the pull, because a later merge would alter the target without an attempt. If the forge is down, it tries until that works. After a stop of everything, [the pull workflow](../../../work-management/workflows/pull/faults.md#pauses-and-stops) prevents the merge as well. If the pull has merged already, that's a step by an outside system |
| A check | It looks once more |
| A way back | The same as for a step |
| Nothing, because the attempt is between two steps or waits for something | Nothing |

Then the attempt ends at once. What's left to do decides its state, and the first row that fits is the one that counts:

| At that point | State |
| --- | --- |
| No step has ever begun | `undone`, because nothing is different. If the attempt began `halfway`, it's `halfway` again |
| The last step is over, and its check has passed | As without a stop: `succeeded`, or `undone` if the steps led back |
| The last way back is over, its check has passed, and the attempt didn't begin `halfway` | `undone`, also as without a stop |
| Anything else, such as another step, a result that's `unknown`, or a check that says “not yet” | `halfway` |

**A stop never leads to `going-back`.** Going back would alter the targets again, and whoever stops something doesn't want that. After it, there's [a pause on the change](../common-rules.md#pauses-stops-and-cancellation), or afakt is in safe mode. Once that's over, an agent looks at the targets.
